package herdr

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// A terminal record as the core sends it: `status` is an object, not a word.
const reportedRecord = `{
	"address": "t10", "argv": ["sh"], "cols": 200, "rows": 120, "cwd": "/tmp",
	"state": "live", "status": {"state": "working"},
	"status_ms": 1793625900556, "reported": true, "turn": 0,
	"labels": {"herdr.space": "sp1", "herdr.tab": "tb1"}
}`

func TestTerminalReadsTheStatusObject(t *testing.T) {
	var term Terminal
	if err := json.Unmarshal([]byte(reportedRecord), &term); err != nil {
		t.Fatalf("a reported terminal must load: %v", err)
	}
	if got := term.Word(); got != "working" {
		t.Fatalf("word: %q", got)
	}
	if term.Status.State != "working" {
		t.Fatalf("state: %q", term.Status.State)
	}
}

// The record a live Claude Code terminal sends (terminal.get): the shell's
// argv, the agent's own app in the status, its binary named after its version.
const claudeRecord = `{
	"address": "t6", "argv": ["/bin/zsh", "-l"], "cols": 163, "rows": 43,
	"cwd": "/Users/me/project", "state": "live", "title": "Claude Code",
	"foreground": {"argv": ["claude", "--dangerously-skip-permissions"],
		"cwd": "/Users/me/project", "name": "2.1.314", "pid": 52468},
	"reported": true, "status": {"app": "claude-code", "state": "idle"},
	"status_ms": 1793627903404, "turn": 0,
	"labels": {"herdr.space": "sp1", "herdr.tab": "tb1"}
}`

func TestAgentInAShellReadsItsOwnReport(t *testing.T) {
	var term Terminal
	if err := json.Unmarshal([]byte(claudeRecord), &term); err != nil {
		t.Fatal(err)
	}
	if got := term.Status.app(); got != "claude-code" {
		t.Fatalf("app: %q", got)
	}
	p := Program(&term)
	if p.Key != "claude" || p.Icon != "claude" || !p.Agent {
		t.Fatalf("program: %+v", p)
	}
}

// sessionWithOnePane is a session holding one tab, one pane and one terminal.
func sessionWithOnePane(record string) *Session {
	var term Terminal
	if err := json.Unmarshal([]byte(record), &term); err != nil {
		panic(err)
	}
	pane := &Node{ID: "p1", Type: "block", Content: &NodeContent{Terminal: term.Address}}
	tab := &Tab{ID: "tb1", Root: &Node{ID: "tb1", Type: "row", Children: []*Node{pane}}}
	sp := &Space{ID: "sp1", Tabs: []*Tab{tab}}
	return &Session{
		spaces:    []*Space{sp},
		terminals: map[string]*Terminal{term.Address: &term},
		order:     []string{term.Address},
		homes:     map[string]string{},
		tabs:      map[string]*tabView{"tb1": {focused: "p1"}},
		activeTab: map[string]string{},
		query:     map[string]string{},
		seen:      map[string]int{},
	}
}

func TestAgentsListRestoresSeenDoneFromTerminalLabel(t *testing.T) {
	s := sessionWithOnePane(`{"address":"t10","state":"live","labels":{"herdr.seen":"3"},"status":{"state":"done"},"turn":3}`)
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 1 || list[0].Status != "idle" {
		t.Fatalf("restored seen agent: %+v, want one idle agent", list)
	}
}

func TestAgentsListDoesNotRestoreSeenFromEarlierTurn(t *testing.T) {
	s := sessionWithOnePane(`{"address":"t10","state":"live","labels":{"herdr.seen":"2"},"status":{"state":"done"},"turn":3}`)
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 1 || list[0].Status != "done" {
		t.Fatalf("new turn status: %+v, want one done agent", list)
	}
}

// Looking at one completion must not hide the next one: the local mark
// belongs to the turn that was read, like the terminal label.
func TestAgentsListShowsTheNextCompletionAfterAnEarlierOneWasSeen(t *testing.T) {
	s := sessionWithOnePane(`{"address":"t10","state":"live","labels":{},"status":{"state":"done"},"turn":1}`)
	s.seen = map[string]int{"t10": 1}
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 1 || list[0].Status != "idle" {
		t.Fatalf("the read completion: %+v, want one idle agent", list)
	}
	// The agent runs another turn. The core reports the finished status first
	// and bumps the turn right after, as its event stream does.
	s.applyEvent("status", "t10", json.RawMessage(`{"status":{"state":"working"}}`))
	s.applyEvent("status", "t10", json.RawMessage(`{"status":{"state":"done"}}`))
	s.applyEvent("turn", "t10", json.RawMessage(`{"state":"done","turn":2}`))
	s.mu.Lock()
	list = s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 1 || list[0].Status != "done" {
		t.Fatalf("next completion: %+v, want one done agent", list)
	}
}

// Completions lead by when they finished, not by how many turns they ran.
func TestAgentsOrderCompletionsByStatusTime(t *testing.T) {
	s := sessionWithOnePane(`{"address":"t10","state":"live","labels":{},"status":{"state":"done"},"status_ms":100,"turn":12}`)
	var recent Terminal
	if err := json.Unmarshal([]byte(`{"address":"t11","state":"live","labels":{},"status":{"state":"done"},"status_ms":200,"turn":1}`), &recent); err != nil {
		t.Fatal(err)
	}
	pane := &Node{ID: "p2", Type: "block", Content: &NodeContent{Terminal: "t11"}}
	s.spaces[0].Tabs[0].Root.Children = append(s.spaces[0].Tabs[0].Root.Children, pane)
	s.terminals["t11"] = &recent
	s.order = append(s.order, "t11")
	s.mu.Lock()
	s.agents = s.agentsLocked()
	s.mu.Unlock()
	list := s.Agents()
	if len(list) != 2 || list[0].Address != "t11" || list[1].Address != "t10" {
		t.Fatalf("completion order: %+v, want t11 then t10", list)
	}
}

// The status event has no timestamp, so the app stamps the word change itself;
// a repeated report of the same word must not reorder the list.
func TestStatusEventStampsWhenTheWordChanged(t *testing.T) {
	s := sessionWithOnePane(reportedRecord)
	before := time.Now().UnixMilli()
	s.applyEvent("status", "t10", json.RawMessage(`{"status":{"state":"done"}}`))
	at := s.terminals["t10"].StatusAt()
	if at < before {
		t.Fatalf("change time = %d, want at least %d", at, before)
	}
	s.applyEvent("status", "t10", json.RawMessage(`{"status":{"state":"done"}}`))
	if got := s.terminals["t10"].StatusAt(); got != at {
		t.Fatalf("repeat moved the change time: %d -> %d", at, got)
	}
}

// A terminal.list reply begun before a report carries the word from before it.
// Applying that reply would take a completion back to working until the next
// poll, so a reply overtaken by an event is dropped instead.
func TestPollSnapshotDropsWhenAnEventOvertookIt(t *testing.T) {
	s := sessionWithOnePane(reportedRecord)
	s.mu.Lock()
	gen := s.eventGen
	s.mu.Unlock()
	s.applyEvent("status", "t10", json.RawMessage(`{"status":{"state":"done"}}`))
	stale := json.RawMessage(`{"terminals":[` + reportedRecord + `]}`)
	if s.applyPollSnapshot(stale, gen) {
		t.Fatal("the overtaken reply was applied")
	}
	if got := s.Terminal("t10").Word(); got != "done" {
		t.Fatalf("status after the overtaken reply: %q, want done", got)
	}
	s.mu.Lock()
	gen = s.eventGen
	s.mu.Unlock()
	if !s.applyPollSnapshot(stale, gen) {
		t.Fatal("a reply begun after the event was dropped")
	}
	if got := s.Terminal("t10").Word(); got != "working" {
		t.Fatalf("status after the next poll: %q, want the reply's working", got)
	}
}

func TestAgentsListShowsAReportedPane(t *testing.T) {
	s := sessionWithOnePane(reportedRecord)
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 1 {
		t.Fatalf("agents: got %d, want 1", len(list))
	}
	ag := list[0]
	if ag.Status != "working" || ag.Pane != "p1" || ag.Address != "t10" || !ag.Focused {
		t.Fatalf("agent row: %+v", ag)
	}
}

// Two agents in one space, each in its own tab: only the shown tab's pane is
// the focused agent, and focusing the other one shows its tab.
func TestAgentsListFocusesOneTabOfASpace(t *testing.T) {
	var one, two Terminal
	for _, rec := range []string{
		`{"address":"t10","state":"live","labels":{},"status":{"state":"working"},"turn":0}`,
		`{"address":"t11","state":"live","labels":{},"status":{"state":"working"},"turn":0}`,
	} {
		var term Terminal
		if err := json.Unmarshal([]byte(rec), &term); err != nil {
			t.Fatal(err)
		}
		if term.Address == "t10" {
			one = term
		} else {
			two = term
		}
	}
	p1 := &Node{ID: "p1", Type: "block", Content: &NodeContent{Terminal: one.Address}}
	p2 := &Node{ID: "p2", Type: "block", Content: &NodeContent{Terminal: two.Address}}
	tb1 := &Tab{ID: "tb1", Root: &Node{ID: "tb1", Type: "row", Children: []*Node{p1}}}
	tb2 := &Tab{ID: "tb2", Root: &Node{ID: "tb2", Type: "row", Children: []*Node{p2}}}
	s := &Session{
		spaces:    []*Space{{ID: "sp1", Tabs: []*Tab{tb1, tb2}}},
		terminals: map[string]*Terminal{"t10": &one, "t11": &two},
		order:     []string{"t10", "t11"},
		homes:     map[string]string{},
		tabs:      map[string]*tabView{"tb1": {focused: "p1"}, "tb2": {focused: "p2"}},
		activeTab: map[string]string{"sp1": "tb1"},
		query:     map[string]string{},
		seen:      map[string]int{},
	}
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 2 {
		t.Fatalf("agents: got %d, want 2", len(list))
	}
	for _, ag := range list {
		if want := ag.Pane == "p1"; ag.Focused != want {
			t.Fatalf("agent %s focus: got %v, want %v", ag.Pane, ag.Focused, want)
		}
	}
	if !s.FocusTerminal("t11") {
		t.Fatal("t11 must focus")
	}
	s.mu.Lock()
	list = s.agentsLocked()
	s.mu.Unlock()
	for _, ag := range list {
		if want := ag.Pane == "p2"; ag.Focused != want {
			t.Fatalf("after focusing t11, agent %s focus: got %v, want %v", ag.Pane, ag.Focused, want)
		}
	}
}

// The status event carries the object under "status" and `null` clears it.
func TestStatusEventTakesTheObject(t *testing.T) {
	s := sessionWithOnePane(reportedRecord)
	s.applyEvent("status", "t10", json.RawMessage(`{"records":{},"reported":true,"status":{"state":"blocked"}}`))
	if got := s.terminals["t10"].Word(); got != "blocked" {
		t.Fatalf("after the event: %q", got)
	}
	if got := s.terminals["t10"].Status; got == nil || got.State != "blocked" {
		t.Fatalf("status: %+v", got)
	}
	s.applyEvent("status", "t10", json.RawMessage(`{"reported":true,"status":null}`))
	if got := s.terminals["t10"].Word(); got != "" {
		t.Fatalf("after the clear: %q", got)
	}
}

// A terminal that reports a word the app does not know still shows, as the
// program's own word.
func TestFinishedTerminalIsRemovedFromAgentsAfterSnapshot(t *testing.T) {
	s := sessionWithOnePane(reportedRecord)
	s.activeTab = map[string]string{"sp1": "tb1"}
	s.applySnapshot(json.RawMessage(`{"terminals":[{"address":"t10","state":"finished","status":{"state":"working"}}]}`))
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 0 {
		t.Fatalf("finished terminal still listed as agent: %+v", list)
	}
}

// A shell stays live after its agent exits, and the core keeps the last OSC
// report. The foreground event and a fresh snapshot must both hide that row.
func TestExitedDeepSeekIsRemovedFromAgents(t *testing.T) {
	const running = `{"address":"t10","state":"live","argv":["/bin/zsh","-l"],"pid":100,"foreground":{"pid":101,"name":"node","argv":["node","/opt/homebrew/bin/dsh-tui"]},"status":{"app":"dsh-tui","state":"idle","title":"Agent session"}}`
	const shell = `{"pid":100,"name":"zsh","argv":["/bin/zsh","-l"]}`
	for _, snapshot := range []bool{false, true} {
		t.Run(fmt.Sprintf("snapshot=%v", snapshot), func(t *testing.T) {
			s := sessionWithOnePane(running)
			s.activeTab = map[string]string{"sp1": "tb1"}
			s.reindex()
			if agents := s.Agents(); len(agents) != 1 || agents[0].Program.Key != "deepseek" {
				t.Fatalf("running DeepSeek: %+v", agents)
			}
			if snapshot {
				var term map[string]json.RawMessage
				_ = json.Unmarshal([]byte(running), &term)
				term["foreground"] = json.RawMessage(shell)
				raw, _ := json.Marshal(map[string]any{"terminals": []any{term}})
				s.applySnapshot(raw)
			} else {
				if !s.applyEvent("foreground", "t10", json.RawMessage(shell)) {
					t.Fatal("foreground event was ignored")
				}
			}
			s.reindex()
			if agents := s.Agents(); len(agents) != 0 {
				t.Fatalf("exited DeepSeek still listed: %+v", agents)
			}
			term := s.terminals["t10"]
			if !term.Live() || term.Status == nil {
				t.Fatal("must retain the live shell and the core's raw report")
			}
			if p := Program(term); !p.Shell {
				t.Fatalf("returned shell still uses the agent's program: %+v", p)
			}
			if apps := runningApps(term); len(apps) != 0 {
				t.Fatalf("returned shell still names an agent: %v", apps)
			}
			// Starting another agent must make reports visible again.
			s.applyEvent("foreground", "t10", json.RawMessage(`{"pid":102,"name":"node","argv":["node","/opt/homebrew/bin/dsh-tui"]}`))
			s.applyEvent("status", "t10", json.RawMessage(`{"status":{"app":"dsh-tui","state":"working"}}`))
			s.reindex()
			if agents := s.Agents(); len(agents) != 1 || agents[0].Status != "working" {
				t.Fatalf("restarted DeepSeek: %+v", agents)
			}
		})
	}
}

// Do not infer an exit from missing process details, or a different shell
// process that may be running a script on the agent's behalf.
func TestStatusStaysVisibleWithoutAnIdleRootShell(t *testing.T) {
	pid := 100
	for _, tc := range []struct {
		name string
		pid  *int
		fg   *Foreground
	}{
		{"no foreground yet", &pid, nil},
		{"unknown root", nil, &Foreground{Pid: 100, Name: "zsh", Argv: []string{"zsh"}}},
		{"unknown foreground", &pid, &Foreground{Pid: 100}},
		{"direct agent", &pid, &Foreground{Pid: 100, Name: "node", Argv: []string{"node", "dsh-tui"}}},
		{"child shell", &pid, &Foreground{Pid: 101, Name: "bash", Argv: []string{"bash"}}},
		{"shell command", &pid, &Foreground{Pid: 100, Name: "bash", Argv: []string{"bash", "-c", "dsh-tui"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term := &Terminal{State: "live", Pid: tc.pid, Foreground: tc.fg, Status: &Status{App: "dsh-tui", State: "done"}}
			if term.Word() != "done" || Program(term).Key != "deepseek" {
				t.Fatalf("live report hidden: %+v", term)
			}
		})
	}
}

func TestHandleLineAppliesStatusEvent(t *testing.T) {
	s := sessionWithOnePane(reportedRecord)
	s.activeTab = map[string]string{"sp1": "tb1"}
	s.git = map[string]gitInfo{}
	s.gitBusy = map[string]bool{}
	s.handleLine([]byte(`{"method":"event","params":{"type":"status","terminal":"t10","data":{"status":{"state":"done"}}}}`))
	if got := s.terminals["t10"].Word(); got != "done" {
		t.Fatalf("status after final event: %q", got)
	}
}

func TestAgentsListKeepsProgramWords(t *testing.T) {
	s := sessionWithOnePane(`{"address":"t10","state":"live","labels":{},"status":{"state":"thinking"},"turn":1}`)
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 1 || list[0].Status != "thinking" {
		t.Fatalf("agents: %+v", list)
	}
}

// An agent on a remote machine's space carries that machine's name; an agent
// on this computer carries none.
func TestAgentsListCarriesTheMachineOfARemoteSpace(t *testing.T) {
	remote := "gpu"
	s := sessionWithOnePane(reportedRecord)
	var term Terminal
	if err := json.Unmarshal([]byte(`{"address":"t11","state":"live","labels":{},"status":{"state":"idle"},"turn":0}`), &term); err != nil {
		t.Fatal(err)
	}
	p2 := &Node{ID: "p2", Type: "block", Content: &NodeContent{Terminal: "t11"}}
	tb2 := &Tab{ID: "gpu/tb2", Root: &Node{ID: "gpu/tb2", Type: "row", Children: []*Node{p2}}}
	s.spaces = append(s.spaces, &Space{ID: "gpu/sp2", Machine: &remote, Tabs: []*Tab{tb2}})
	s.terminals["t11"] = &term
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 2 {
		t.Fatalf("agents: got %d, want 2", len(list))
	}
	for _, ag := range list {
		want := ""
		if ag.Space == "gpu/sp2" {
			want = "gpu"
		}
		if ag.Machine != want {
			t.Fatalf("agent %s of %q: machine %q, want %q", ag.Pane, ag.Space, ag.Machine, want)
		}
	}
}

// Marking a row done is the person's own call: it reads as done before the
// program says so, survives a look and a restart, and rings no completion
// alert. The agent's next turn is its program's to report again.
func TestMarkDoneIsThePersonsCall(t *testing.T) {
	s := sessionWithOnePane(`{"address":"t10","state":"live","labels":{},"status":{"state":"working"},"turn":4}`)
	s.mu.Lock()
	s.indexAgentAlertsLocked(s.agentsLocked()) // the working baseline
	s.mu.Unlock()
	s.MarkDone("t10", true)
	if got := s.terminals["t10"].Word(); got != "done" {
		t.Fatalf("marked word: %q, want done", got)
	}
	if alerts := s.TakeAgentAlerts(); len(alerts) != 0 {
		t.Fatalf("marking done alerted: %+v", alerts)
	}
	// The program's own finish on that turn announces nothing the person
	// did not already call.
	s.applyEvent("status", "t10", json.RawMessage(`{"status":{"state":"done"}}`))
	s.mu.Lock()
	s.indexAgentAlertsLocked(s.agentsLocked())
	s.mu.Unlock()
	if alerts := s.TakeAgentAlerts(); len(alerts) != 0 {
		t.Fatalf("a finish after the mark alerted: %+v", alerts)
	}
	row := func() []*Agent {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.agentsLocked()
	}
	if list := row(); len(list) != 1 || list[0].Status != "done" || !list[0].Marked {
		t.Fatalf("marked agent: %+v, want one done agent the person marked", list)
	}
	// Looking at a mark does not read it away, unlike a reported completion.
	s.terminals["t10"].Labels["herdr.seen"] = "4"
	if list := row(); len(list) != 1 || list[0].Status != "done" {
		t.Fatalf("a looked-at mark: %+v, want it still done", list)
	}
	// The next turn belongs to the program again.
	s.applyEvent("turn", "t10", json.RawMessage(`{"turn":5}`))
	if s.terminals["t10"].MarkedDone() {
		t.Fatal("the mark outlived its turn")
	}
	s.applyEvent("status", "t10", json.RawMessage(`{"status":{"state":"working"}}`))
	if got := s.terminals["t10"].Word(); got != "working" {
		t.Fatalf("word after a new turn: %q, want working", got)
	}
	// Taking the mark back returns the row to the program's word.
	s.MarkDone("t10", true)
	s.MarkDone("t10", false)
	if got := s.terminals["t10"].Word(); got != "working" {
		t.Fatalf("word after taking the mark back: %q, want working", got)
	}
}

// A mark is a terminal label, as a read completion is, so a launch shows the
// agent as the person left it.
func TestAgentsListRestoresMarkedDoneFromTerminalLabel(t *testing.T) {
	s := sessionWithOnePane(`{"address":"t10","state":"live","labels":{"herdr.done":"3"},"status":{"state":"idle"},"turn":3}`)
	s.mu.Lock()
	list := s.agentsLocked()
	s.mu.Unlock()
	if len(list) != 1 || list[0].Status != "done" || !list[0].Marked {
		t.Fatalf("restored marked agent: %+v, want one done agent the person marked", list)
	}
}
