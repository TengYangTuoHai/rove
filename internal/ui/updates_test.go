package ui

import (
	"context"
	"testing"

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
