package ui

import (
	"testing"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

type pickerBackend struct {
	Backend
	spaces        []*herdr.Space
	agents        []*herdr.Agent
	selectedSpace string
	selectedTab   string
	focusedPane   string
}

func (b *pickerBackend) Places() []*herdr.Space { return b.spaces }
func (b *pickerBackend) Agents() []*herdr.Agent { return b.agents }
func (b *pickerBackend) SpaceName(sp *herdr.Space) string {
	if sp == nil {
		return ""
	}
	return sp.Name
}
func (b *pickerBackend) SelectSpace(index int, id string) { b.selectedSpace = id }
func (b *pickerBackend) SelectTab(id string)              { b.selectedTab = id }
func (b *pickerBackend) FocusPane(pane string)            { b.focusedPane = pane }

func newPickerTestApp(t *testing.T) (*App, *pickerBackend) {
	t.Helper()
	RegisterFonts()
	backend := &pickerBackend{
		spaces: []*herdr.Space{
			{ID: "s1", Name: "Alpha", Tabs: []*herdr.Tab{
				{ID: "t1", Name: "build", Index: 1},
				{ID: "t2", Name: "logs", Index: 2},
			}},
			{ID: "s2", Name: "Beta", Tabs: []*herdr.Tab{{ID: "t3", Name: "notes", Index: 1}}},
		},
		agents: []*herdr.Agent{{
			Address: "a1", Pane: "p1", Space: "s1", SpaceName: "Alpha", Tab: "t1", TabName: "build",
			Title: "worker", Status: "working",
			Program: herdr.ProgramInfo{Key: "shell", Name: "shell", Icon: "shell"},
		}},
	}
	app := NewApp(nil, ThemeByName("graphite"))
	app.S = backend
	app.setLanguage("en")
	return app, backend
}

func pickerLabels(entries []pickerEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.kind + ":" + e.label
	}
	return out
}

func TestPickerEntriesFilterSpacesTabsAndAgents(t *testing.T) {
	app, _ := newPickerTestApp(t)
	got := pickerLabels(app.pickerEntries())
	want := []string{"space:Alpha", "tab:build", "tab:logs", "space:Beta", "tab:notes", "agent:worker"}
	if len(got) != len(want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entries = %v, want %v", got, want)
		}
	}
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"logs", []string{"tab:logs"}},
		{"notes", []string{"tab:notes"}},
		{"alpha", []string{"space:Alpha", "tab:build", "tab:logs", "agent:worker"}},
		{"worker", []string{"agent:worker"}},
		{"zzz", nil},
	} {
		app.picker.Query = tc.query
		got := pickerLabels(app.pickerEntries())
		if len(got) != len(tc.want) {
			t.Errorf("query %q = %v, want %v", tc.query, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("query %q = %v, want %v", tc.query, got, tc.want)
				break
			}
		}
	}
}

func TestPickerKeyboardSelectsAndNavigates(t *testing.T) {
	for _, tc := range []struct {
		name             string
		query            string
		downs            int
		space, tab, pane string
	}{
		{"tab by query", "logs", 0, "", "t2", ""},
		{"agent by query", "worker", 0, "s1", "t1", "p1"},
		{"space at top", "", 0, "s1", "", ""},
		{"second row with arrow", "", 1, "", "t1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, backend := newPickerTestApp(t)
			app.OpenOverlay("picker")
			tt := myui.NewTester(func(c *myui.Context) {
				app.W, app.H = c.Size()
				app.drawDialogs(c)
			}, 900, 640)
			tt.SetFocused(true)
			tt.Frame()
			if tc.query != "" {
				tt.Type(tc.query)
				tt.Frame()
				tt.Frame()
			}
			for i := 0; i < tc.downs; i++ {
				tt.Key(0, myui.KeyDown)
				tt.Frame()
			}
			tt.Key(0, myui.KeyEnter)
			tt.Frame()
			if app.overlay != "" {
				t.Fatalf("Enter did not close the picker; overlay=%q", app.overlay)
			}
			if backend.selectedSpace != tc.space || backend.selectedTab != tc.tab || backend.focusedPane != tc.pane {
				t.Fatalf("chose space=%q tab=%q pane=%q, want %q/%q/%q",
					backend.selectedSpace, backend.selectedTab, backend.focusedPane, tc.space, tc.tab, tc.pane)
			}
		})
	}
}

func TestPickerResetsWhenOpened(t *testing.T) {
	app, _ := newPickerTestApp(t)
	app.picker.Query = "zzz"
	app.picker.At = 4
	app.OpenOverlay("picker")
	if app.picker.Query != "" || app.picker.At != 0 {
		t.Fatalf("picker kept its old state: %+v", app.picker)
	}
}
