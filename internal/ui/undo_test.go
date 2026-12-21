package ui

import (
	"errors"
	"testing"
	"time"

	"rove/internal/herdr"
)

// undoBackend implements only what the palette and the undo command read.
type undoBackend struct {
	Backend
	space, tab, pane string
	err              error
	called           chan struct{}
	applied          chan struct{}
	selectedSpace    string
	selectedTab      string
	focusedPane      string
}

func (b *undoBackend) Active() (*herdr.Space, *herdr.Tab) { return nil, nil }
func (b *undoBackend) SelectSpace(_ int, id string)       { b.selectedSpace = id }
func (b *undoBackend) SelectTab(id string)                { b.selectedTab = id }
func (b *undoBackend) FocusPane(pane string) {
	b.focusedPane = pane
	if b.applied != nil {
		close(b.applied)
	}
}
func (b *undoBackend) UndoClose() (string, string, string, error) {
	if b.called != nil {
		close(b.called)
	}
	return b.space, b.tab, b.pane, b.err
}

func TestUndoCloseCommandShowsWhatCameBack(t *testing.T) {
	app := NewApp(nil, ThemeByName("graphite"))
	backend := &undoBackend{space: "s1", tab: "w1", pane: "b1", called: make(chan struct{}), applied: make(chan struct{})}
	app.S = backend
	found := false
	for _, item := range app.paletteItems() {
		if item.ID == "app.undo_close" {
			found = true
			if item.Title != "Undo close" {
				t.Fatalf("palette title = %q", item.Title)
			}
		}
	}
	if !found {
		t.Fatal("a backend with undo history has no Undo close command")
	}
	app.Run("app.undo_close")
	select {
	case <-backend.called:
	case <-time.After(2 * time.Second):
		t.Fatal("UndoClose was not called")
	}
	select {
	case <-backend.applied:
	case <-time.After(2 * time.Second):
		t.Fatal("undo result was not shown")
	}
	if backend.selectedSpace != "s1" || backend.selectedTab != "w1" || backend.focusedPane != "b1" {
		t.Fatalf("undo selected %q/%q/%q", backend.selectedSpace, backend.selectedTab, backend.focusedPane)
	}
	if got := app.paletteItems(); len(got) == 0 {
		t.Fatal("palette items vanished")
	}
}

type noUndoBackend struct{ Backend }

func (b *noUndoBackend) Active() (*herdr.Space, *herdr.Tab) { return nil, nil }

func TestUndoCloseCommandIsHiddenWithoutUndoSupport(t *testing.T) {
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.S = &noUndoBackend{}
	for _, item := range app.paletteItems() {
		if item.ID == "app.undo_close" {
			t.Fatal("a backend without undo history offered Undo close")
		}
	}
	app.Run("app.undo_close")
	notes := waitForToast(t, app)
	if len(notes) == 0 || notes[0].Title != "Cannot undo the close" {
		t.Fatalf("toast = %+v", notes)
	}
}

func TestUndoCloseFailureShowsTheError(t *testing.T) {
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.S = &undoBackend{err: errors.New("nothing to undo")}
	app.Run("app.undo_close")
	notes := waitForToast(t, app)
	if len(notes) == 0 || notes[0].Body != "nothing to undo" || notes[0].Title != "Cannot undo the close" {
		t.Fatalf("toast = %+v", notes)
	}
}
