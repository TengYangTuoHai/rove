package ui

import (
	"strings"
	"testing"
	"time"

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
			files, ok := tt.Find("Files")
			if !ok {
				t.Fatalf("Files button is not drawn: %q", tt.Texts())
			}
			changes, ok := tt.Find("Changes")
			if !ok {
				t.Fatalf("Changes button is not drawn: %q", tt.Texts())
			}
			if files.X < r.X+r.W || changes.X < files.X+files.W || changes.X+changes.W > 400-12 || files.Y < 0 || files.Y+files.H > 40 {
				t.Fatalf("Files %+v and Changes %+v are not at the right of the title %+v", files, changes, r)
			}
		})
	}
}

// The Files and Changes buttons at the right of the title row toggle their
// panels beside the panes.
func TestPaneTitlePanelButtonsTogglePanels(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.setLanguage("en")
	pane := herdr.PaneInfo{Pane: "p", Title: "bash", Cwd: "/work/rove"}
	tt := myui.NewTester(func(c *myui.Context) {
		app.W, app.H = c.Size()
		myui.Box(c).Fill().Children(func() { app.paneCard(c, pane, 0, 0) })
	}, 400, 200)
	tt.Frame()
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	if app.panel != "files" {
		t.Fatalf("clicking Files opened panel %q", app.panel)
	}
	tt.Frame()
	if err := tt.Click("Changes"); err != nil {
		t.Fatal(err)
	}
	if app.panel != "changes" {
		t.Fatalf("clicking Changes opened panel %q", app.panel)
	}
	tt.Frame()
	if err := tt.Click("Changes"); err != nil {
		t.Fatal(err)
	}
	if app.panel != "" {
		t.Fatalf("clicking Changes again left panel %q open", app.panel)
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
	before, ok := tt.Find("Changes")
	if !ok {
		t.Fatalf("Changes button is not drawn: %q", tt.Texts())
	}
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.panel != "files" {
		t.Fatalf("clicking Files opened panel %q", app.panel)
	}
	if !tt.FramePending() {
		t.Fatal("the panel did not animate open")
	}
	after := settlePanel(t, tt)
	if after.X >= before.X {
		t.Fatalf("Changes button did not move left of the open panel: before %+v, after %+v", before, after)
	}
	cardRight := after.X + after.W + 12 + paneBorder
	panelLeft := float32(800 - paneInset - panelWidth)
	if cardRight > panelLeft-paneInset {
		t.Fatalf("floating card ends at %v, not left of the panel at %v outside the floating area", cardRight, panelLeft)
	}
	app.OpenPanel("files")
	tt.Frame()
	if app.panel != "" {
		t.Fatalf("clicking Files again left panel %q open", app.panel)
	}
	if !tt.FramePending() {
		t.Fatal("the panel did not animate shut")
	}
	closed := settlePanel(t, tt)
	if closed.X <= after.X {
		t.Fatalf("Changes button did not move back as the panel closed: open %+v, closed %+v", after, closed)
	}
}

// settlePanel draws frames until the panel's slide is done and returns the
// resting Changes button.
func settlePanel(t *testing.T, tt *myui.Tester) myui.Rect {
	t.Helper()
	for i := 0; i < 20 && tt.FramePending(); i++ {
		tt.Advance(50 * time.Millisecond)
	}
	if tt.FramePending() {
		t.Fatal("the panel kept animating")
	}
	tt.Frame()
	r, ok := tt.Find("Changes")
	if !ok {
		t.Fatalf("Changes button is not drawn: %q", tt.Texts())
	}
	return r
}
