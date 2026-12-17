package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// tabSidebarSpaces is one space holding named tabs, each laid out in the
// sidebar in the order given.
func tabSidebarSpaces(names ...string) []*herdr.Space {
	sp := &herdr.Space{ID: "workspace", Name: "workspace", Active: true}
	for i, name := range names {
		sp.Tabs = append(sp.Tabs, &herdr.Tab{ID: "t-" + name, Name: name, Active: i == 0, Root: &herdr.Node{ID: "t-" + name, Type: "row"}})
	}
	return []*herdr.Space{sp}
}

func newTabDragTest(t *testing.T, names ...string) *sidebarDragTest {
	t.Helper()
	return newSidebarDragTest(t, tabSidebarSpaces(names...), nil, 320)
}

func (f *sidebarDragTest) tabOrder() []string {
	var out []string
	for _, tab := range f.places[0].Tabs {
		out = append(out, tab.Name)
	}
	return out
}

// shot writes the last frame to NAME in TAB_ANIM_SHOT_DIR, for looking at
// an animation by eye; tests that do not set it skip the picture.
func (f *sidebarDragTest) shot(t *testing.T, name string) {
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

// Dragging a tab down its space opens its slot: the rows it passes spring
// aside while the model stays put, and the drop commits the place shown.
func TestTabDragSpringsNeighborsAside(t *testing.T) {
	f := newTabDragTest(t, "alpha", "bravo", "charlie")
	before := f.rect(t, "bravo").Y
	alpha := f.rect(t, "alpha")
	charlie := f.rect(t, "charlie")
	x := alpha.X + 4
	endY := charlie.Y + charlie.H - 1
	f.press(t, "alpha")
	f.tt.Move(x, endY)
	f.tt.Advance(50 * time.Millisecond)
	mid := f.rect(t, "bravo").Y
	if mid >= before {
		t.Fatalf("neighbor did not spring up: before %v, now %v", before, mid)
	}
	if got := f.tabOrder(); !slices.Equal(got, []string{"alpha", "bravo", "charlie"}) {
		t.Fatalf("hover committed a move: %v", got)
	}
	f.tt.Advance(600 * time.Millisecond)
	f.shot(t, "drag.png")
	settled := f.rect(t, "bravo").Y
	if settled >= before-20 {
		t.Fatalf("neighbor stopped short: before %v, settled %v", before, settled)
	}
	if mid <= settled {
		t.Fatalf("neighbor jumped to the final slot instead of animating: mid %v, settled %v", mid, settled)
	}
	nearY(t, f.rect(t, "charlie").Y, charlie.Y-(spaceTabHeight+sideRowGap))
	// The release keeps what the animation shows, without a jump.
	f.tt.Frame()
	shown := f.rect(t, "bravo").Y
	f.tt.Release(x, endY)
	nearY(t, f.rect(t, "bravo").Y, shown)
	if got := f.tabOrder(); !slices.Equal(got, []string{"bravo", "charlie", "alpha"}) {
		t.Fatalf("drop did not move the tab: %v", got)
	}
	f.tt.Advance(600 * time.Millisecond)
	nearY(t, f.rect(t, "bravo").Y, settled)
}

// Dropping a tab back on itself writes nothing, and a canceled drag springs
// the neighbors back to where they started.
func TestTabDragReversesAndCancels(t *testing.T) {
	for _, cancel := range []string{"escape", "outside"} {
		t.Run(cancel, func(t *testing.T) {
			f := newTabDragTest(t, "alpha", "bravo", "charlie")
			before := f.rect(t, "bravo").Y
			alpha := f.rect(t, "alpha")
			charlie := f.rect(t, "charlie")
			x := alpha.X + 4
			endY := charlie.Y + charlie.H - 1
			f.press(t, "alpha")
			f.tt.Move(x, endY)
			f.tt.Advance(50 * time.Millisecond)
			if got := f.rect(t, "bravo").Y; got >= before {
				t.Fatalf("neighbor did not move: %v", got)
			}
			switch cancel {
			case "escape":
				f.tt.Key(0, myui.KeyEscape)
			case "outside":
				f.tt.Move(340, alpha.Y+260)
				f.tt.Release(340, alpha.Y+260)
			}
			f.tt.Advance(600 * time.Millisecond)
			nearY(t, f.rect(t, "bravo").Y, before)
			if got := f.tabOrder(); got[0] != "alpha" {
				t.Fatalf("cancel committed a move: %v", got)
			}
			// A plain click still selects the tab without reordering.
			if err := f.tt.Click("bravo"); err != nil {
				t.Fatal(err)
			}
			if got := f.tabOrder(); got[0] != "alpha" {
				t.Fatalf("click reordered the tabs: %v", got)
			}
		})
	}
}

// A new tab unfolds at the end of its space, and closing one in the middle
// collapses its row while the rows after it spring up.
func TestTabNewAndCloseSpring(t *testing.T) {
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
	f.places[0].Tabs = append(f.places[0].Tabs, &herdr.Tab{ID: "t-delta", Name: "delta", Root: &herdr.Node{ID: "t-delta", Type: "row"}})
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
	if got := f.tabOrder(); len(got) != 4 || got[3] != "delta" {
		t.Fatalf("new tab order = %v", got)
	}
	// Closing the middle tab collapses its row while charlie springs into its
	// place.
	before := f.rect(t, "charlie").Y
	f.places[0].Tabs = slices.DeleteFunc(f.places[0].Tabs, func(tab *herdr.Tab) bool { return tab.Name == "bravo" })
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("a closed tab did not animate out")
	}
	f.tt.Advance(60 * time.Millisecond)
	mid := f.rect(t, "charlie").Y
	f.shot(t, "exit.png")
	if mid >= before {
		t.Fatalf("the row below did not spring up: before %v, now %v", before, mid)
	}
	settle()
	f.shot(t, "closed.png")
	if _, ok := f.tt.Find("bravo"); ok {
		t.Fatal("the closed tab is still drawn")
	}
	if settled := f.rect(t, "charlie").Y; settled >= before-20 {
		t.Fatalf("the row below stopped short: before %v, settled %v", before, settled)
	}
}
