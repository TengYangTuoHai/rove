package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// tabDragTest shows the tabs bar of a session with three named tabs, so the
// pills have room for their own widths and their texts show where they are.
type tabDragTest struct {
	s  *herdr.Session
	tt *myui.Tester
}

func newTabDragTest(t *testing.T, names ...string) *tabDragTest {
	t.Helper()
	RegisterFonts()
	s := fullscreenSession(t)
	// The fixture starts with nine tabs. Keep three, so they keep their own
	// widths instead of shrinking to fit the bar.
	tabs := s.Places()[0].Tabs
	for _, tab := range tabs[len(names):] {
		s.CloseTab(tab.ID)
	}
	ids := []string{"split", "full", "cached-0"}
	for i, name := range names {
		s.RenameTab(ids[i], name)
	}
	app := NewApp(s, ThemeByName("graphite"))
	f := &tabDragTest{s: s}
	f.tt = myui.NewTester(func(c *myui.Context) {
		app.W, app.H = c.Size()
		app.tabsBar(c)
	}, 1000, 600)
	f.tt.Frame()
	return f
}

func (f *tabDragTest) rect(t *testing.T, text string) myui.Rect {
	t.Helper()
	r, ok := f.tt.Find(text)
	if !ok {
		t.Fatalf("%q is not drawn; texts: %q", text, f.tt.Texts())
	}
	return r
}

func (f *tabDragTest) press(t *testing.T, text string) {
	t.Helper()
	r := f.rect(t, text)
	f.tt.Press(r.X+4, r.Y+r.H/2)
}

func (f *tabDragTest) order() []string {
	var out []string
	for _, tab := range f.s.Places()[0].Tabs {
		out = append(out, tab.ID)
	}
	return out
}

func nearX(t *testing.T, got, want float32) {
	t.Helper()
	if got < want-0.5 || got > want+0.5 {
		t.Fatalf("pill X = %.3f, want %.3f", got, want)
	}
}

// Dragging a tab opens its slot: the pills it passes spring aside while the
// model stays put, and the drop commits the place already shown.
func TestTabDragSpringsNeighborsAside(t *testing.T) {
	f := newTabDragTest(t, "alpha", "bravo", "charlie")
	before := f.rect(t, "bravo").X
	alpha := f.rect(t, "alpha")
	y := alpha.Y + alpha.H/2
	// Past alpha's middle but before bravo's: charlie belongs in between.
	x := alpha.X + alpha.W + 5
	f.press(t, "charlie")
	f.tt.Move(x, y)
	f.tt.Advance(50 * time.Millisecond)
	mid := f.rect(t, "bravo").X
	if mid <= before {
		t.Fatalf("neighbor did not spring aside: before %v, now %v", before, mid)
	}
	if got := f.order(); got[0] != "split" || got[1] != "full" || got[2] != "cached-0" {
		t.Fatalf("hover committed a move: %v", got)
	}
	f.tt.Advance(600 * time.Millisecond)
	f.shot(t, "drag.png")
	settled := f.rect(t, "bravo").X
	if settled <= before+20 {
		t.Fatalf("neighbor stopped short: before %v, settled %v", before, settled)
	}
	if mid >= settled {
		t.Fatalf("neighbor jumped to the final slot instead of animating: mid %v, settled %v", mid, settled)
	}
	nearX(t, f.rect(t, "alpha").X, alpha.X)
	// The release keeps what the animation shows, without a jump.
	f.tt.Frame()
	shown := f.rect(t, "bravo").X
	f.tt.Release(x, y)
	nearX(t, f.rect(t, "bravo").X, shown)
	if got := f.order(); got[0] != "split" || got[1] != "cached-0" || got[2] != "full" {
		t.Fatalf("drop did not move the tab: %v", got)
	}
	f.tt.Advance(600 * time.Millisecond)
	nearX(t, f.rect(t, "bravo").X, settled)
}

// Dropping a tab back on itself writes nothing, and a canceled drag springs
// the neighbors back to where they started.
func TestTabDragReversesAndCancels(t *testing.T) {
	for _, cancel := range []string{"escape", "outside"} {
		t.Run(cancel, func(t *testing.T) {
			f := newTabDragTest(t, "alpha", "bravo", "charlie")
			before := f.rect(t, "bravo").X
			alpha := f.rect(t, "alpha")
			y := alpha.Y + alpha.H/2
			f.press(t, "alpha")
			f.tt.Move(800, y)
			f.tt.Advance(50 * time.Millisecond)
			if got := f.rect(t, "bravo").X; got >= before {
				t.Fatalf("neighbor did not move: %v", got)
			}
			switch cancel {
			case "escape":
				f.tt.Key(0, myui.KeyEscape)
			case "outside":
				f.tt.Move(980, alpha.Y+200)
				f.tt.Release(980, alpha.Y+200)
			}
			f.tt.Advance(600 * time.Millisecond)
			nearX(t, f.rect(t, "bravo").X, before)
			if got := f.order(); got[0] != "split" {
				t.Fatalf("cancel committed a move: %v", got)
			}
			// A plain click still selects the tab without reordering.
			if err := f.tt.Click("bravo"); err != nil {
				t.Fatal(err)
			}
			if got := f.order(); got[0] != "split" {
				t.Fatalf("click reordered the tabs: %v", got)
			}
		})
	}
}

// shot writes the last frame to NAME in TAB_ANIM_SHOT_DIR, for looking at
// an animation by eye; tests that do not set it skip the picture.
func (f *tabDragTest) shot(t *testing.T, name string) {
	t.Helper()
	dir := os.Getenv("TAB_ANIM_SHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, f.tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// A new tab unfolds at the end of the bar, and closing one in the middle
// collapses it while the pills after it spring left.
func TestTabNewAndCloseSpring(t *testing.T) {
	t.Setenv("TAB_ANIM_TEST", "1")
	f := newTabDragTest(t, "alpha", "bravo", "charlie")
	settle := func() {
		t.Helper()
		for i := 0; i < 20 && f.tt.FramePending(); i++ {
			f.tt.Advance(100 * time.Millisecond)
		}
		if f.tt.FramePending() {
			t.Fatal("the tabs kept animating")
		}
	}
	settle()
	tab, err := f.s.NewTab("delta", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("a new tab did not animate in")
	}
	f.tt.Advance(100 * time.Millisecond)
	f.shot(t, "enter.png")
	if _, ok := f.tt.Find("delta"); !ok {
		t.Fatalf("the new tab is not drawn: %q", f.tt.Texts())
	}
	settle()
	f.shot(t, "settled.png")
	if got := f.order(); len(got) != 4 || got[3] != tab.ID {
		t.Fatalf("new tab order = %v", got)
	}
	// Closing the middle tab collapses its pill while charlie springs into
	// its place.
	before := f.rect(t, "charlie").X
	f.s.CloseTab("full")
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("a closed tab did not animate out")
	}
	f.tt.Advance(60 * time.Millisecond)
	mid := f.rect(t, "charlie").X
	f.shot(t, "exit.png")
	if mid >= before {
		t.Fatalf("charlie did not spring left: before %v, now %v", before, mid)
	}
	settle()
	settled := f.rect(t, "charlie").X
	if settled >= before-20 {
		t.Fatalf("charlie stopped short: before %v, settled %v", before, settled)
	}
	if mid <= settled {
		t.Fatalf("charlie jumped to its slot instead of animating: mid %v, settled %v", mid, settled)
	}
	if got := f.order(); len(got) != 3 || got[1] != "cached-0" {
		t.Fatalf("close order = %v", got)
	}
	if _, ok := f.tt.Find("bravo"); ok {
		t.Fatal("the closed tab is still drawn")
	}
	// Closing the active tab takes its close button with it while the tab
	// that takes over gains its own.
	f.s.CloseTab(tab.ID)
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("closing the active tab did not animate out")
	}
	f.tt.Advance(60 * time.Millisecond)
	f.shot(t, "active.png")
	settle()
	if got := f.order(); len(got) != 2 || got[0] != "split" || got[1] != "cached-0" {
		t.Fatalf("active close order = %v", got)
	}
	if sp, active := f.s.Active(); active == nil || active.ID != "cached-0" || sp == nil {
		t.Fatalf("close did not activate the next tab: space %v tab %v", sp, active)
	}
	if _, ok := f.tt.Find("Close tab"); !ok {
		t.Fatal("the next tab did not become active")
	}
	if _, ok := f.tt.Find("delta"); ok {
		t.Fatal("the closed active tab is still drawn")
	}
}
