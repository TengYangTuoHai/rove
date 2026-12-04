package ui

import (
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// TestToggleSidebarCollapsesToNothingAndRestoresWidth closes the sidebar to
// no width at all, then opens it to the width it had.
func TestToggleSidebarCollapsesToNothingAndRestoresWidth(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.SidebarWidth = 300
	tt := myui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if got := app.sidebarShown; got < 299 || got > 301 {
		t.Fatalf("open sidebar width = %v, want 300", got)
	}

	app.toggleSidebar()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if got := app.sidebarShown; got > 0.5 {
		t.Fatalf("closed sidebar width = %v, want 0", got)
	}

	app.toggleSidebar()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if got := app.sidebarShown; got < 299 || got > 301 {
		t.Fatalf("reopened sidebar width = %v, want 300", got)
	}
}

// TestSidebarEdgeDragKeepsItsLimits drags the sidebar's edge past both ends:
// the width stays between the limits, and is the width the sidebar opens
// with again.
func TestSidebarEdgeDragKeepsItsLimits(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	tt := myui.NewTester(app.View, 1280, 820)
	tt.Frame()

	start := app.sidebarShown - 2
	tt.Press(start, 200)
	tt.Frame()
	for i := 1; i <= 10; i++ {
		tt.Move(start-float32(i*40), 200)
		tt.Frame()
	}
	tt.Release(start-400, 200)
	tt.Frame()
	if got := app.SidebarWidth; got < sidebarMinWidth-0.01 || got > sidebarMinWidth+0.01 {
		t.Fatalf("dragged left to %v, want %v", got, sidebarMinWidth)
	}
	if got := app.settings.SidebarWidth; got < sidebarMinWidth-0.01 || got > sidebarMinWidth+0.01 {
		t.Fatalf("saved width = %v, want %v", got, sidebarMinWidth)
	}

	edge := app.sidebarShown - 2
	tt.Press(edge, 200)
	tt.Frame()
	for i := 1; i <= 20; i++ {
		tt.Move(edge+float32(i*40), 200)
		tt.Frame()
	}
	tt.Release(edge+800, 200)
	tt.Frame()
	if got := app.SidebarWidth; got < sidebarMaxWidth-0.01 || got > sidebarMaxWidth+0.01 {
		t.Fatalf("dragged right to %v, want %v", got, sidebarMaxWidth)
	}
}

// TestSidebarStatePersistsBetweenLaunches keeps the sidebar's width and
// whether it is open in the app's own file.
func TestSidebarStatePersistsBetweenLaunches(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	first := NewApp(nil, ThemeByName("graphite"))
	first.LoadSettings()
	first.SidebarWidth = 320
	first.toggleSidebar()
	first.saveSettings()

	second := NewApp(nil, ThemeByName("graphite"))
	second.LoadSettings()
	if second.SidebarOpen {
		t.Error("the sidebar came back open")
	}
	if second.SidebarWidth != 320 {
		t.Errorf("sidebar width = %v, want 320", second.SidebarWidth)
	}
}

// TestSidebarFoldsPersistBetweenLaunches keeps the folded agents list, the
// folded machines, the folded projects and the working shelf's fold in the
// app's own file, and forgets a fold that is unfolded again.
func TestSidebarFoldsPersistBetweenLaunches(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	project := agentProject{Machine: "gpu", Folder: "/work/rove"}
	first := NewApp(nil, ThemeByName("graphite"))
	first.LoadSettings()
	first.toggleAgents()
	first.toggleMachine("gpu")
	first.toggleProject(project)
	first.toggleAgentShelf(agentWorking, false)
	first.saveSettings()

	second := NewApp(nil, ThemeByName("graphite"))
	second.LoadSettings()
	if !second.agentsCollapsed {
		t.Error("the agents list came back unfolded")
	}
	if !second.foldedMachines["gpu"] {
		t.Errorf("the folded machine came back unfolded: %v", second.foldedMachines)
	}
	if !second.foldedProjects[project.foldKey()] {
		t.Errorf("the folded project came back unfolded: %v", second.foldedProjects)
	}
	if second.agentsWorkingFold != agentsFoldOpen {
		t.Errorf("the working shelf came back %q, want it open", second.agentsWorkingFold)
	}

	second.toggleAgents()
	second.toggleMachine("gpu")
	second.toggleProject(project)
	second.toggleAgentShelf(agentWorking, true)
	second.saveSettings()

	third := NewApp(nil, ThemeByName("graphite"))
	third.LoadSettings()
	if third.agentsCollapsed {
		t.Error("the unfolded agents list came back folded")
	}
	if third.foldedMachines["gpu"] {
		t.Errorf("the unfolded machine came back folded: %v", third.foldedMachines)
	}
	if third.foldedProjects[project.foldKey()] {
		t.Errorf("the unfolded project came back folded: %v", third.foldedProjects)
	}
	if third.agentsWorkingFold != agentsFoldClosed {
		t.Errorf("the folded working shelf came back %q, want it closed", third.agentsWorkingFold)
	}
}

// TestSidebarRowsCutLongTextOneLineHigh draws a space's name and its git
// chip in a row too narrow for them: both end in an ellipsis on one line
// instead of wrapping into a second, which overflows their 26 px row.
func TestSidebarRowsCutLongTextOneLineHigh(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	name := "a-space-name-longer-than-the-sidebar-shows"
	branch := "feature/a-branch-name-longer-than-the-sidebar-shows"
	cases := []struct {
		what  string
		width float32
		text  string
		draw  func(c *myui.Context)
	}{
		{"a space's name", 90, name, func(c *myui.Context) {
			sp := &herdr.Space{ID: "sp1", Name: name}
			app.spaceRow(c, sp, []*herdr.Space{sp}, nil)
		}},
		{"a git chip's branch", 100, branch, func(c *myui.Context) {
			app.gitChip(c, branch)
		}},
		{"a machine's name", 70, "a-machine-name-longer-than-the-row-shows", func(c *myui.Context) {
			app.machineName(c, "a-machine-name-longer-than-the-row-shows")
		}},
	}
	for _, c := range cases {
		draw := c.draw
		tt := myui.NewTester(func(ctx *myui.Context) {
			myui.Column(ctx).Width(c.width).Children(func() { draw(ctx) })
		}, 400, 200)
		tt.Frame()
		r, ok := tt.Find(c.text)
		if !ok {
			t.Fatalf("%s: %q is not drawn", c.what, c.text)
		}
		if r.H > 20 {
			t.Errorf("%s is %v high at a %v wide row, so it wrapped: %v", c.what, r.H, c.width, r)
		}
	}
}

// TestAgentRowsLineUpWithSpaceRows keeps an agent's top line where a space's
// row is, and both rows' program tiles the same width, so the two lists share
// one text column, one surface and one hover.
func TestAgentRowsLineUpWithSpaceRows(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	sp := &herdr.Space{ID: "sp1", Name: "a-space"}
	ag := &herdr.Agent{SpaceName: "a-space", TabName: "a-tab", Status: "idle"}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Width(268).PaddingX(8).Gap(2).Children(func() {
			app.spaceRow(c, sp, []*herdr.Space{sp}, nil)
			app.agentRow(c, ag, "a-project")
		})
	}, 400, 200)
	tt.Frame()
	space, ok := tt.Find("a-space")
	if !ok {
		t.Fatal("the space row is not drawn")
	}
	agent, ok := tt.Find("a-space · a-tab")
	if !ok {
		t.Fatal("the agent row is not drawn")
	}
	if got := agent.Y - space.Y; got != 28 {
		t.Errorf("the agent's top line starts %v below the space row, want 28: a space row and the 2 px gap", got)
	}
	if got := agent.X - space.X; got != 0 {
		t.Errorf("the agent's name starts %v past the space's, want them in one column", got)
	}
}

// TestSpaceRowWearsItsAgentsProgramTile gives a space with an agent that
// agent's app tile, and keeps the initial tile for a space without one.
func TestSpaceRowWearsItsAgentsProgramTile(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	sp := &herdr.Space{ID: "sp1", Name: "alpha"}
	draw := func(states map[string]spaceState) *myui.Tester {
		tt := myui.NewTester(func(c *myui.Context) {
			myui.Column(c).Width(260).PaddingX(8).Children(func() {
				app.spaceRow(c, sp, []*herdr.Space{sp}, states)
			})
		}, 300, 60)
		tt.Frame()
		return tt
	}
	// A pixel in the tile's fill, two in from its left edge on the row's
	// middle line, so it lands beside the logo rather than on it.
	tileX := int(8 + 8 + 2)
	tileY := int(sideRowHeight / 2)
	withAgent := draw(map[string]spaceState{
		"sp1": {status: "working", program: herdr.ProgramInfo{Key: "codex", Name: "Codex", Icon: "codex"}},
	})
	if p := withAgent.Image().RGBAAt(tileX, tileY); p.R < 235 || p.G < 235 || p.B < 235 {
		t.Errorf("the space's tile = %v, want its agent's light Codex tile", p)
	}
	if withAgent.HasText("A") {
		t.Error("the space drew its initial over its agent's program tile")
	}
	withNode := draw(map[string]spaceState{
		"sp1": {program: herdr.ProgramInfo{Key: "node", Name: "node", Icon: "node", Tint: true}},
	})
	if p := withNode.Image().RGBAAt(tileX, tileY); p.G <= p.R || p.G <= p.B || p.G < 140 {
		t.Errorf("the node tile = %v, want the program's green tile", p)
	}
	if withNode.HasText("A") {
		t.Error("the space drew its initial over its terminal's program tile")
	}
	withoutAgent := draw(nil)
	if !withoutAgent.HasText("A") {
		t.Error("the space without an agent did not draw its initial")
	}
	if p := withoutAgent.Image().RGBAAt(tileX, tileY); p.R > 235 && p.G > 235 && p.B > 235 {
		t.Errorf("the initial tile = %v, want the space's own color", p)
	}
}

// TestAgentRowNamesItsProjectAndMachine draws the agents list's second line:
// the project on the left, under the name, and the machine at the right. An
// agent on this computer says so in the same place.
func TestAgentRowNamesItsProjectAndMachine(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	draw := func(ag *herdr.Agent, project string) *myui.Tester {
		tt := myui.NewTester(func(c *myui.Context) {
			myui.Column(c).Width(268).PaddingX(8).Children(func() {
				app.agentRow(c, ag, project)
			})
		}, 400, 120)
		tt.Frame()
		return tt
	}

	remote := draw(&herdr.Agent{SpaceName: "build", Machine: "gpu", Status: "working"}, "rove")
	if texts := remote.Texts(); !slices.Equal(texts, []string{"build", "rove", "gpu"}) {
		t.Fatalf("a remote agent's row = %q, want its name, project and machine", texts)
	}
	name, _ := remote.Find("build")
	project, _ := remote.Find("rove")
	machine, _ := remote.Find("gpu")
	if project.Y <= name.Y {
		t.Errorf("the project starts at %v, not under the name at %v", project.Y, name.Y)
	}
	if project.X != name.X {
		t.Errorf("the project starts at %v, not in the name's column at %v", project.X, name.X)
	}
	if machine.X <= project.X {
		t.Errorf("the machine starts at %v, not after the project at %v", machine.X, project.X)
	}
	if d := machine.Y + machine.H/2 - (project.Y + project.H/2); d > 1 || d < -1 {
		t.Errorf("the machine's chip sits %v off the project's line, want them together", d)
	}

	local := draw(&herdr.Agent{SpaceName: "notes", Status: "working"}, "rove")
	if texts := local.Texts(); !slices.Equal(texts, []string{"notes", "rove"}) {
		t.Fatalf("an agent on this computer = %q, want its name and project only", texts)
	}
}

// strp is a pointer to a string, for the terminal records' nullable fields.
func strp(s string) *string { return &s }

// worker is a terminal as herdr-core lists one: a program started from
// another terminal carries that terminal as its parent.
func worker(address, parent, name string) *herdr.Terminal {
	term := &herdr.Terminal{Address: address, State: "live", Name: strp(name)}
	if parent != "" {
		term.Parent = strp(parent)
	}
	return term
}

// TestSubAgentsHangUnderTheirParent draws the tree the agents list adds under
// an agent: its live sub-agents, depth first, with the lines that lead to
// them. A sub-agent a pane already shows is a row of its own, so only its own
// sub-agents are added there, and a finished one is gone.
func TestSubAgentsHangUnderTheirParent(t *testing.T) {
	root := worker("t1", "", "router")
	first := worker("t2", "t1", "worker one")
	first.Status = &herdr.Status{State: "working"}
	shown := worker("t3", "t1", "given a pane")
	deep := worker("t4", "t2", "its own worker")
	inside := worker("t5", "t3", "inside the pane's worker")
	gone := worker("t6", "t1", "finished")
	gone.State = "finished"
	all := []*herdr.Terminal{root, first, shown, deep, inside, gone}

	rows := subAgents(all, map[string]bool{"t3": true}, "t1", nil, 0)
	want := []struct {
		address string
		lines   []string
	}{
		{"t2", []string{"├"}},
		{"t4", []string{"│", "└"}},
		// t3 has a pane: no row of its own here, but its worker hangs under
		// the last line still.
		{"t5", []string{"└"}},
	}
	if len(rows) != len(want) {
		t.Fatalf("sub-agents: got %d, want %d: %+v", len(rows), len(want), rows)
	}
	for i, w := range want {
		if got := rows[i].Term.Address; got != w.address {
			t.Fatalf("row %d: %s, want %s", i, got, w.address)
		}
		if got := strings.Join(rows[i].Lines, ""); got != strings.Join(w.lines, "") {
			t.Fatalf("row %d's lines: %q, want %q", i, got, strings.Join(w.lines, ""))
		}
	}
}

// TestSubAgentWordsReadAsTheListShowsThem keeps a sub-agent's word: an error
// is a block, and done is idle, because it reports to its parent.
func TestSubAgentWordsReadAsTheListShowsThem(t *testing.T) {
	cases := map[string]string{"error": "blocked", "done": "idle", "working": "working", "blocked": "blocked", "": ""}
	for word, want := range cases {
		if got := subWord(word); got != want {
			t.Errorf("subWord(%q) = %q, want %q", word, got, want)
		}
	}
	subs := []subRow{{Term: &herdr.Terminal{Status: &herdr.Status{State: "error"}}}}
	if got := sectionWord("working", subs); got != "blocked" {
		t.Errorf("a worker in error puts its parent under %q, want blocked", got)
	}
	if got := sectionWord("done", nil); got != "done" {
		t.Errorf("an agent with no workers keeps its word: %q", got)
	}
}

// TestSubAgentRowIsIndentedUnderItsParent draws a sub-agent's row: it says the
// worker's name, its program's logo and its status, shifted in from the
// parent's name by the tree line.
func TestSubAgentRowIsIndentedUnderItsParent(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	ag := &herdr.Agent{SpaceName: "a-space", Status: "done"}
	sub := subRow{Term: worker("t2", "t1", "w-core-agents-visible"), Lines: []string{"└"}}
	sub.Term.Status = &herdr.Status{App: "pi", State: "working"}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Width(268).PaddingX(8).Gap(2).Children(func() {
			app.agentRow(c, ag, "a-project")
			app.subAgentRow(c, sub)
		})
	}, 400, 200)
	tt.Frame()

	parent, ok := tt.Find("a-space")
	if !ok {
		t.Fatal("the parent row is not drawn")
	}
	name, ok := tt.Find("w-core-agents-visible")
	if !ok {
		t.Fatal("the sub-agent's row is not drawn")
	}
	if want := agentRowHeight + 2; name.Y-parent.Y != want {
		t.Errorf("the sub-agent's row starts %v below its parent's, want %v: %v px parent rows with the 2 px gap", name.Y-parent.Y, want, agentRowHeight)
	}
	if name.X <= parent.X {
		t.Errorf("the sub-agent's name starts at %v, not indented past the parent's at %v", name.X, parent.X)
	}
	if _, ok := tt.Find("└"); !ok {
		t.Error("the tree line that leads to the sub-agent is not drawn")
	}
}

// TestPeekSelectsItsSubAgentRow keeps the row selected while its worker is
// shown, moves the selection with the peek, and clears it when the peek closes.
func TestPeekSelectsItsSubAgentRow(t *testing.T) {
	RegisterFonts()
	for _, theme := range []string{"graphite", "paper"} {
		t.Run(theme, func(t *testing.T) {
			app := NewApp(&herdr.Session{}, ThemeByName(theme))
			parent := &herdr.Agent{SpaceName: "parent", Focused: true}
			rows := []subRow{
				{Term: worker("t2", "t1", "first worker"), Lines: []string{"├"}},
				{Term: worker("remote/t2", "t1", "remote worker"), Lines: []string{"└"}},
			}
			tt := myui.NewTester(func(c *myui.Context) {
				myui.Column(c).Width(268).PaddingX(8).Gap(2).Background(app.T.Chrome).Children(func() {
					app.agentRow(c, parent, "parent-project")
					for _, sub := range rows {
						app.subAgentRow(c, sub)
					}
				})
			}, 400, 200)
			tt.Frame()
			pixel := func(name string) [4]uint32 {
				t.Helper()
				bounds, ok := tt.Find(name)
				if !ok {
					t.Fatalf("row %q is not drawn", name)
				}
				r, g, b, a := tt.Image().At(12, int(bounds.Y+bounds.H/2)).RGBA()
				return [4]uint32{r, g, b, a}
			}
			selected, plain := pixel("parent"), pixel("first worker")
			if selected == plain {
				t.Fatal("the focused parent has no distinct selection background")
			}
			check := func(wantFirst, wantRemote [4]uint32) {
				t.Helper()
				tt.Frame()
				if got := pixel("first worker"); got != wantFirst {
					t.Errorf("first worker background = %v, want %v", got, wantFirst)
				}
				if got := pixel("remote worker"); got != wantRemote {
					t.Errorf("remote worker background = %v, want %v", got, wantRemote)
				}
			}
			check(plain, plain)
			tt.Click("first worker")
			check(selected, plain) // Selected also takes priority over hover.
			tt.Move(350, 150)
			check(selected, plain)
			tt.Click("remote worker")
			check(plain, selected)
			tt.Move(350, 150)
			check(plain, selected)
			app.OpenOverlay("help")
			check(plain, plain)
			app.OpenOverlay("peek")
			check(plain, selected)
			app.CloseOverlay()
			check(plain, plain)
		})
	}
}

// TestAgentRowTilesFollowTheirProgram draws the program at the front of a
// row as a brand tile: Codex, Prime and Pi are light with logos of their own
// colors, while Claude and oh-my-pi carry their brand colors with light
// logos.
func TestAgentRowTilesFollowTheirProgram(t *testing.T) {
	RegisterFonts()
	cases := []struct {
		name    string
		program herdr.ProgramInfo
		back    func(color.RGBA) bool
		logo    func(color.RGBA) bool
	}{
		{
			"codex", herdr.ProgramInfo{Key: "codex", Name: "Codex", Icon: "codex"},
			func(p color.RGBA) bool { return p.R > 235 && p.G > 235 && p.B > 235 },
			func(p color.RGBA) bool { return p.R < 80 && p.G < 80 && p.B < 80 },
		},
		{
			"prime", herdr.ProgramInfo{Key: "prime-agent", Name: "Prime", Icon: "prime-agent", Tint: true},
			func(p color.RGBA) bool { return p.R > 225 && p.G > 215 && p.B > 205 && p.R >= p.G && p.G >= p.B },
			func(p color.RGBA) bool { return p.R < 80 && p.G < 80 && p.B < 80 },
		},
		{
			"pi", herdr.ProgramInfo{Key: "pi", Name: "Pi", Icon: "pi"},
			func(p color.RGBA) bool { return p.R > 235 && p.G > 235 && p.B > 235 },
			// The three blocks of pi.dev keep their own colors on the light
			// tile: the salmon one is the largest.
			func(p color.RGBA) bool {
				return p.R > 220 && p.G > 120 && p.G < 175 && p.B > 105 && p.B < 155
			},
		},
		{
			"omp", herdr.ProgramInfo{Key: "omp", Name: "oh-my-pi", Icon: "omp", Tint: true},
			// The pink-to-violet gradient of the fork's π mark (omp.sh).
			func(p color.RGBA) bool { return p.R > 140 && p.G < 140 && p.B > 190 },
			// The π's strokes are thin at tile size: its ink is the light
			// pixels they leave on the gradient, as the agent glyph's is.
			func(p color.RGBA) bool { return p.R > 200 && p.G > 200 && p.B > 200 },
		},
		{
			"claude", herdr.ProgramInfo{Key: "claude", Name: "Claude Code", Icon: "claude"},
			func(p color.RGBA) bool { return p.R > 190 && p.G > 110 && p.G < 180 && p.B < 160 },
			func(p color.RGBA) bool { return p.R > 235 && p.G > 235 && p.B > 235 },
		},
		{
			"unknown", herdr.ProgramInfo{Key: "unknown", Name: "Unknown", Icon: "agent", Tint: true},
			func(p color.RGBA) bool { return p.B > 40 && p.B >= p.R && p.B > p.G },
			// A stroke icon at tile size is thin: its ink is the lighter
			// pixels its strokes leave on the dark tile.
			func(p color.RGBA) bool { return p.R > 120 && p.G > 120 && p.B > 120 },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
			ag := &herdr.Agent{
				Title:   tc.name,
				Program: tc.program,
			}
			tt := myui.NewTester(func(c *myui.Context) {
				myui.Column(c).Width(240).Background(app.T.Chrome).Children(func() {
					app.agentRow(c, ag, "rove")
				})
			}, 260, 60)
			tt.Frame()
			img := tt.Image()
			// The tile starts at the row's 8 px inset and centers on the
			// two-line row; the logo's ink is counted over the whole tile.
			tileX := 8
			tileY := int((agentRowHeight - sideTileHeight) / 2)
			if back := img.RGBAAt(tileX+2, tileY+int(sideTileHeight/2)); !tc.back(back) {
				t.Errorf("tile background = %v, want the program's own color", back)
			}
			marks := 0
			for y := tileY; y < tileY+int(sideTileHeight); y++ {
				for x := tileX; x < tileX+int(sideTileWidth); x++ {
					if tc.logo(img.RGBAAt(x, y)) {
						marks++
					}
				}
			}
			if marks < 12 {
				t.Errorf("the logo has only %d pixels of its ink", marks)
			}
		})
	}
}

// TestAgentRowCentersItsProgramTile keeps the tile in the middle of the whole
// two-line row, not on the title line above the project: the program leads
// the row, and both of its lines run beside it.
func TestAgentRowCentersItsProgramTile(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	ag := &herdr.Agent{
		Title:   "codex",
		Program: herdr.ProgramInfo{Key: "codex", Name: "Codex", Icon: "codex"},
	}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Width(240).Background(app.T.Chrome).Children(func() {
			app.agentRow(c, ag, "rove")
		})
	}, 260, 60)
	tt.Frame()
	img := tt.Image()
	top, bottom := -1, -1
	for y := 0; y < int(agentRowHeight); y++ {
		p := img.RGBAAt(10, y)
		if p.R > 235 && p.G > 235 && p.B > 235 {
			if top < 0 {
				top = y
			}
			bottom = y
		}
	}
	if top < 0 {
		t.Fatal("the program tile is not drawn")
	}
	// The tile centers on the two-line row. Its fill starts a pixel inside
	// the box, under the border, and ends a pixel above the bottom one.
	if want := int((agentRowHeight-sideTileHeight)/2) + 1; top != want {
		t.Errorf("the program tile starts at %v, want the centered tile top at %v", top, want)
	}
	if got := bottom - top + 1; got != int(sideTileHeight)-2 {
		t.Errorf("the program tile is %v high, want %v", got, sideTileHeight-2)
	}
}

// TestSubAgentRowPeeksAtItsWorker draws a worker's row: a click looks at the
// worker over the tab, as Herdr's agents list does, and gives it no pane
// before the peek's own keep asks for one.
func TestSubAgentRowPeeksAtItsWorker(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	ag := &herdr.Agent{SpaceName: "a-space", Status: "done"}
	sub := subRow{Term: worker("t2", "t1", "w-core-agents-visible"), Lines: []string{"\u2514"}}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Width(268).PaddingX(8).Gap(2).Children(func() {
			app.agentRow(c, ag, "a-project")
			app.subAgentRow(c, sub)
		})
	}, 400, 200)
	tt.Frame()

	name, ok := tt.Find("w-core-agents-visible")
	if !ok {
		t.Fatal("the sub-agent's row is not drawn")
	}
	parent, ok := tt.Find("a-space")
	if !ok {
		t.Fatal("the parent row is not drawn")
	}
	tt.Move(parent.X+2, parent.Y+parent.H/2)
	tt.Frame()
	if got := tt.Cursor(); got != myui.CursorPointer {
		t.Errorf("the cursor is %v over an agent, want pointer", got)
	}

	at := [2]float32{name.X + 2, name.Y + name.H/2}
	tt.Move(at[0], at[1])
	tt.Frame()
	if got := tt.Cursor(); got != myui.CursorPointer {
		t.Errorf("the cursor is %v over a sub-agent, want pointer", got)
	}

	tt.ClickAt(at[0], at[1])
	tt.Frame()
	if app.overlay != "peek" {
		t.Fatalf("the click opened %q, want the peek", app.overlay)
	}
	if addr := app.peek.addr; addr != "t2" {
		t.Errorf("the peek looks at %q, want t2", addr)
	}
}
