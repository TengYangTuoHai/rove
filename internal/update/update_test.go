package update

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo"
)

type fakeBackend struct {
	enabled     bool
	prereleases bool
	update      *mygo.Update
	checkErr    error
	installErr  error
	installed   bool
	downloaded  int64
	total       int64
}

func (f *fakeBackend) Enabled() bool { return f.enabled }

func (f *fakeBackend) SetPrereleases(on bool) { f.prereleases = on }

func (f *fakeBackend) Check(context.Context) (*mygo.Update, error) {
	return f.update, f.checkErr
}

func (f *fakeBackend) Install(_ context.Context, _ *mygo.Update, progress func(downloaded, total int64)) error {
	f.installed = true
	f.downloaded, f.total = 50, 100
	progress(f.downloaded, f.total)
	f.downloaded = f.total
	progress(f.downloaded, f.total)
	return f.installErr
}

func TestCheckFindsAndInstallsAnUpdate(t *testing.T) {
	backend := &fakeBackend{
		enabled: true,
		update:  &mygo.Update{Version: "0.2.0", Notes: "What changed."},
	}
	checker := NewWithBackend(backend)
	changes := 0
	checker.SetOnChange(func() { changes++ })

	status, err := checker.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Phase != PhaseAvailable || status.Version != "0.2.0" || status.Notes != "What changed." {
		t.Fatalf("status = %+v", status)
	}
	if changes == 0 {
		t.Fatal("a check did not tell the window to repaint")
	}
	if !checker.Enabled() {
		t.Fatal("the fake build should be able to update")
	}

	if err := checker.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	status = checker.Status()
	if status.Phase != PhaseReady || status.Version != "0.2.0" {
		t.Fatalf("status after install = %+v", status)
	}
	if status.Downloaded != 100 || status.Total != 100 {
		t.Fatalf("progress = %d/%d, want 100/100", status.Downloaded, status.Total)
	}
	if !backend.installed {
		t.Fatal("Install did not reach the backend")
	}
}

func TestCheckWithoutAnUpdate(t *testing.T) {
	checker := NewWithBackend(&fakeBackend{enabled: true})
	status, err := checker.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Phase != PhaseUpToDate || status.HasUpdate() {
		t.Fatalf("status = %+v", status)
	}
}

func TestCheckRecordsFailure(t *testing.T) {
	backend := &fakeBackend{enabled: true, checkErr: errors.New("network down")}
	checker := NewWithBackend(backend)
	status, err := checker.Check(context.Background())
	if err == nil || status.Phase != PhaseFailed || status.Err != "network down" {
		t.Fatalf("status = %+v, err = %v", status, err)
	}
}

func TestChannelSelectsPrereleases(t *testing.T) {
	backend := &fakeBackend{}
	checker := NewWithBackend(backend)
	checker.SetChannel(ChannelPreview)
	if !backend.prereleases || checker.Channel() != ChannelPreview {
		t.Fatalf("preview channel did not turn on prereleases: %+v", backend)
	}
	checker.SetChannel(ChannelStable)
	if backend.prereleases || checker.Channel() != ChannelStable {
		t.Fatalf("stable channel left prereleases on: %+v", backend)
	}
	checker.SetChannel(9)
	if checker.Channel() != ChannelStable {
		t.Fatalf("invalid channel = %d, want stable", checker.Channel())
	}
}

func TestNotPublishedError(t *testing.T) {
	if !IsNotPublished(errors.New("mygo: checking for updates: no release is published in me/app tagged v")) {
		t.Fatal("a missing release was not recognized")
	}
	if !IsNotPublished(errors.New("mygo: checking for updates: GET https://example.com/update.json: 404 Not Found")) {
		t.Fatal("a missing latest release was not recognized")
	}
	if IsNotPublished(errors.New("connection refused")) {
		t.Fatal("an unrelated error was taken for a missing release")
	}
}
