package ui

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
	updater "rove/internal/update"
)

type updateFakeBackend struct {
	enabled bool
	update  *mygo.Update
}

func (f updateFakeBackend) Enabled() bool { return f.enabled }

func (updateFakeBackend) SetPrereleases(bool) {}

func (f updateFakeBackend) Check(context.Context) (*mygo.Update, error) {
	return f.update, nil
}

func (updateFakeBackend) Install(context.Context, *mygo.Update, func(downloaded, total int64)) error {
	return nil
}

func TestUpdatesSectionShowsVersionAndInstallAction(t *testing.T) {
	RegisterFonts()
	previous := mygo.App.Version()
	t.Cleanup(func() { mygo.App.SetVersion(previous) })
	mygo.App.SetVersion("0.2.0")

	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.updates = updater.NewWithBackend(updateFakeBackend{
		enabled: true,
		update:  &mygo.Update{Version: "0.3.0", Notes: "Faster terminals."},
	})
	if _, err := app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	app.Run("app.settings:updates")
	tt := myui.NewTester(app.View, 1280, 820)
	tt.Frame()

	for _, text := range []string{
		"Version", "0.2.0", "Status", "Update available", "Install update",
		"Update channel", "Stable", "Preview", "Install automatically",
		"Check in the background", "Release notes", "Faster terminals.",
	} {
		if !tt.HasText(text) {
			t.Errorf("Updates section is missing %q", text)
		}
	}
}

type countingUpdateBackend struct {
	enabled bool
	update  *mygo.Update
	mu      sync.Mutex
	checks  int
}

func (f *countingUpdateBackend) Enabled() bool { return f.enabled }

func (f *countingUpdateBackend) SetPrereleases(bool) {}

func (f *countingUpdateBackend) Check(context.Context) (*mygo.Update, error) {
	f.mu.Lock()
	f.checks++
	f.mu.Unlock()
	return f.update, nil
}

func (f *countingUpdateBackend) Install(context.Context, *mygo.Update, func(downloaded, total int64)) error {
	return nil
}

func (f *countingUpdateBackend) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checks
}

func waitForToast(t *testing.T, app *App) []Toast {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if notes := toastSnapshot(app); len(notes) > 0 {
			return notes
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no toast appeared")
	return nil
}

func TestBackgroundUpdateChecksStayQuiet(t *testing.T) {
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	backend := &countingUpdateBackend{enabled: true}
	app.updates = updater.NewWithBackend(backend)
	app.settings.BackgroundCheck = false
	app.syncUpdatePrefs()
	app.checkUpdates(false)
	if backend.count() != 0 {
		t.Fatalf("background check ran while background checks were off: %d checks", backend.count())
	}
	app.settings.BackgroundCheck = true
	app.syncUpdatePrefs()
	app.checkUpdates(false)
	if backend.count() != 1 {
		t.Fatalf("background check calls = %d, want 1", backend.count())
	}
	if notes := toastSnapshot(app); len(notes) != 0 {
		t.Fatalf("a background check that found nothing toasted: %+v", notes)
	}
}

func TestManualUpdateCheckReportsWhenBackgroundChecksAreOff(t *testing.T) {
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	backend := &countingUpdateBackend{enabled: true}
	app.updates = updater.NewWithBackend(backend)
	app.settings.BackgroundCheck = false
	app.syncUpdatePrefs()
	app.checkUpdates(true)
	if backend.count() != 1 {
		t.Fatalf("manual check calls = %d, want 1", backend.count())
	}
	if notes := toastSnapshot(app); len(notes) != 1 || notes[0].Title != "You're up to date" {
		t.Fatalf("manual check made no report: %+v", notes)
	}
}

func TestManualUpdateCheckFromSettingsAndPalette(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start func(*App)
	}{
		{"settings button", func(app *App) { app.Run("app.settings:updates") }},
		{"command palette", func(app *App) { app.Run("app.check_updates") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			RegisterFonts()
			app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
			backend := &countingUpdateBackend{enabled: true}
			app.updates = updater.NewWithBackend(backend)
			app.settings.BackgroundCheck = false
			app.syncUpdatePrefs()
			tc.start(app)
			if tc.name == "settings button" {
				tt := myui.NewTester(app.View, 1280, 820)
				tt.Frame()
				if err := tt.Click("Check for updates"); err != nil {
					t.Fatal(err)
				}
			}
			notes := waitForToast(t, app)
			if backend.count() != 1 {
				t.Fatalf("check calls = %d, want 1", backend.count())
			}
			if notes[0].Title != "You're up to date" {
				t.Fatalf("toast = %+v, want an up-to-date report", notes)
			}
		})
	}
}

type retryInstallBackend struct {
	mu       sync.Mutex
	attempts int
}

func (f *retryInstallBackend) Enabled() bool       { return true }
func (f *retryInstallBackend) SetPrereleases(bool) {}
func (f *retryInstallBackend) Check(context.Context) (*mygo.Update, error) {
	return &mygo.Update{Version: "0.3.0", Notes: "Faster terminals."}, nil
}
func (f *retryInstallBackend) Install(context.Context, *mygo.Update, func(downloaded, total int64)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.attempts == 1 {
		return errors.New("connection reset")
	}
	return nil
}

func TestFailedInstallCanBeRetriedFromSettings(t *testing.T) {
	RegisterFonts()
	backend := &retryInstallBackend{}
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.updates = updater.NewWithBackend(backend)
	if _, err := app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	app.installUpdate()
	status := app.updates.Status()
	if !status.InstallFailed() || status.Err != "connection reset" {
		t.Fatalf("status after failed install = %+v", status)
	}
	app.Run("app.settings:updates")
	tt := myui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("Install failed") {
		t.Fatalf("settings did not say the install failed: %v", tt.Texts())
	}
	if err := tt.Click("Install update"); err != nil {
		t.Fatalf("retry button missing: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for app.updates.Status().Phase != updater.PhaseReady {
		if time.Now().After(deadline) {
			t.Fatalf("retry did not finish: %+v", app.updates.Status())
		}
		time.Sleep(5 * time.Millisecond)
	}
	backend.mu.Lock()
	attempts := backend.attempts
	backend.mu.Unlock()
	if attempts != 2 {
		t.Fatalf("install attempts = %d, want 2", attempts)
	}
	tt.Frame()
	if !tt.HasText("Ready to restart") {
		t.Fatalf("settings did not show the retried install ready: %v", tt.Texts())
	}
}
