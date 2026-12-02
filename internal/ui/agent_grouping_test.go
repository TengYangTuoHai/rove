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
	app.agentsWorkingExpanded = true
	app.agentsDoneExpanded = true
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
	for _, label := range []string{"Pinned", "Active", "Working", "Done"} {
		if !tt.HasText(label) {
			t.Errorf("status section %q missing", label)
		}
	}
	if !tt.HasText("rove") {
		t.Fatalf("status rows do not name their project: %q", tt.Texts())
	}
	if _, ok := tt.Find("/work/rove"); ok {
		t.Fatalf("a status row shows a project path: %q", tt.Texts())
	}
	checkOrder([]string{"pinned parent", "idle parent", "worker needs approval", "blocked parent", "newer work", "older work", "newer done", "older done"})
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
// into shelves at the bottom. Expanding the working shelf takes its room
// from the active list above, so its header moves up while the done header
// stays on the bottom edge.
func TestAgentStatusShelvesStayAtBottomAndExpandUpward(t *testing.T) {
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
	if tt.HasText("work one") || tt.HasText("done one") {
		t.Fatalf("folded shelf rows are showing: %q", tt.Texts())
	}
	working, ok := tt.Find("Working")
	if !ok {
		t.Fatal("working shelf header is not drawn")
	}
	done, ok := tt.Find("Done")
	if !ok {
		t.Fatal("done shelf header is not drawn")
	}
	if done.Y <= working.Y {
		t.Fatalf("done shelf at %v is not below working at %v", done.Y, working.Y)
	}
	if done.Y+done.H < 480 {
		t.Fatalf("done shelf ends at %v, not against the bottom of the 500 px list", done.Y+done.H)
	}

	if err := tt.Click("Working"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !app.agentsWorkingExpanded {
		t.Fatal("clicking the working shelf did not unfold it")
	}
	expanded, ok := tt.Find("Working")
	if !ok || !tt.HasText("work one") || !tt.HasText("work two") {
		t.Fatalf("expanded working shelf lost its rows: %q", tt.Texts())
	}
	if expanded.Y >= working.Y {
		t.Fatalf("working shelf did not expand upward: %v, was %v", expanded.Y, working.Y)
	}
	after, ok := tt.Find("Done")
	if !ok || after.Y != done.Y {
		t.Fatalf("done shelf moved from %v to %v while working expanded", done.Y, after.Y)
	}
	if tt.HasText("done one") {
		t.Fatal("expanding working also unfolded done")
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

// TestAgentRowOffersItsDoneButtonOnHover draws the person's done button only
// on the row under the pointer, and offers to take a mark back while it
// stands. A completion the program reported is already done: it has no mark
// to make.
func TestAgentRowOffersItsDoneButtonOnHover(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.setLanguage("en")
	ag := &herdr.Agent{Address: "a", Title: "an agent", Status: "working"}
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
	// The row now belongs to the done shelf, so that shelf unfolds to show
	// it and the check that takes the mark back. That is this window's
	// layout, not a preference kept for the next launch.
	if !app.agentsDoneExpanded || app.settings.AgentsDoneExpanded {
		t.Fatalf("marking left the done shelf folded: %v, saved %v", app.agentsDoneExpanded, app.settings.AgentsDoneExpanded)
	}
	// A mark a person made stands in place of the status, and can be taken
	// back without the pointer over it.
	ag.Marked = true
	tt.Move(1, 250)
	tt.Frame()
	if !tt.HasText("Mark as not done") || tt.HasText("Mark as done") {
		t.Fatalf("marked row does not show its mark to take back: %q", tt.Texts())
	}
	// A finished agent has nothing to mark.
	ag.Marked, ag.Status = false, "done"
	tt.Move(40, 20)
	tt.Frame()
	if tt.HasText("Mark as done") {
		t.Fatalf("a done agent still offers its done button: %q", tt.Texts())
	}
}
