package herdr

import (
	"io/fs"
	"testing"

	"rove/internal/assets"
)

// Every row of the program table needs its icon: a missing file draws a plain
// terminal glyph instead of the agent's logo.
func TestProgramIconsExist(t *testing.T) {
	for key, e := range programTable {
		if _, err := fs.Stat(assets.Files, "programicons/"+e.Icon+".svg"); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
}

// DeepSeek's CLI runs as dsh-tui, and shows its own logo, in its own colors.
func TestProgramFindsDeepSeek(t *testing.T) {
	cases := []*Terminal{
		{Status: &Status{State: "working", App: "dsh-tui"}},
		{Argv: []string{"/opt/homebrew/bin/dsh-tui"}},
		{Argv: []string{"node", "/opt/homebrew/lib/node_modules/@deepseek-harness-tui/dsh-tui/bin/dsh-tui.js"}},
	}
	for _, term := range cases {
		p := Program(term)
		if p.Key != "deepseek" || p.Name != "DeepSeek" || p.Icon != "deepseek" || p.Tint {
			t.Fatalf("%v: %+v", term.Argv, p)
		}
	}
}

// A space shows what its terminal runs, even when that program is not an
// agent: a shell is the terminal glyph and node is the Node logo.
func TestSpaceProgramsFollowTheTerminal(t *testing.T) {
	cases := []struct {
		name, record, key, icon string
	}{
		{"bash", `{"address":"t1","state":"live","argv":["/bin/bash","-l"],"foreground":{"name":"bash","argv":["bash","-l"]}}`, "shell", "shell"},
		{"node", `{"address":"t1","state":"live","argv":["/bin/bash","-l"],"foreground":{"name":"node","argv":["node","server.js"]}}`, "node", "node"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := sessionWithOnePane(tc.record)
			got, ok := s.SpacePrograms()["sp1"]
			if !ok || got.Key != tc.key || got.Icon != tc.icon {
				t.Fatalf("space program = %+v, want %s/%s", got, tc.key, tc.icon)
			}
		})
	}
}

func TestSpaceProgramsPreferTheShownTab(t *testing.T) {
	pane := func(id, term string) *Node {
		return &Node{ID: id, Type: "block", Content: &NodeContent{Terminal: term}}
	}
	s := &Session{
		spaces: []*Space{{ID: "sp1", Tabs: []*Tab{
			{ID: "tb1", Root: &Node{ID: "tb1", Type: "row", Children: []*Node{pane("p1", "t1")}}},
			{ID: "tb2", Root: &Node{ID: "tb2", Type: "row", Children: []*Node{pane("p2", "t2")}}},
		}}},
		terminals: map[string]*Terminal{
			"t1": {Address: "t1", State: "live", Foreground: &Foreground{Name: "bash", Argv: []string{"bash", "-l"}}},
			"t2": {Address: "t2", State: "live", Foreground: &Foreground{Name: "node", Argv: []string{"node", "server.js"}}},
		},
		tabs:      map[string]*tabView{"tb1": {focused: "p1"}, "tb2": {focused: "p2"}},
		activeTab: map[string]string{"sp1": "tb2"},
		query:     map[string]string{},
	}
	if got := s.SpacePrograms()["sp1"]; got.Key != "node" {
		t.Fatalf("space program = %+v, want the shown tab's node", got)
	}
}

// The agents people run resolve to their own logos and colors, from what they
// report about themselves (terminal.get's status.app) as well as from argv.
func TestProgramAgentLogos(t *testing.T) {
	cases := map[string]string{
		"claude-code": "claude", "codex": "codex", "pi": "pi", "opencode": "opencode",
		"grok": "grok", "hermes": "hermes", "gemini": "gemini", "kimi": "kimi",
		"omp": "omp", "oh-my-pi": "omp",
	}
	for name, icon := range cases {
		p := Program(&Terminal{Status: &Status{State: "idle", App: name}})
		if p.Icon != icon || !p.Agent {
			t.Fatalf("%s: %+v", name, p)
		}
	}
}

// A terminal that runs an agent in the person's shell reads as the agent: its
// status report, its title, or the binary in front of the shell.
func TestProgramAgentInAShell(t *testing.T) {
	// As the live core sends Claude Code: the shell's argv, and the agent's own
	// report in the status; its binary is named after its version.
	claude := &Terminal{
		Argv:       []string{"/bin/zsh", "-l"},
		Title:      "Claude Code",
		Status:     &Status{State: "idle", App: "claude-code"},
		Foreground: &Foreground{Name: "2.1.314", Argv: []string{"claude", "--dangerously-skip-permissions"}},
	}
	if p := Program(claude); p.Key != "claude" || p.Icon != "claude" || p.Tint || !p.Agent {
		t.Fatalf("claude: %+v", p)
	}
	// Without a report, the process in front of the shell still says which.
	quiet := &Terminal{
		Argv:       []string{"/bin/zsh", "-l"},
		Foreground: &Foreground{Name: "2.1.314", Argv: []string{"claude"}},
	}
	if p := Program(quiet); p.Key != "claude" {
		t.Fatalf("quiet claude: %+v", p)
	}
	// A shell alone stays a shell.
	shell := &Terminal{Argv: []string{"/bin/zsh", "-l"}, Foreground: &Foreground{Name: "zsh", Argv: []string{"/bin/zsh", "-l"}}}
	if p := Program(shell); !p.Shell || p.Key != "shell" {
		t.Fatalf("shell: %+v", p)
	}
	// btop in front of a shell is the activity program, as the table says.
	activity := &Terminal{Argv: []string{"/bin/zsh", "-l"}, Foreground: &Foreground{Name: "btop"}}
	if p := Program(activity); p.Key != "htop" {
		t.Fatalf("btop: %+v", p)
	}
}
