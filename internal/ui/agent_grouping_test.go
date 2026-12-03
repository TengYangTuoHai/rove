package ui

import (
	"slices"
	"testing"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

func TestAgentGroupingMenuChangesAndPersistsFromSidebar(t *testing.T) {
	RegisterFonts()
	t.Setenv("ROVE_HOME", t.TempDir())
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.LoadSettings()
	app.setLanguage("en")
	tt := myui.NewTester(app.View, 1280, 820)
	tt.Frame()
	choose := func(label string) {
		t.Helper()
		if err := tt.Click("Group agents"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("Show by status") || !tt.HasText("Show by project") {
			t.Fatalf("grouping choices missing: %q", tt.Texts())
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if app.overlay != "" {
			t.Fatalf("selection left overlay %q open", app.overlay)
		}
	}
	if app.settings.AgentsGrouping != agentsByStatus || app.agentGroupingMenu()[0].Icon != "check" {
		t.Fatal("existing status grouping is not the default selection")
	}
	choose("Show by project")
	if app.settings.AgentsGrouping != agentsByProject || app.agentGroupingMenu()[1].Icon != "check" {
		t.Fatal("project grouping did not become selected")
	}
	second := NewApp(nil, ThemeByName("graphite"))
	second.LoadSettings()
	if second.settings.AgentsGrouping != agentsByProject {
		t.Fatal("project grouping did not survive a new launch")
	}
	// The entry remains available with no agents and with the list folded.
	app.toggleAgents()
	tt.Frame()
	choose("Show by status")
	if !app.agentsCollapsed {
		t.Fatal("changing grouping unexpectedly unfolded the list")
	}
	third := NewApp(nil, ThemeByName("graphite"))
	third.LoadSettings()
	if third.settings.AgentsGrouping != agentsByStatus || !third.agentsCollapsed {
		t.Fatalf("status selection or fold did not persist: %+v", third.settings)
	}
}

func TestAgentProjectsUseMachineAndFullWorkingDirectory(t *testing.T) {
	list := []*herdr.Agent{
		{Address: "foreground", Space: "first", SpaceName: "renamed"},
		{Address: "same-cwd", Space: "second", SpaceName: "another name"},
		{Address: "same-name", Space: "first"},
		{Address: "remote", Space: "first", Machine: "gpu"},
		{Address: "space-fallback", Space: "first"},
		{Address: "remote-fallback", Space: "first", Machine: "gpu"},
		{Address: "unknown"},
		{Address: "remote-unknown", Machine: "gpu"},
		{Address: "windows"},
	}
	all := []*herdr.Terminal{
		{Address: "foreground", Cwd: "/shell", Foreground: &herdr.Foreground{Cwd: "/work/rove/"}},
		{Address: "same-cwd", Cwd: "/work/./rove", Foreground: &herdr.Foreground{}},
		{Address: "same-name", Cwd: "/other/rove"},
		{Address: "remote", Cwd: "/work/rove"},
		{Address: "space-fallback"},
		{Address: "windows", Cwd: `C:\work\other`},
	}
	places := []*herdr.Space{
		{ID: "first", Name: "renamed", Folder: "/fallback"},
		{ID: "second", Folder: "/different"},
		{ID: "first", Machine: strp("gpu"), Folder: "/remote-fallback"},
	}
	groups := agentProjects(list, all, places, nil)
	if len(groups) != 8 {
		t.Fatalf("got %d projects, want 8: %+v", len(groups), groups)
	}
	byProject := map[agentProject]agentProjectGroup{}
	for _, group := range groups {
		byProject[group.agentProject] = group
	}
	shared := byProject[agentProject{Folder: "/work/rove"}]
	if len(shared.Agents) != 2 || shared.Label != "/work/rove" {
		t.Fatalf("equal cwd across spaces was not merged/disambiguated: %+v", shared)
	}
	for _, want := range []struct {
		project agentProject
		address string
		label   string
	}{
		{agentProject{Folder: "/other/rove"}, "same-name", "/other/rove"},
		{agentProject{Machine: "gpu", Folder: "/work/rove"}, "remote", "/work/rove"},
		{agentProject{Folder: "/fallback"}, "space-fallback", "fallback"},
		{agentProject{Machine: "gpu", Folder: "/remote-fallback"}, "remote-fallback", "remote-fallback"},
		{agentProject{}, "unknown", ""},
		{agentProject{Machine: "gpu"}, "remote-unknown", ""},
		{agentProject{Folder: "C:/work/other"}, "windows", "other"},
	} {
		group, ok := byProject[want.project]
		if !ok || len(group.Agents) != 1 || group.Agents[0].Address != want.address || group.Label != want.label {
			t.Errorf("project %+v = %+v, want agent %s and label %q", want.project, group, want.address, want.label)
		}
	}
	if groups[len(groups)-1].Folder != "" || groups[len(groups)-2].Folder != "" {
		t.Fatal("unknown projects did not sort last")
	}
	// A live cwd change moves the agent on the next render, without a restart.
	all[1].Cwd = "/new-project"
	groups = agentProjects(list, all, places, nil)
	if len(groups) != 9 {
		t.Fatalf("cwd change did not create a new project: %+v", groups)
	}
}

func TestAgentGroupingKeepsPrioritySubAgentsAndRows(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.setLanguage("en")
	list := []*herdr.Agent{
		{Address: "idle", Title: "idle parent", Status: "idle", At: 100},
		{Address: "work-old", Title: "older work", Status: "working", At: 1},
		{Address: "work-new", Title: "newer work", Status: "working", At: 2},
		{Address: "done-old", Title: "older done", Status: "done", At: 1},
		{Address: "done-new", Title: "newer done", Status: "done", At: 2},
		{Address: "blocked", Title: "blocked parent", Status: "blocked"},
		{Address: "pinned", Title: "pinned parent", Status: "working", Pinned: true},
	}
	original := append([]*herdr.Agent(nil), list...)
	all := []*herdr.Terminal{}
	for _, ag := range list {
		all = append(all, &herdr.Terminal{Address: ag.Address, Cwd: "/work/rove"})
	}
	child := worker("child", "idle", "worker needs approval")
	child.Cwd = "/other/project"
	child.Status = &herdr.Status{State: "blocked"}
	all = append(all, child)
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Size(268, 600).Gap(2).Children(func() {
			app.agentGroups(c, list, all, nil)
		})
	}, 400, 700)
	checkOrder := func(names []string) {
		t.Helper()
		last := float32(-1)
		for _, name := range names {
			rect, ok := tt.Find(name)
			if !ok || rect.Y <= last {
				t.Fatalf("row %q is missing/out of order: %q", name, tt.Texts())
			}
			last = rect.Y
		}
	}
	tt.Frame()
	for _, label := range []string{"Active", "Working"} {
		if !tt.HasText(label) {
			t.Errorf("status section %q missing", label)
		}
	}
	// Neither a pin nor a finished turn is a section of its own: the pin is
	// no news, and a finished turn is a mark on the row it finished in.
	for _, gone := range []string{"Pinned", "Done"} {
		if tt.HasText(gone) {
			t.Errorf("status section %q is still drawn: %q", gone, tt.Texts())
		}
	}
	if !tt.HasText("rove") {
		t.Fatalf("status rows do not name their project: %q", tt.Texts())
	}
	if _, ok := tt.Find("/work/rove"); ok {
		t.Fatalf("a status row shows a project path: %q", tt.Texts())
	}
	// Active leads with the rows that wait on a person, then those in hand,
	// and the finished turns last: a done row never pushes past a blocked
	// one, however recent its turn was.
	checkOrder([]string{"idle parent", "worker needs approval", "blocked parent", "newer done", "older done", "newer work", "older work", "pinned parent"})
	app.settings.AgentsGrouping = agentsByProject
	tt.Frame()
	if !tt.HasText("rove") || tt.HasText("Working") || tt.HasText("Done") || tt.HasText("project") {
		t.Fatalf("project headers/sub-agent attachment incorrect: %q", tt.Texts())
	}
	checkOrder([]string{"rove", "idle parent", "worker needs approval", "blocked parent", "newer done", "older done", "newer work", "older work", "pinned parent"})
	if !slices.Equal(list, original) {
		t.Fatal("grouping mutated the source list")
	}
}

// TestAgentStatusShelvesStayAtBottomAndExpandUpward folds working and done
// TestAgentWorkingShelfOpensItselfUntilFolded shows the working shelf's rows
// as soon as it has any, against the bottom of the list, and folds them away
// only when a person clicks its header: that fold outlasts the rows it hides.
// A finished turn is no shelf of its own, and stays in the list above.
func TestAgentWorkingShelfOpensItselfUntilFolded(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	list := []*herdr.Agent{
		{Address: "work-one", Title: "work one", Status: "working", At: 2},
		{Address: "work-two", Title: "work two", Status: "working", At: 1},
		{Address: "done-one", Title: "done one", Status: "done"},
		{Address: "idle-one", Title: "idle one", Status: "idle"},
	}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Size(268, 500).Children(func() {
			app.agentStatusView(c, list, nil, nil)
		})
	}, 400, 700)
	tt.Frame()
	// A finished turn is no shelf of its own: it is a row in the list, with
	// the mark that says how it ended.
	if !tt.HasText("done one") || !tt.HasText("idle one") {
		t.Fatalf("a finished turn left the active list: %q", tt.Texts())
	}
	if tt.HasText("Done") {
		t.Fatalf("the done shelf is still drawn: %q", tt.Texts())
	}
	// Work in hand shows itself without a click.
	if !tt.HasText("work one") || !tt.HasText("work two") {
		t.Fatalf("the working shelf kept its rows folded: %q", tt.Texts())
	}
	if app.agentsWorkingFold != "" {
		t.Errorf("a shelf nobody folded remembers %q", app.agentsWorkingFold)
	}
	working, ok := tt.Find("Working")
	if !ok {
		t.Fatal("working shelf header is not drawn")
	}
	row, ok := tt.Find("work two")
	if !ok || row.Y <= working.Y {
		t.Fatalf("the shelf's rows at %v are not under its header at %v", row.Y, working.Y)
	}
	if row.Y+row.H < 470 {
		t.Fatalf("the shelf's rows end at %v, not against the bottom of the 500 px list", row.Y+row.H)
	}
	idle, ok := tt.Find("idle one")
	if !ok {
		t.Fatal("the active row is not drawn")
	}

	// Clicking the header folds the rows away, and the fold stands.
	if err := tt.Click("Working"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("work one") || tt.HasText("work two") {
		t.Fatalf("clicking the header left its rows showing: %q", tt.Texts())
	}
	if app.agentsWorkingFold != agentsFoldClosed || app.settings.AgentsWorkingFold != agentsFoldClosed {
		t.Fatalf("the fold was not kept: %q, saved %q", app.agentsWorkingFold, app.settings.AgentsWorkingFold)
	}
	folded, ok := tt.Find("Working")
	if !ok || folded.Y+folded.H < 480 {
		t.Fatalf("the folded header is not against the bottom of the list: %+v", folded)
	}

	// Clicking again opens it, and the list above keeps its place.
	if err := tt.Click("Working"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("work one") || !tt.HasText("work two") {
		t.Fatalf("the shelf did not open on the second click: %q", tt.Texts())
	}
	if app.agentsWorkingFold != agentsFoldOpen {
		t.Errorf("an opened shelf remembers %q, want it open", app.agentsWorkingFold)
	}
	if after, ok := tt.Find("idle one"); !ok || after.Y != idle.Y {
		t.Fatalf("the active row moved from %v to %v while the shelf opened", idle.Y, after.Y)
	}
}

// TestAgentWorkingShelfFoldsEmpty is the shelf of an idle machine: its header
// still counts, and there are no rows for it to open.
func TestAgentWorkingShelfFoldsEmpty(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	list := []*herdr.Agent{{Address: "idle-one", Title: "idle one", Status: "idle"}}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Size(268, 300).Children(func() {
			app.agentStatusView(c, list, nil, nil)
		})
	}, 400, 400)
	tt.Frame()
	working, ok := tt.Find("Working")
	if !ok {
		t.Fatal("the empty working shelf is not drawn")
	}
	if working.Y+working.H < 280 {
		t.Fatalf("the empty shelf ends at %v, not against the bottom of the 300 px list", working.Y+working.H)
	}
	if err := tt.Click("Working"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("idle one") {
		t.Fatalf("folding an empty shelf lost the active rows: %q", tt.Texts())
	}
}

func TestAgentProjectHeadersDisambiguateWithoutWrapping(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.settings.AgentsGrouping = agentsByProject
	folders := []string{"/very/long/first/location/rove", "/very/long/second/location/rove"}
	list := []*herdr.Agent{
		{Address: "first", Title: "first agent", Status: "working"},
		{Address: "second", Title: "second agent", Status: "idle", Machine: "gpu"},
	}
	all := []*herdr.Terminal{{Address: "first", Cwd: folders[0]}, {Address: "second", Cwd: folders[1]}}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Width(sidebarMinWidth).Gap(2).Children(func() {
			app.agentGroups(c, list, all, nil)
		})
	}, 300, 200)
	tt.Frame()
	for _, folder := range folders {
		r, ok := tt.Find(folder)
		if !ok || r.H > 20 || r.X+r.W > sidebarMinWidth {
			t.Errorf("project header %q missing, wrapped or overflowed: %v", folder, r)
		}
	}
	if !tt.HasText("gpu") || !tt.HasText("first agent") || !tt.HasText("second agent") {
		t.Fatalf("remote identity or agent disappeared: %q", tt.Texts())
	}
}

func TestAgentGroupingSettingsFallbackAndLocalization(t *testing.T) {
	for _, data := range []string{`{}`, `{"agents_grouping":"future"}`, `{"agents_grouping":null}`, `{"agents_grouping":7}`} {
		if got := readSettings([]byte(data), defaultSettings()).AgentsGrouping; got != agentsByStatus {
			t.Errorf("%s selected %q, want status", data, got)
		}
	}
	RegisterFonts()
	for _, tc := range []struct{ language, status, project, unknown string }{
		{"en", "Show by status", "Show by project", "Unknown project"},
		{"zh", "按状态显示", "按项目显示", "未知项目"},
		{"zh-Hant", "按狀態顯示", "按專案顯示", "未知專案"},
		{"ja", "状態別に表示", "プロジェクト別に表示", "不明なプロジェクト"},
	} {
		t.Run(tc.language, func(t *testing.T) {
			app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
			app.systemLanguage = tc.language
			app.setLanguage("system")
			menu := app.agentGroupingMenu()
			if menu[0].Label != tc.status || menu[1].Label != tc.project {
				t.Fatalf("grouping menu not localized: %+v", menu)
			}
			app.settings.AgentsGrouping = agentsByProject
			tt := myui.NewTester(func(c *myui.Context) {
				myui.Column(c).Width(200).Children(func() {
					app.agentGroups(c, []*herdr.Agent{{Address: "missing", Title: "Unknown session", Status: "idle"}}, nil, nil)
				})
			}, 300, 120)
			tt.Frame()
			if !tt.HasText(tc.unknown) || !tt.HasText("Unknown session") {
				t.Fatalf("unknown project lost its localized header or agent: %q", tt.Texts())
			}
		})
	}
}

// TestAgentRowOffersItsDoneButtonOnHover draws the person's done button on the
// row under the pointer, and offers to take a mark back while it stands. A
// completion the program reported is already done, and a turn still running
// has not finished: neither has a mark to make.
func TestAgentRowOffersItsDoneButtonOnHover(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.setLanguage("en")
	ag := &herdr.Agent{Address: "a", Title: "an agent", Status: "idle"}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Size(268, 200).Children(func() {
			app.agentRow(c, ag, "rove")
		})
	}, 300, 300)
	tt.Frame()
	if tt.HasText("Mark as done") || tt.HasText("Mark as not done") {
		t.Fatalf("done button showing without the pointer: %q", tt.Texts())
	}
	tt.Move(40, 20)
	tt.Frame()
	if !tt.HasText("Mark as done") {
		t.Fatalf("hovered row has no done button: %q", tt.Texts())
	}
	// Pressing it is harmless even when the session holds no such
	// terminal, as a test session does not.
	if err := tt.Click("Mark as done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// A mark a person made stands in place of the status, and can be taken
	// back without the pointer over it.
	ag.Marked = true
	tt.Move(1, 250)
	tt.Frame()
	if !tt.HasText("Mark as not done") || tt.HasText("Mark as done") {
		t.Fatalf("marked row does not show its mark to take back: %q", tt.Texts())
	}
	// A turn still running has not finished, so it offers no mark to make.
	ag.Marked, ag.Status = false, "working"
	tt.Move(40, 20)
	tt.Frame()
	if tt.HasText("Mark as done") {
		t.Fatalf("a working agent offers its done button: %q", tt.Texts())
	}
	// A finished agent has nothing to mark.
	ag.Status = "done"
	tt.Move(1, 250)
	tt.Frame()
	tt.Move(40, 20)
	tt.Frame()
	if tt.HasText("Mark as done") {
		t.Fatalf("a done agent still offers its done button: %q", tt.Texts())
	}
}

// TestAgentListKeepsItsLastRowOffTheFooter draws the working shelf alone in a
// column: its last row ends the inset off the bottom, so the list reads as a
// group of its own above the footer's line rather than running into it.
func TestAgentListKeepsItsLastRowOffTheFooter(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	list := []*herdr.Agent{{Address: "work-one", Title: "work one", Status: "working", Focused: true}}
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Size(268, 300).Background(app.T.Chrome).Children(func() {
			app.agentStatusView(c, list, nil, nil)
		})
	}, 300, 320)
	tt.Frame()
	img := tt.Image()
	chrome := app.T.Chrome
	bottom := -1
	for y := 299; y >= 0; y-- {
		if p := img.RGBAAt(20, y); p.R != chrome.R || p.G != chrome.G || p.B != chrome.B {
			bottom = y
			break
		}
	}
	if bottom < 0 {
		t.Fatal("the shelf's row is not drawn")
	}
	if want := 300 - int(agentListInset) - 1; bottom != want {
		t.Errorf("the shelf's row ends at %v, want %v: %v px off the list's bottom", bottom, want, agentListInset)
	}
}
