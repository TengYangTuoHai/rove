package ui

import (
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// spaceWithTabs is a space holding tabs with their own pane roots, as the
// sidebar's tab rows and drag slots expect.
func spaceWithTabs(name string, active bool, tabs ...string) *herdr.Space {
	sp := &herdr.Space{ID: name, Name: name, Active: active}
	for i, tab := range tabs {
		sp.Tabs = append(sp.Tabs, &herdr.Tab{
			ID: "t-" + name + "-" + tab, Name: tab, Active: i == 0,
			Root: &herdr.Node{ID: "p-" + tab, Type: "row"},
		})
	}
	return sp
}

func tabNames(sp *herdr.Space) []string {
	var out []string
	for _, tab := range sp.Tabs {
		out = append(out, tab.Name)
	}
	return out
}

// A space's tabs sit under its row, indented from its name, and the chevron
// folds them away and opens them again while the spaces below follow.
func TestSpaceFoldHidesItsTabs(t *testing.T) {
	alpha := spaceWithTabs("alpha", true, "one", "two")
	bravo := spaceWithTabs("bravo", false)
	f := newSidebarDragTest(t, []*herdr.Space{alpha, bravo}, nil, 320)
	settleSidebar(t, f.tt)

	spaceName := f.rect(t, "alpha")
	one := f.rect(t, "one")
	two := f.rect(t, "two")
	if one.Y <= spaceName.Y || two.Y <= one.Y {
		t.Fatalf("tabs not stacked under their space: space %+v, one %+v, two %+v", spaceName, one, two)
	}
	if one.X <= spaceName.X {
		t.Fatalf("a tab starts at %v, not indented past its space's name at %v", one.X, spaceName.X)
	}
	before := f.rect(t, "bravo").Y

	if err := f.tt.Click("alpha"); err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("folding a space did not animate")
	}
	f.tt.Advance(60 * time.Millisecond)
	if _, ok := f.tt.Find("one"); !ok {
		t.Fatal("the folding tabs vanished instead of clipping away")
	}
	settleSidebar(t, f.tt)
	if _, ok := f.tt.Find("one"); ok {
		t.Fatal("the folded space's tabs are still drawn")
	}
	nearY(t, f.rect(t, "bravo").Y, before-spaceTabsContentHeight(2))
	if !f.app.foldedSpaces["alpha"] || !f.app.settings.FoldedSpaces["alpha"] {
		t.Fatalf("folded space = %v, settings = %v", f.app.foldedSpaces, f.app.settings.FoldedSpaces)
	}

	if err := f.tt.Click("alpha"); err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("unfolding a space did not animate")
	}
	settleSidebar(t, f.tt)
	if _, ok := f.tt.Find("two"); !ok {
		t.Fatalf("the unfolded space's tabs are not drawn: %q", f.tt.Texts())
	}
	nearY(t, f.rect(t, "bravo").Y, before)
	if f.app.foldedSpaces["alpha"] {
		t.Fatal("the unfolded space stayed folded")
	}

	// Clicking the active space's own row folds its tabs away and opens them
	// again, like its disclosure chevron.
	if err := f.tt.Click("alpha"); err != nil {
		t.Fatal(err)
	}
	settleSidebar(t, f.tt)
	if _, ok := f.tt.Find("one"); ok {
		t.Fatal("clicking the active space did not fold its tabs")
	}
	if err := f.tt.Click("alpha"); err != nil {
		t.Fatal(err)
	}
	settleSidebar(t, f.tt)
	if _, ok := f.tt.Find("one"); !ok {
		t.Fatal("clicking the folded active space did not open its tabs")
	}
}

// Tabs under a machine's spaces drag within their own space: the rows they
// pass shift to make room, and a release commits the place shown.
func TestMachineGroupShowsAndDragsTabs(t *testing.T) {
	local := spaceWithTabs("local", false)
	remote := spaceWithTabs("remote", true, "one", "two", "three")
	remote.Machine = strp("gpu")
	machines := []*herdr.Machine{{Name: "gpu", State: "connected"}}
	f := newSidebarDragTest(t, []*herdr.Space{local, remote}, machines, 420)
	settleSidebar(t, f.tt)

	if _, ok := f.tt.Find("two"); !ok {
		t.Fatalf("remote tabs are not drawn: %q", f.tt.Texts())
	}
	one := f.rect(t, "one")
	three := f.rect(t, "three")
	x, endY := one.X+4, three.Y+three.H-1
	f.press(t, "one")
	f.tt.Move(x, endY)
	f.tt.Advance(600 * time.Millisecond)
	f.tt.Release(x, endY)
	f.tt.Frame()
	want := "two,three,one"
	if got := tabNames(remote); got[0]+","+got[1]+","+got[2] != want {
		t.Fatalf("remote tab order = %v, want %s", got, want)
	}
	if got := tabNames(local); len(got) != 0 {
		t.Fatalf("local space changed: %v", got)
	}
}

// A tab dragged over another space's rows stays in its own space.
func TestTabDragStaysInItsSpace(t *testing.T) {
	alpha := spaceWithTabs("alpha", true, "a1", "a2")
	bravo := spaceWithTabs("bravo", false, "b1", "b2")
	f := newSidebarDragTest(t, []*herdr.Space{alpha, bravo}, nil, 360)
	settleSidebar(t, f.tt)

	a1 := f.rect(t, "a1")
	b2 := f.rect(t, "b2")
	x, endY := a1.X+4, b2.Y+b2.H-1
	f.press(t, "a1")
	f.tt.Move(x, endY)
	f.tt.Advance(400 * time.Millisecond)
	f.tt.Release(x, endY)
	f.tt.Frame()
	if len(f.moves) != 0 {
		t.Fatalf("a tab crossed spaces: %+v", f.moves)
	}
	if got := tabNames(alpha); got[0] != "a1" || got[1] != "a2" {
		t.Fatalf("source space changed: %v", got)
	}
	if got := tabNames(bravo); got[0] != "b1" || got[1] != "b2" {
		t.Fatalf("other space changed: %v", got)
	}
}

// Tabs are shown in the sidebar under their space, not in the top bar, and
// clicking one shows that tab.
func TestTabsLiveInSidebarNotTopBar(t *testing.T) {
	RegisterFonts()
	s := fullscreenSession(t)
	s.SelectTab("full")
	app := NewApp(s, ThemeByName("graphite"))
	t.Cleanup(func() {
		app.mu.Lock()
		defer app.mu.Unlock()
		for _, entry := range app.terms {
			_ = entry.term.Close()
		}
	})

	bar := myui.NewTester(func(c *myui.Context) {
		app.W, app.H = c.Size()
		app.tabsBar(c)
	}, 1000, 600)
	bar.Frame()
	if bar.HasText("Split") || bar.HasText("Full") {
		t.Fatalf("the top bar still draws tabs: %q", bar.Texts())
	}

	tt := myui.NewTester(app.View, 1000, 600)
	tt.SetFocused(true)
	tt.Frame()
	if !tt.HasText("Split") || !tt.HasText("Full") {
		t.Fatalf("the sidebar does not show its space's tabs: %q", tt.Texts())
	}
	if err := tt.Click("Split"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, tab := s.Active(); tab == nil || tab.ID != "split" {
		t.Fatalf("clicking a sidebar tab selected %+v", tab)
	}
}

// Each level under Spaces steps inward: a machine's spaces align with the
// machine's label, and a space's tabs sit further in past the space's row.
func TestSpacesTreeHierarchyAlignment(t *testing.T) {
	local := spaceWithTabs("local", false)
	remote := spaceWithTabs("remote", true, "work")
	remote.Machine = strp("gpu")
	machines := []*herdr.Machine{{Name: "gpu", State: "connected"}}
	f := newSidebarDragTest(t, []*herdr.Space{local, remote}, machines, 320)
	settleSidebar(t, f.tt)

	gpu := f.rect(t, "gpu")
	space := f.rect(t, "remote")
	tab := f.rect(t, "work")
	if space.X != gpu.X {
		t.Fatalf("space label at %v does not align with machine label at %v", space.X, gpu.X)
	}
	// The tab row indents by sideTabIndent beyond its space, then adds the
	// card border, row padding, tile and gap before its text starts.
	wantTabMin := space.X + sideTabIndent + sideTileWidth
	if tab.X < wantTabMin {
		t.Fatalf("tab label at %v is not indented past its space at %v (want >= %v)", tab.X, space.X, wantTabMin)
	}
}
