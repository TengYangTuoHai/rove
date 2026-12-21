package rex

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"rove/internal/herdr"
)

func ids[T any](items []T, id func(T) string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = id(item)
	}
	return out
}

func TestReorderSessionsUsesOneBasedIndex(t *testing.T) {
	sessions := []Session{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	sessionID := func(s Session) string { return s.ID }
	for _, tc := range []struct {
		name, id string
		index    int
		order    []string
		before   string
	}{
		{"last to first", "c", 1, []string{"c", "a", "b"}, "a"},
		{"first to last", "a", 3, []string{"b", "c", "a"}, ""},
		{"middle to middle", "b", 2, []string{"a", "b", "c"}, "c"},
		{"past the end clamps to last", "a", 99, []string{"b", "c", "a"}, ""},
		{"zero clamps to first", "c", 0, []string{"c", "a", "b"}, "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			order, before, ok := reorderSessions(sessions, tc.id, tc.index)
			if !ok {
				t.Fatal("existing session was not found")
			}
			if got := ids(order, sessionID); strings.Join(got, ",") != strings.Join(tc.order, ",") {
				t.Errorf("order = %v, want %v", got, tc.order)
			}
			if before != tc.before {
				t.Errorf("before = %q, want %q", before, tc.before)
			}
		})
	}
	if _, _, ok := reorderSessions(sessions, "missing", 1); ok {
		t.Error("a missing session reordered")
	}
}

func TestReorderWindowsUsesOneBasedIndex(t *testing.T) {
	windows := []Window{{ID: "w1"}, {ID: "w2"}, {ID: "w3"}}
	windowID := func(w Window) string { return w.ID }
	for _, tc := range []struct {
		name, id string
		index    int
		order    []string
		before   string
	}{
		{"last to first", "w3", 1, []string{"w3", "w1", "w2"}, "w1"},
		{"first to middle", "w1", 2, []string{"w2", "w1", "w3"}, "w3"},
		{"middle to last", "w2", 3, []string{"w1", "w3", "w2"}, ""},
		{"past the end clamps to last", "w1", 99, []string{"w2", "w3", "w1"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			order, before, ok := reorderWindows(windows, tc.id, tc.index)
			if !ok {
				t.Fatal("existing window was not found")
			}
			if got := ids(order, windowID); strings.Join(got, ",") != strings.Join(tc.order, ",") {
				t.Errorf("order = %v, want %v", got, tc.order)
			}
			if before != tc.before {
				t.Errorf("before = %q, want %q", before, tc.before)
			}
		})
	}
	if _, _, ok := reorderWindows(windows, "missing", 1); ok {
		t.Error("a missing window reordered")
	}
}

func navigationBackend(attached string) *Backend {
	joined := map[string]bool{}
	if attached != "" {
		joined[attached] = true
	}
	return &Backend{
		sessions: []Session{{ID: "s1", Label: "one"}, {ID: "s2", Label: "two"}, {ID: "s3", Label: "three"}},
		active:   "s1",
		attached: joined,
		views:    map[string]*View{},
		tabs:     map[string]string{},
		zoom:     map[string]string{},
		terminal: map[string]*herdr.Terminal{},
		paneOf:   map[string]string{},
		detail:   map[string]blockDetail{},
		seen:     map[string]bool{},
	}
}

func TestSelectSpaceUsesOneBasedIndex(t *testing.T) {
	for _, tc := range []struct {
		name     string
		attached string
		index    int
		id       string
		active   string
	}{
		{"first", "s1", 1, "", "s1"},
		{"second", "s2", 2, "", "s2"},
		{"last", "s3", 3, "", "s3"},
		{"by id", "s3", 0, "s3", "s3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := navigationBackend(tc.attached)
			b.SelectSpace(tc.index, tc.id)
			if b.ActiveSpaceID() != tc.active {
				t.Fatalf("active space = %q, want %q", b.ActiveSpaceID(), tc.active)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		index int
		id    string
	}{
		{"index zero", 0, ""},
		{"index past end", 4, ""},
		{"missing id", 0, "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := navigationBackend("")
			b.SelectSpace(tc.index, tc.id)
			if b.ActiveSpaceID() != "s1" {
				t.Fatalf("an invalid choice changed the active space to %q", b.ActiveSpaceID())
			}
		})
	}
}

func TestBackendAgentsAreOnlyReportedBlocks(t *testing.T) {
	view := &View{
		SessionID: "s1",
		Windows: []Window{{
			ID:      "w1",
			Label:   "work",
			Focused: "b1",
			Layers: []Layer{{
				ID:   "l1",
				Kind: "tiled",
				Blocks: []Block{
					{ID: "b1", Flavor: "com.superlogical.terminal.shell", Label: "claude"},
					{ID: "b2", Flavor: "com.superlogical.terminal.shell", Label: "shell"},
					{ID: "b3", Flavor: "com.superlogical.terminal.shell", Label: "odd"},
				},
			}},
		}},
	}
	b := &Backend{
		sessions: []Session{{ID: "s1", Label: "work"}},
		views:    map[string]*View{"s1": view},
		detail: map[string]blockDetail{
			"b1": {Title: "Claude session", Status: &StatusRecord{State: "working", EffectiveApp: "claude-code"}},
			"b2": {Title: "shell"},
			"b3": {Title: "odd", Status: &StatusRecord{State: "unknown"}},
		},
		seen: map[string]bool{},
	}
	b.mu.Lock()
	b.reindexLocked()
	b.mu.Unlock()
	agents := b.Agents()
	if len(agents) != 1 {
		t.Fatalf("agents = %d (%+v), want only the block reporting a status", len(agents), agents)
	}
	if agents[0].Address != "b1" || agents[0].Status != "working" {
		t.Fatalf("agent = %+v", agents[0])
	}
	if agents[0].Program.Key != "claude" {
		t.Errorf("program = %q, want the effective app claude-code resolved to claude", agents[0].Program.Key)
	}
	if len(b.Terminals()) != 3 {
		t.Errorf("terminals = %d, want every block kept as a terminal", len(b.Terminals()))
	}
}

func TestDetailEventNames(t *testing.T) {
	for _, name := range []string{"title_changed", "pwd_changed", "process_changed", "program_status_changed", "program_status_removed", "progress_report"} {
		if !detailEvent(name) {
			t.Errorf("%q does not refresh block detail", name)
		}
	}
	for _, name := range []string{"bell", "selection_copied", "url_clicked", "size_changed", ""} {
		if detailEvent(name) {
			t.Errorf("%q needlessly refreshes block detail", name)
		}
	}
}

// TestBackendMoveSpaceUsesServerOrder creates temporary sessions, moves one
// with the backend, and checks the order the server reports. It leaves the
// server's own sessions as it found them.
func TestBackendMoveSpaceUsesServerOrder(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	label := fmt.Sprintf("rove-move-%d", time.Now().UnixNano())
	var made []string
	for i := 0; i < 3; i++ {
		session, err := c.NewSession(ctx, fmt.Sprintf("%s-%d", label, i))
		if err != nil {
			t.Fatal(err)
		}
		made = append(made, session.ID)
		id := session.ID
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = c.Destroy(ctx, id)
		})
	}
	b := &Backend{
		client:   c,
		sessions: []Session{{ID: made[0], Label: label + "-0"}, {ID: made[1], Label: label + "-1"}, {ID: made[2], Label: label + "-2"}},
		views:    map[string]*View{},
		tabs:     map[string]string{},
		zoom:     map[string]string{},
		terminal: map[string]*herdr.Terminal{},
		paneOf:   map[string]string{},
		detail:   map[string]blockDetail{},
		seen:     map[string]bool{},
	}
	serverOrder := func() []string {
		t.Helper()
		sessions, err := c.SessionList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range sessions {
			for _, id := range made {
				if s.ID == id {
					out = append(out, id)
				}
			}
		}
		return out
	}
	localOrder := func() []string {
		var out []string
		for _, sp := range b.Places() {
			out = append(out, sp.ID)
		}
		return out
	}
	b.MoveSpace(made[0], 3)
	want := []string{made[1], made[2], made[0]}
	if got := localOrder(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("local order = %v, want %v", got, want)
	}
	if got := serverOrder(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("server order = %v, want %v", got, want)
	}
	b.MoveSpace(made[0], 1)
	want = []string{made[0], made[1], made[2]}
	if got := serverOrder(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("server order after moving first = %v, want %v", got, want)
	}
}

// TestAttachDrawsScreenWithoutFurtherResize checks that a terminal whose
// program is silent still shows its screen right after attach: the snapshot
// is replaced by the server's screen once the stream knows its grid.
func TestAttachDrawsScreenWithoutFurtherResize(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	if err := c.Type(ctx, session, block, "echo REXMARKER123; exec sleep 30\r"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		screen, err := c.Screen(ctx, session, block)
		if err == nil && strings.Contains(screen, "REXMARKER123") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	view, err := c.View(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	b := &Backend{
		client:   c,
		sessions: []Session{{ID: session, Label: "probe"}},
		views:    map[string]*View{session: view},
		tabs:     map[string]string{},
		zoom:     map[string]string{},
		terminal: map[string]*herdr.Terminal{},
		paneOf:   map[string]string{block: session},
		detail:   map[string]blockDetail{},
		seen:     map[string]bool{},
		closed:   make(chan struct{}),
	}
	b.reindexLocked()
	att, err := b.Attach(block, 80, 24, ui.Color{R: 220, G: 220, B: 220}, ui.Color{R: 20, G: 20, B: 20}, ui.Color{R: 255, G: 255, B: 255}, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	defer att.Close()
	type read struct {
		text string
		err  error
	}
	chunks := make(chan read, 8)
	go func() {
		buf := make([]byte, 8192)
		for {
			n, err := att.Read(buf)
			if n > 0 {
				chunks <- read{text: string(buf[:n])}
			}
			if err != nil {
				chunks <- read{err: err}
				return
			}
		}
	}()
	var got strings.Builder
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case r := <-chunks:
			if r.err != nil {
				t.Fatalf("attach stream ended: %v (got %q)", r.err, got.String())
			}
			got.WriteString(r.text)
			if strings.Contains(got.String(), "REXMARKER123") {
				return
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatalf("attached terminal never drew its screen; got %q", got.String())
}

func TestBackendIndicesAreOneBased(t *testing.T) {
	b := &Backend{
		sessions: []Session{{ID: "s1", Label: "one"}, {ID: "s2", Label: "two"}},
		views: map[string]*View{
			"s1": {Windows: []Window{
				{ID: "w1", Label: "first"},
				{ID: "w2", Label: "second"},
			}},
		},
		active:   "s1",
		tabs:     map[string]string{},
		zoom:     map[string]string{},
		terminal: map[string]*herdr.Terminal{},
		paneOf:   map[string]string{},
		detail:   map[string]blockDetail{},
		seen:     map[string]bool{},
	}
	places := b.Places()
	if places[0].Index != 1 || places[1].Index != 2 {
		t.Fatalf("space indices = %d, %d, want 1, 2", places[0].Index, places[1].Index)
	}
	if places[0].Tabs[0].Index != 1 || places[0].Tabs[1].Index != 2 {
		t.Fatalf("tab indices = %d, %d, want 1, 2", places[0].Tabs[0].Index, places[0].Tabs[1].Index)
	}
}

// TestBackendSyncsZoomAndRaisesBackgroundAlerts checks state derived from a
// view and a status change: a server-side zoom is reflected in Zoomed(), and a
// finished agent outside the shown space becomes an alert once.
func TestBackendSyncsZoomAndRaisesBackgroundAlerts(t *testing.T) {
	viewOne := &View{
		SessionID: "s1", Active: "w1",
		Windows: []Window{{
			ID: "w1", Focused: "b1", TiledZoomed: "b1",
			Layers: []Layer{{ID: "l1", Kind: "tiled", Blocks: []Block{{ID: "b1", Flavor: FlavorShell}}}},
		}},
	}
	viewTwo := &View{
		SessionID: "s2", Active: "w2",
		Windows: []Window{{
			ID: "w2", Focused: "b2",
			Layers: []Layer{{ID: "l2", Kind: "tiled", Blocks: []Block{{ID: "b2", Flavor: FlavorShell}}}},
		}},
	}
	b := &Backend{
		sessions: []Session{{ID: "s1", Label: "one"}, {ID: "s2", Label: "two"}},
		views:    map[string]*View{"s1": viewOne, "s2": viewTwo},
		detail: map[string]blockDetail{
			"b1": {Status: &StatusRecord{State: "working", EffectiveApp: "claude-code"}},
			"b2": {Status: &StatusRecord{State: "working", EffectiveApp: "codex"}},
		},
		active:   "s1",
		tabs:     map[string]string{},
		zoom:     map[string]string{},
		terminal: map[string]*herdr.Terminal{},
		paneOf:   map[string]string{},
		seen:     map[string]bool{},
	}
	b.mu.Lock()
	b.reindexLocked()
	b.mu.Unlock()
	if got := b.Zoomed(); got != "b1" {
		t.Fatalf("Zoomed() = %q, want the view's tiled zoom b1", got)
	}
	if got := b.TakeAgentAlerts(); len(got) != 0 {
		t.Fatalf("initial snapshot raised alerts: %+v", got)
	}

	// The first agent finishes while the second space is shown.
	b.mu.Lock()
	b.active = "s2"
	b.detail["b1"] = blockDetail{Status: &StatusRecord{State: "done", EffectiveApp: "claude-code"}}
	b.reindexLocked()
	b.mu.Unlock()
	alerts := b.TakeAgentAlerts()
	if len(alerts) != 1 {
		t.Fatalf("alerts = %+v, want one done alert", alerts)
	}
	if alerts[0].Address != "b1" || alerts[0].Status != "done" || alerts[0].Space != "s1" {
		t.Fatalf("alert = %+v", alerts[0])
	}
	if again := b.TakeAgentAlerts(); len(again) != 0 {
		t.Fatalf("drained alert repeated: %+v", again)
	}
	if got := b.Zoomed(); got != "" {
		t.Fatalf("Zoomed() for the shown space = %q, want none", got)
	}
}

// TestBackendReadsDetailsForEverySession is the live check for the original
// attachment bug: without session.attach_all only the last session's blocks
// had their title and folder read. Both sessions must get their details.
func TestBackendReadsDetailsForEverySession(t *testing.T) {
	c := live(t)
	b, err := Follow(context.Background(), Config{})
	if err != nil {
		t.Skip("no Rex server:", err)
	}
	t.Cleanup(b.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stamp := time.Now().UnixNano()
	type made struct {
		session, block, title string
	}
	var sessions []made
	for i := 0; i < 2; i++ {
		label := fmt.Sprintf("rove-detail-%d-%d", i, stamp)
		out, err := c.NewSession(ctx, label, ShellNode("/tmp"))
		if err != nil {
			t.Fatal(err)
		}
		blocks := out.AllBlocks()
		if len(blocks) == 0 {
			t.Fatalf("session %s has no blocks: %+v", label, out)
		}
		sid, bid, title := out.ID, blocks[0], fmt.Sprintf("rove-title-%d-%d", i, stamp)
		sessions = append(sessions, made{sid, bid, title})
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = c.Destroy(ctx, sid)
		})
		if _, err := c.Attach(ctx, sid); err != nil {
			t.Fatal(err)
		}
		cmd := fmt.Sprintf("printf '\\033]2;%s\\007'; printf '\\033]7;file://localhost/tmp\\007'\r", title)
		if err := c.Type(ctx, sid, bid, cmd); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		ready := true
		for _, s := range sessions {
			term := b.Terminal(s.block)
			if term == nil || term.Title != s.title || !strings.HasSuffix(term.Cwd, "/tmp") {
				ready = false
				break
			}
		}
		if ready {
			return
		}
		if time.Now().After(deadline) {
			for _, s := range sessions {
				t.Logf("terminal %s: %+v", s.block, b.Terminal(s.block))
			}
			t.Fatalf("details did not arrive for every session")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestBackendNewSpaceHonorsFolder starts a session in /tmp and asks the shell
// where it is, checking that the shell flavor's cwd option reaches the server.
func TestBackendNewSpaceHonorsFolder(t *testing.T) {
	b, err := Follow(context.Background(), Config{})
	if err != nil {
		t.Skip("no Rex server:", err)
	}
	t.Cleanup(b.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	name := fmt.Sprintf("rove-cwd-%d", time.Now().UnixNano())
	sp, tab, err := b.NewSpace(name, "/tmp", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = b.Client().Destroy(ctx, sp.ID)
	})
	panes := b.Panes(tab.ID)
	if len(panes) == 0 {
		t.Fatalf("new space %s has no panes", sp.ID)
	}
	block := panes[0].Terminal
	if err := b.Client().Type(ctx, sp.ID, block, "pwd; echo ROVECWDDONE\r"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		screen, err := b.Client().Screen(ctx, sp.ID, block)
		if err == nil && strings.Contains(screen, "ROVECWDDONE") && strings.Contains(screen, "tmp") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("shell did not start in /tmp; screen = %q", screen)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestBackendUndoCloseRestoresPane closes a pane undoably and brings it back.
func TestBackendUndoCloseRestoresPane(t *testing.T) {
	b, err := Follow(context.Background(), Config{})
	if err != nil {
		t.Skip("no Rex server:", err)
	}
	t.Cleanup(b.Close)
	sp, tab, err := b.NewSpace(fmt.Sprintf("rove-undo-%d", time.Now().UnixNano()), "/tmp", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = b.Client().Destroy(ctx, sp.ID)
	})
	panes := b.Panes(tab.ID)
	if len(panes) == 0 {
		t.Fatal("new space has no panes")
	}
	paneID := panes[0].Pane
	b.ClosePane(paneID)
	deadline := time.Now().Add(10 * time.Second)
	for len(b.Panes(tab.ID)) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("pane %s did not close", paneID)
		}
		time.Sleep(50 * time.Millisecond)
	}
	session, window, block, err := b.UndoClose()
	if err != nil {
		t.Fatalf("UndoClose: %v", err)
	}
	if session != sp.ID || window != tab.ID || block != paneID {
		t.Fatalf("undo returned %q/%q/%q, want %q/%q/%q", session, window, block, sp.ID, tab.ID, paneID)
	}
	deadline = time.Now().Add(10 * time.Second)
	for len(b.Panes(tab.ID)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("undone pane did not come back")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := b.Panes(tab.ID)[0].Pane; got != paneID {
		t.Fatalf("restored pane = %q, want %q", got, paneID)
	}
}

// TestBackendZoomRoundTrip checks that a zoom made through the backend is
// reflected from the server's view, and cleared again.
func TestBackendZoomRoundTrip(t *testing.T) {
	b, err := Follow(context.Background(), Config{})
	if err != nil {
		t.Skip("no Rex server:", err)
	}
	t.Cleanup(b.Close)
	sp, tab, err := b.NewSpace(fmt.Sprintf("rove-zoom-%d", time.Now().UnixNano()), "/tmp", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = b.Client().Destroy(ctx, sp.ID)
	})
	panes := b.Panes(tab.ID)
	if len(panes) == 0 {
		t.Fatal("new space has no panes")
	}
	pane := panes[0].Pane
	b.ZoomPane(pane)
	waitZoom := func(want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for b.Zoomed() != want {
			if time.Now().After(deadline) {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				view, verr := b.Client().View(ctx, sp.ID)
				cancel()
				b.mu.Lock()
				zoom := b.zoom[b.paneOf[pane]]
				b.mu.Unlock()
				var got string
				if view != nil && len(view.Windows) > 0 {
					got = view.Windows[0].TiledZoomed
				}
				t.Fatalf("Zoomed() = %q, want %q; backend zoom=%q server TiledZoomed=%q verr=%v", b.Zoomed(), want, zoom, got, verr)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	waitZoom(pane)
	b.ZoomPane(pane)
	waitZoom("")
}

// TestBackendUndoClosedSpace brings a whole closed space back.
func TestBackendUndoClosedSpace(t *testing.T) {
	b, err := Follow(context.Background(), Config{})
	if err != nil {
		t.Skip("no Rex server:", err)
	}
	t.Cleanup(b.Close)
	sp, tab, err := b.NewSpace(fmt.Sprintf("rove-undospace-%d", time.Now().UnixNano()), "/tmp", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	panes := b.Panes(tab.ID)
	if len(panes) == 0 {
		t.Fatal("new space has no panes")
	}
	paneID := panes[0].Pane
	hasSpace := func(id string) bool {
		for _, p := range b.Places() {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	b.CloseSpace(sp.ID)
	deadline := time.Now().Add(10 * time.Second)
	for hasSpace(sp.ID) {
		if time.Now().After(deadline) {
			t.Fatalf("space %s did not close", sp.ID)
		}
		time.Sleep(50 * time.Millisecond)
	}
	session, window, block, err := b.UndoClose()
	if err != nil {
		t.Fatalf("UndoClose: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = b.Client().Destroy(ctx, sp.ID)
	})
	if session != sp.ID || window != tab.ID || block != paneID {
		t.Fatalf("undo returned %q/%q/%q, want %q/%q/%q", session, window, block, sp.ID, tab.ID, paneID)
	}
	deadline = time.Now().Add(10 * time.Second)
	for !hasSpace(sp.ID) {
		if time.Now().After(deadline) {
			t.Fatal("undone space did not come back")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if b.ActiveSpaceID() != sp.ID {
		t.Fatalf("active space = %q, want restored %q", b.ActiveSpaceID(), sp.ID)
	}
	if got := b.Panes(tab.ID); len(got) == 0 || got[0].Pane != paneID {
		t.Fatalf("restored panes = %+v, want %q", got, paneID)
	}
}
