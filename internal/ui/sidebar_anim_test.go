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

// settleSidebar draws frames until the sidebar's springs and transitions are
// done, so a test reads the resting places rather than a frame on the way.
func settleSidebar(t *testing.T, tt *myui.Tester) {
	t.Helper()
	for i := 0; i < 20 && tt.FramePending(); i++ {
		tt.Advance(100 * time.Millisecond)
	}
	if tt.FramePending() {
		t.Fatal("the sidebar kept animating")
	}
}

// sidebarShot writes the last frame to NAME in SIDEBAR_ANIM_SHOT_DIR, for
// looking at an animation by eye.
func sidebarShot(t *testing.T, tt *myui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("SIDEBAR_ANIM_SHOT_DIR")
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
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// A new space unfolds in the list, and closing one springs the rows after it
// up as the closed row collapses.
func TestSpacesNewAndCloseSpring(t *testing.T) {
	f := newSidebarDragTest(t, dragSpaces("alpha", "bravo", "charlie"), nil, 260)
	settleSidebar(t, f.tt)
	// A new space at the end: nothing else moves, so the frame it asks for
	// is its own entrance.
	f.places = append(f.places, &herdr.Space{ID: "delta", Name: "delta"})
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("a new space did not animate in")
	}
	f.tt.Advance(100 * time.Millisecond)
	sidebarShot(t, f.tt, "spaces-new.png")
	if _, ok := f.tt.Find("delta"); !ok {
		t.Fatalf("the new space is not drawn: %q", f.tt.Texts())
	}
	settleSidebar(t, f.tt)
	delta := f.rect(t, "delta")
	if f.places[len(f.places)-1].ID != "delta" || delta.Y <= f.rect(t, "charlie").Y {
		t.Fatalf("the new space is not last: %+v, places %+v", delta, f.places)
	}
	// Closing the last space moves no other row: the frame is the copy
	// collapsing.
	f.places = f.places[:len(f.places)-1]
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("a closed space did not animate out")
	}
	settleSidebar(t, f.tt)
	if _, ok := f.tt.Find("delta"); ok {
		t.Fatal("the closed space is still drawn")
	}
	// Closing a middle space springs the rows after it up.
	before := f.rect(t, "charlie").Y
	f.places = slices.Delete(f.places, 1, 2) // bravo
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("closing a middle space did not animate")
	}
	f.tt.Advance(60 * time.Millisecond)
	mid := f.rect(t, "charlie").Y
	sidebarShot(t, f.tt, "spaces-close.png")
	if mid >= before {
		t.Fatalf("charlie did not spring up: before %v, now %v", before, mid)
	}
	settleSidebar(t, f.tt)
	settled := f.rect(t, "charlie").Y
	if settled >= before-20 {
		t.Fatalf("charlie stopped short: before %v, settled %v", before, settled)
	}
	if mid <= settled {
		t.Fatalf("charlie jumped to its slot instead of animating: mid %v, settled %v", mid, settled)
	}
	if _, ok := f.tt.Find("bravo"); ok {
		t.Fatal("the closed space is still drawn")
	}
}

// agentsAnimTest draws agent rows in one column, as the active list does.
type agentsAnimTest struct {
	tt   *myui.Tester
	list []*herdr.Agent
}

func newAgentsAnimTest(t *testing.T, agents ...*herdr.Agent) *agentsAnimTest {
	t.Helper()
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.settings.AgentsGrouping = agentsByStatus
	f := &agentsAnimTest{list: agents}
	f.tt = myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Width(268).PaddingX(8).Gap(2).Children(func() {
			for _, ag := range f.list {
				app.agentRow(c, ag, "rove")
			}
		})
	}, 400, 400)
	f.tt.Frame()
	return f
}

func (f *agentsAnimTest) rect(t *testing.T, text string) myui.Rect {
	t.Helper()
	r, ok := f.tt.Find(text)
	if !ok {
		t.Fatalf("%q is not drawn; texts: %q", text, f.tt.Texts())
	}
	return r
}

func agentWith(address, title string) *herdr.Agent {
	return &herdr.Agent{Address: address, Title: title, Status: "idle"}
}

// A new agent unfolds between the rows, and the rows below spring down to
// make room; closing it does the reverse, the closed row collapsing.
func TestAgentsNewAndCloseSpring(t *testing.T) {
	f := newAgentsAnimTest(t, agentWith("a", "alpha"), agentWith("b", "bravo"), agentWith("c", "charlie"))
	settleSidebar(t, f.tt)
	bravo := f.rect(t, "bravo").Y
	f.list = slices.Insert(f.list, 1, agentWith("d", "delta"))
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("a new agent did not animate in")
	}
	f.tt.Advance(60 * time.Millisecond)
	sidebarShot(t, f.tt, "agents-new.png")
	mid := f.rect(t, "bravo").Y
	if mid <= bravo {
		t.Fatalf("the rows below did not spring down: before %v, now %v", bravo, mid)
	}
	settleSidebar(t, f.tt)
	settled := f.rect(t, "bravo").Y
	if settled <= bravo+20 {
		t.Fatalf("the rows below stopped short: before %v, settled %v", bravo, settled)
	}
	if mid >= settled {
		t.Fatalf("the rows below jumped instead of animating: mid %v, settled %v", mid, settled)
	}
	delta := f.rect(t, "delta")
	if !(delta.Y > f.rect(t, "alpha").Y && delta.Y < f.rect(t, "bravo").Y) {
		t.Fatalf("the new agent is not between its neighbors: %+v", delta)
	}
	// Closing it springs the rows back up.
	f.list = slices.Delete(f.list, 1, 2)
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("a closed agent did not animate out")
	}
	f.tt.Advance(60 * time.Millisecond)
	sidebarShot(t, f.tt, "agents-close.png")
	closing := f.rect(t, "bravo").Y
	if closing >= settled {
		t.Fatalf("the rows below did not spring up: before %v, now %v", settled, closing)
	}
	settleSidebar(t, f.tt)
	if got := f.rect(t, "bravo").Y; got < bravo-0.5 || got > bravo+0.5 {
		t.Fatalf("bravo did not return to %v: %v", bravo, got)
	}
	if _, ok := f.tt.Find("delta"); ok {
		t.Fatal("the closed agent is still drawn")
	}
}

// The first working agent opens the shelf by unfolding its row where it will
// stay, rather than the shelf popping in with the row.
func TestFirstWorkingAgentUnfoldsTheShelf(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.settings.AgentsGrouping = agentsByStatus
	list := []*herdr.Agent{agentWith("idle-one", "idle one")}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Size(268, 400).Background(app.T.Background).Children(func() {
			app.agentStatusView(c, list, nil, nil)
		})
	}, 300, 420)
	tt.Frame()
	if tt.HasText("work one") {
		t.Fatalf("the working row is drawn before it exists: %q", tt.Texts())
	}
	list = append(list, &herdr.Agent{Address: "work-one", Title: "work one", Status: "working"})
	tt.Frame()
	row, ok := tt.Find("work one")
	if !ok {
		t.Fatalf("the first working agent is not drawn: %q", tt.Texts())
	}
	// The row's own pixels in its slot: collapsed on the frame it appears,
	// and painting once the spring has unfolded it. A spinner keeps the
	// shelf asking for frames, so this is what tells the entrance apart.
	bg := app.T.Background
	ink := func() int {
		img := tt.Image()
		n := 0
		for y := int(row.Y) - 4; y < int(row.Y+18); y++ {
			for x := 8; x < 260; x++ {
				if p := img.RGBAAt(x, y); p.R != bg.R || p.G != bg.G || p.B != bg.B {
					n++
				}
			}
		}
		return n
	}
	if n := ink(); n != 0 {
		t.Fatalf("the working row is painted before its entrance: %d pixels", n)
	}
	tt.Advance(100 * time.Millisecond)
	sidebarShot(t, tt, "agents-shelf-new.png")
	if n := ink(); n < 20 {
		t.Fatalf("the working row did not unfold: %d pixels", n)
	}
	tt.Advance(600 * time.Millisecond)
	working, ok := tt.Find("Working")
	if !ok {
		t.Fatal("the working shelf header is not drawn")
	}
	if after, ok := tt.Find("work one"); !ok || after.Y <= working.Y {
		t.Fatalf("the working row at %v is not under its header at %v", after, working)
	}
}

// Folding a machine clips its spaces away as the groups below follow it up,
// and unfolding gives them back the same way.
func TestMachineFoldClipsItsSpaces(t *testing.T) {
	spaces := dragSpaces("local", "gpu-one", "gpu-two", "build-one")
	spaces[1].Machine, spaces[2].Machine, spaces[3].Machine = strp("gpu"), strp("gpu"), strp("build")
	machines := []*herdr.Machine{{Name: "gpu", State: "connected"}, {Name: "build", State: "connected"}}
	f := newSidebarDragTest(t, spaces, machines, 330)
	settleSidebar(t, f.tt)
	before := f.rect(t, "build").Y
	f.app.foldedMachines["gpu"] = true
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("folding a machine did not animate")
	}
	f.tt.Advance(60 * time.Millisecond)
	sidebarShot(t, f.tt, "machines-fold.png")
	mid := f.rect(t, "build").Y
	if mid >= before {
		t.Fatalf("the group below did not follow the fold: before %v, now %v", before, mid)
	}
	if _, ok := f.tt.Find("gpu-one"); !ok {
		t.Fatal("the folded rows vanished instead of clipping away")
	}
	settleSidebar(t, f.tt)
	if _, ok := f.tt.Find("gpu-one"); ok {
		t.Fatal("the folded rows are still drawn")
	}
	settled := f.rect(t, "build").Y
	if settled >= before-40 {
		t.Fatalf("the group below stopped short: before %v, settled %v", before, settled)
	}
	// Unfolding gives the rows back between the header and the group below.
	delete(f.app.foldedMachines, "gpu")
	f.tt.Frame()
	if !f.tt.FramePending() {
		t.Fatal("unfolding a machine did not animate")
	}
	f.tt.Advance(60 * time.Millisecond)
	sidebarShot(t, f.tt, "machines-unfold.png")
	if _, ok := f.tt.Find("gpu-one"); !ok {
		t.Fatalf("the unfolded rows are not drawn: %q", f.tt.Texts())
	}
	settleSidebar(t, f.tt)
	if f.rect(t, "gpu-one").Y <= f.rect(t, "gpu").Y {
		t.Fatalf("the unfolded rows are not under their header: %+v", f.rect(t, "gpu-one"))
	}
	nearY(t, f.rect(t, "gpu-two").Y, f.rect(t, "gpu-one").Y+28)
	nearY(t, f.rect(t, "build").Y, before)
}
