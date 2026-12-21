// Package update checks for and installs signed Rove updates through MyGo's
// updater. The updater keeps the network and file work off the UI thread and
// publishes a snapshot that the window can draw.
package update

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Channel is the kind of release the updater offers.
const (
	ChannelStable = iota
	ChannelPreview
)

// ChannelNames labels Channel values in the settings screen.
var ChannelNames = []string{"Stable", "Preview"}

// ValidChannel keeps a value read from a settings file drawable.
func ValidChannel(channel int) int {
	if channel < 0 || channel >= len(ChannelNames) {
		return ChannelStable
	}
	return channel
}

// Phase is what the updater is doing, or what the last check found.
type Phase int

const (
	PhaseIdle Phase = iota
	PhaseChecking
	PhaseUpToDate
	PhaseAvailable
	PhaseDownloading
	PhaseReady
	PhaseFailed
)

// Status is a snapshot of the updater for the window to draw.
type Status struct {
	Phase      Phase
	Version    string
	Notes      string
	Date       time.Time
	Downloaded int64
	Total      int64
	Err        string
	Checked    time.Time
}

// Busy reports whether a check or an install is in flight.
func (s Status) Busy() bool {
	return s.Phase == PhaseChecking || s.Phase == PhaseDownloading
}

// HasUpdate reports whether an update is available, downloading, or ready.
func (s Status) HasUpdate() bool {
	return s.Phase == PhaseAvailable || s.Phase == PhaseDownloading || s.Phase == PhaseReady
}

// InstallFailed reports whether the last download or install failed while an
// update was already known. A failed check leaves Version empty instead.
func (s Status) InstallFailed() bool {
	return s.Phase == PhaseFailed && s.Version != ""
}

// Backend is MyGo's updater, separated so tests can avoid the network.
type Backend interface {
	Enabled() bool
	SetPrereleases(on bool)
	Check(ctx context.Context) (*mygo.Update, error)
	Install(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error
}

// MyGoBackend updates Rove in place with MyGo's signed updater.
type MyGoBackend struct{}

func (MyGoBackend) Enabled() bool { return mygo.Updater.Enabled() }

func (MyGoBackend) SetPrereleases(on bool) { mygo.Updater.SetPrereleases(on) }

func (MyGoBackend) Check(ctx context.Context) (*mygo.Update, error) {
	return mygo.Updater.Check(ctx)
}

func (MyGoBackend) Install(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
	if up == nil {
		return errors.New("no update is available")
	}
	return up.Install(ctx, progress)
}

// Checker owns the update that was found and the status the window draws.
type Checker struct {
	mu          sync.Mutex
	backend     Backend
	channel     int
	checking    bool
	checkingGen uint64 // checkGen of the in-flight check
	checkGen    uint64 // incremented when the channel changes
	installing  bool
	up          *mygo.Update
	status      Status
	onChange    func()
	enabledOnce sync.Once
	enabled     bool
}

// New makes a Checker for the running app.
func New() *Checker { return NewWithBackend(MyGoBackend{}) }

// NewWithBackend makes a Checker that uses backend, as tests do.
func NewWithBackend(backend Backend) *Checker {
	return &Checker{backend: backend, channel: ChannelStable}
}

// SetOnChange runs fn after the status changes, on the goroutine that changed
// it. The window uses it to repaint.
func (c *Checker) SetOnChange(fn func()) {
	c.mu.Lock()
	c.onChange = fn
	c.mu.Unlock()
}

// Enabled reports whether this build can update itself.
func (c *Checker) Enabled() bool {
	c.enabledOnce.Do(func() {
		c.mu.Lock()
		backend := c.backend
		c.mu.Unlock()
		c.enabled = backend != nil && backend.Enabled()
	})
	return c.enabled
}

// Channel returns the chosen release channel.
func (c *Checker) Channel() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.channel
}

// SetChannel offers stable releases, or previews too, and forgets the update
// found for the other channel.
func (c *Checker) SetChannel(channel int) {
	channel = ValidChannel(channel)
	c.mu.Lock()
	changed := c.channel != channel
	c.channel = channel
	if changed {
		// A check still in flight belongs to the old channel; its answer must
		// not overwrite what the new channel reports. An install in flight is
		// left to finish for the update already chosen.
		c.checkGen++
		if !c.installing {
			c.checking = false
			c.up = nil
			c.status = Status{Phase: PhaseIdle, Checked: c.status.Checked}
		}
	}
	backend := c.backend
	c.mu.Unlock()
	if backend != nil {
		backend.SetPrereleases(channel == ChannelPreview)
	}
	if changed {
		c.changed()
	}
}

// Status returns a copy of the current status.
func (c *Checker) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Check asks the feed for a newer version and records what it found.
func (c *Checker) Check(ctx context.Context) (Status, error) {
	c.mu.Lock()
	if c.installing || c.status.Phase == PhaseReady || (c.checking && c.checkingGen == c.checkGen) {
		status := c.status
		c.mu.Unlock()
		return status, nil
	}
	gen := c.checkGen
	c.checking = true
	c.checkingGen = gen
	c.status.Phase = PhaseChecking
	c.status.Err = ""
	backend := c.backend
	c.mu.Unlock()
	c.changed()

	var up *mygo.Update
	var err error
	if backend == nil {
		err = errors.New("no update source is available")
	} else {
		up, err = backend.Check(ctx)
	}

	c.mu.Lock()
	if gen != c.checkGen {
		// The channel changed while this check ran. Drop the old channel's
		// answer; a check for the new channel may already be in flight.
		if c.checkingGen == gen {
			c.checking = false
		}
		status := c.status
		c.mu.Unlock()
		c.changed()
		return status, nil
	}
	c.checking = false
	c.status.Checked = time.Now()
	switch {
	case err != nil:
		c.up = nil
		c.status.Phase = PhaseFailed
		c.status.Err = err.Error()
		c.status.Version = ""
		c.status.Notes = ""
		c.status.Date = time.Time{}
		c.status.Downloaded = 0
		c.status.Total = 0
	case up == nil:
		c.up = nil
		c.status.Phase = PhaseUpToDate
		c.status.Version = ""
		c.status.Notes = ""
		c.status.Date = time.Time{}
		c.status.Downloaded = 0
		c.status.Total = 0
	default:
		c.up = up
		c.status.Phase = PhaseAvailable
		c.status.Version = up.Version
		c.status.Notes = up.Notes
		c.status.Date = up.Date
		c.status.Downloaded = 0
		c.status.Total = 0
	}
	status := c.status
	c.mu.Unlock()
	c.changed()
	return status, err
}

// Install downloads and installs the update that Check found.
func (c *Checker) Install(ctx context.Context) error {
	c.mu.Lock()
	up := c.up
	if up == nil {
		c.mu.Unlock()
		return errors.New("no update is available")
	}
	if c.checking || c.installing {
		c.mu.Unlock()
		return nil
	}
	if backend := c.backend; backend == nil {
		c.mu.Unlock()
		return errors.New("no update source is available")
	}
	c.installing = true
	c.status.Phase = PhaseDownloading
	c.status.Downloaded = 0
	c.status.Total = 0
	c.status.Err = ""
	backend := c.backend
	c.mu.Unlock()
	c.changed()

	err := backend.Install(ctx, up, func(downloaded, total int64) {
		c.mu.Lock()
		c.status.Downloaded = downloaded
		c.status.Total = total
		c.mu.Unlock()
		c.changed()
	})

	c.mu.Lock()
	c.installing = false
	if err != nil {
		c.status.Phase = PhaseFailed
		c.status.Err = err.Error()
	} else {
		c.status.Phase = PhaseReady
		if c.status.Total > 0 {
			c.status.Downloaded = c.status.Total
		}
	}
	c.mu.Unlock()
	c.changed()
	return err
}

// CurrentVersion is the running app's version, or "dev" for an unpackaged
// build.
func CurrentVersion() string {
	if version := strings.TrimSpace(mygo.App.Version()); version != "" {
		return version
	}
	return "dev"
}

// IsNotPublished reports whether a check found no release on the chosen
// channel yet. MyGo's updater wraps this condition in its error text.
func IsNotPublished(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	return strings.Contains(text, "no release is published") || strings.Contains(text, "404 Not Found")
}

// changed tells the window to repaint. It must not be called with mu held.
func (c *Checker) changed() {
	c.mu.Lock()
	fn := c.onChange
	c.mu.Unlock()
	if fn != nil {
		fn()
	}
}
