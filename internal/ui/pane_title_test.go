package ui

import (
	"strings"
	"testing"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// The pane's title has a row of its own above the terminal: program icon,
// title and muted folder, single-line and inside the pane however long.
func TestPaneTitleShowsInTopLeft(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.setLanguage("en")
	long := strings.Repeat("a very long terminal title ", 20)
	for _, tc := range []struct {
		name, title, cwd, want, folder string
	}{
		{"named", "zsh ~", "", "zsh ~", ""},
		{"fallback", "", "", "shell", ""},
		{"folder", "bash", "/work/rove", "bash", "/work/rove"},
		{"long", long, "", long, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pane := herdr.PaneInfo{Pane: "p", Title: tc.title, Cwd: tc.cwd}
			tt := myui.NewTester(func(c *myui.Context) {
				app.W, app.H = c.Size()
				myui.Box(c).Fill().Children(func() { app.paneCard(c, pane, 0, 0) })
			}, 400, 200)
			tt.Frame()
			r, ok := tt.Find(tc.want)
			if !ok {
				t.Fatalf("title %q is not drawn: %q", tc.want, tt.Texts())
			}
			if r.X < 12 || r.Y < 8 || r.X+r.W > 400 || r.Y+r.H > 34 {
				t.Fatalf("title %q at %+v is not in the pane's top-left row", tc.want, r)
			}
			if tc.folder != "" {
				f, ok := tt.Find(tc.folder)
				if !ok {
					t.Fatalf("folder %q is not drawn: %q", tc.folder, tt.Texts())
				}
				if f.X < r.X+r.W || f.X+f.W > 400 || f.Y < 8 || f.Y+f.H > 34 {
					t.Fatalf("folder %q at %+v is not beside the title %+v", tc.folder, f, r)
				}
			}
		})
	}
}

// The pane floats as a card inside the work area: its title sits inside the
// card, and the card leaves the pane inset from the window edges.
func TestPaneFloatsInsetInTheWorkArea(t *testing.T) {
	RegisterFonts()
	s := fullscreenSession(t)
	s.SelectTab("full")
	app := NewApp(s, ThemeByName("graphite"))
	app.setLanguage("en")
	app.SidebarOpen, app.sidebarShown = false, 0
	for _, p := range s.Panes("full") {
		app.starting[p.Pane+"|"+p.Terminal] = true
	}
	tt := myui.NewTester(app.View, 800, 500)
	tt.Frame()
	r, ok := tt.Find("shell")
	if !ok {
		t.Fatalf("pane title is not drawn: %q", tt.Texts())
	}
	edge := paneInset + paneBorder
	if r.X < edge+12 || r.Y < edge+8 || r.X+r.W > 800-edge-12 || r.Y+r.H > edge+34 {
		t.Fatalf("title at %+v is not inset in the floating card", r)
	}
}
