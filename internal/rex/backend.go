package rex

// This file is the adapter between Rex's model and the vocabulary the window
// reads: herdr's Space, Tab, Node, Terminal, PaneInfo and Agent. Rex calls its
// parts sessions, windows and blocks, and the mapping is one to one:
//
//	session -> Space, whose Tabs are the session's windows
//	window  -> Tab, whose Root is the tiled layer's layout
//	block   -> a Node in that tree, a PaneInfo, and a Terminal
//
// What Rex does not report, and this backend therefore leaves empty rather
// than inventing: git state, a folder per space, machines other than the
// server's own, and a program's argv. Each of those is a gap the window shows
// as an empty value, not a lie.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// Version is what this app tells the server it is.
const Version = "0.1"

// Backend follows a Rex server and answers what the window asks of it.
type Backend struct {
	mu sync.Mutex
	// refreshMu serializes model refreshes. Events and polls ask for one
	// through scheduleRefresh, which coalesces requests made while a refresh
	// is already running.
	refreshMu        sync.Mutex
	refreshScheduled bool
	refreshPending   bool

	client   *Client
	onChange func()

	sessions []Session
	views    map[string]*View

	active    string            // the session the window shows
	activeGen uint64            // incremented whenever active is chosen by the window
	tabs      map[string]string // session -> the window it shows
	zoom      map[string]string // session -> the block zoomed to fill it
	terminal  map[string]*herdr.Terminal
	paneOf    map[string]string // block -> the session that holds it
	// detail is what the server reports about each block that the view does
	// not carry: its title, folder and program status. detailGen counts
	// block events that may have changed it, so a poll knows to read it again.
	detail     map[string]blockDetail
	detailGen  uint64
	detailSeen uint64
	agents     []*herdr.Agent
	seen       map[string]bool
	loadErr    error

	// watchAll says session.attach_all succeeded, so this connection may read
	// and act on every session without joining each one. attached records
	// sessions explicitly joined with session.attach, which data connections
	// and ownership require.
	watchAll bool
	attached map[string]bool

	// Agent alert state mirrors herdr's: a baseline from the first snapshot,
	// then one alert for a finished or blocked transition outside the space
	// shown when it happened.
	alertsReady   bool
	alertStatuses map[string]string
	agentAlerts   []herdr.Agent

	// stamp fingerprints the last model, so a poll that changed nothing does
	// not repaint the window.
	stamp string

	closed chan struct{}
	once   sync.Once
}

// ConnectRuntime names this computer the way the server's hello expects.
func ConnectRuntime() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "windows":
		return "windows"
	case "freebsd":
		return "freebsd"
	}
	return "linux"
}

// Open follows the Rex server the environment names, ready for the window.
func Open() (*Backend, error) {
	return Follow(context.Background(), Config{})
}

// Follow follows the server at the endpoint cfg names, ready for the window.
func Follow(ctx context.Context, cfg Config) (*Backend, error) {
	if cfg.Client.Name == "" {
		cfg.Client = ClientInfo{Kind: "app", Platform: ConnectRuntime(), Name: "Rove", Version: Version}
	}
	client, err := openControl(ctx, cfg)
	if err != nil {
		return nil, err
	}
	b := &Backend{
		client:   client,
		views:    map[string]*View{},
		tabs:     map[string]string{},
		zoom:     map[string]string{},
		terminal: map[string]*herdr.Terminal{},
		paneOf:   map[string]string{},
		detail:   map[string]blockDetail{},
		seen:     map[string]bool{},
		attached: map[string]bool{},
		closed:   make(chan struct{}),
	}
	client.SetHandlers(b.onEvent, nil)
	// Watch every session and its block events up front. A server that does
	// not know session.attach_all falls back to attaching each session as
	// refreshAll reads its view.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	_ = b.attachAll(ctx)
	cancel()
	go b.follow()
	b.refreshAll(context.Background())
	return b, nil
}

// attachAll asks the server to send all sessions' events, including block
// events that change an agent's title or status. The connection may then read
// and act on every session; joining one for terminal data still uses
// session.attach (see attachTo).
func (b *Backend) attachAll(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := b.client.AttachAll(ctx, "all"); err != nil {
		b.mu.Lock()
		b.watchAll = false
		b.mu.Unlock()
		return err
	}
	b.mu.Lock()
	b.watchAll = true
	b.mu.Unlock()
	return nil
}

// noteAttached records that this connection explicitly joined a session.
func (b *Backend) noteAttached(session string) {
	b.mu.Lock()
	if b.attached == nil {
		b.attached = map[string]bool{}
	}
	b.attached[session] = true
	b.mu.Unlock()
}

// Client hands back the connection, for a caller that wants the protocol.
func (b *Backend) Client() *Client { return b.client }

// ServerName names this backend and the server address it follows, for
// Settings.
func (b *Backend) ServerName() (name, detail string) {
	if b.client == nil {
		return "Rex", ""
	}
	return "Rex", b.client.Endpoint()
}

// openControl opens the control connection, as Connect does, under a name
// that does not clash with the one this package gives the window.
func openControl(ctx context.Context, cfg Config) (*Client, error) {
	return Connect(ctx, cfg)
}

// shortID is the last part of an ID, which is what a tab with no label is
// called: window:01a1… becomes 01a1….
func shortID(id string) string {
	if i := strings.LastIndexByte(id, ':'); i >= 0 && i+1 < len(id) {
		return id[i+1:]
	}
	return id
}

// OnChange records what to call when the model changed.
func (b *Backend) OnChange(f func()) {
	b.mu.Lock()
	b.onChange = f
	b.mu.Unlock()
}

func (b *Backend) changed() {
	b.mu.Lock()
	f := b.onChange
	b.mu.Unlock()
	if f != nil {
		f()
	}
}

// follow keeps the model in step: an event says when to read again, a slow
// poll catches what an event cannot say, and a lost control connection is
// restored in place before the model is read again.
func (b *Backend) follow() {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-b.closed:
			return
		case <-b.client.Done():
			if b.isClosed() {
				return
			}
			b.mu.Lock()
			if b.loadErr == nil {
				b.loadErr = errors.New("lost the Rex server; reconnecting…")
			}
			b.mu.Unlock()
			b.changed()
			if !b.reconnect() {
				return
			}
		case <-tick.C:
			b.scheduleRefresh()
		}
	}
}

// isClosed reports whether Close was called.
func (b *Backend) isClosed() bool {
	select {
	case <-b.closed:
		return true
	default:
		return false
	}
}

// reconnect retries the control connection until it comes back or Close is
// called. On success it subscribes to every session again and reloads the
// model, since events may have been missed while the connection was down.
func (b *Backend) reconnect() bool {
	delay := 200 * time.Millisecond
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := b.client.Reconnect(ctx)
		cancel()
		if err == nil {
			b.mu.Lock()
			b.attached = map[string]bool{}
			// A title, folder or agent status may have changed while the
			// connection was down without changing a view revision, so read
			// every block's details again after reconnecting.
			b.detailGen++
			b.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = b.attachAll(ctx)
			cancel()
			b.refreshAll(context.Background())
			b.changed()
			return true
		}
		timer := time.NewTimer(delay)
		select {
		case <-b.closed:
			timer.Stop()
			return false
		case <-timer.C:
		}
		if delay < 5*time.Second {
			delay *= 2
			if delay > 5*time.Second {
				delay = 5 * time.Second
			}
		}
	}
}

// scheduleRefresh asks for one model refresh, coalescing requests that arrive
// while a refresh is already running. One worker at a time reads the server,
// so concurrent events cannot race each other into attaching or overwriting
// stale state.
func (b *Backend) scheduleRefresh() {
	b.mu.Lock()
	if b.refreshScheduled {
		b.refreshPending = true
		b.mu.Unlock()
		return
	}
	b.refreshScheduled = true
	b.mu.Unlock()
	go func() {
		for {
			if b.isClosed() {
				return
			}
			b.refreshAll(context.Background())
			b.mu.Lock()
			if b.refreshPending {
				b.refreshPending = false
				b.mu.Unlock()
				continue
			}
			b.refreshScheduled = false
			b.mu.Unlock()
			return
		}
	}()
}

// onEvent applies one event message. Most events only say that something
// changed; reading the views again is what makes the model right.
func (b *Backend) onEvent(payload json.RawMessage) {
	_, ev, ok := DecodeEvent(payload)
	if !ok {
		return
	}
	if ev.Type == "block_event" {
		var block struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(ev.Payload, &block) == nil && detailEvent(block.Name) {
			b.mu.Lock()
			b.detailGen++
			b.mu.Unlock()
			b.scheduleRefresh()
		}
		return
	}
	switch ev.Type {
	case "session_view_changed", "block_created", "block_closed",
		"window_created", "window_closed", "window_label_changed",
		"active_window_changed", "session_label_changed", "session_created",
		"session_destroyed", "session_moved", "block_owner_changed",
		"creator_changed":
		b.scheduleRefresh()
	}
}

// detailEvent reports whether a block event can change what readDetail
// reads: a block's title, folder, program, or reported status.
func detailEvent(name string) bool {
	switch name {
	case "title_changed", "pwd_changed", "process_changed",
		"program_status_changed", "program_status_removed", "progress_report":
		return true
	}
	return false
}

// refreshAll reads the session list and every view, then rebuilds what the
// window reads from them.
func (b *Backend) refreshAll(ctx context.Context) {
	b.refreshMu.Lock()
	defer b.refreshMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	b.mu.Lock()
	activeGen := b.activeGen
	b.mu.Unlock()
	sessions, err := b.client.SessionList(ctx)
	if err != nil {
		b.mu.Lock()
		b.loadErr = err
		b.mu.Unlock()
		b.changed()
		return
	}
	views := map[string]*View{}
	for _, s := range sessions {
		view, err := b.client.View(ctx, s.ID)
		if err != nil {
			// A server without session.attach_all needs each session joined
			// before its view can be read. Joining never needs to replace an
			// earlier attachment: a connection may hold several.
			if _, attachErr := b.client.Attach(ctx, s.ID); attachErr != nil {
				continue
			}
			b.noteAttached(s.ID)
			if view, err = b.client.View(ctx, s.ID); err != nil {
				continue
			}
		}
		views[s.ID] = view
	}
	// What each block says about itself comes from its own calls, so it is
	// read when the structure or a block event that changes it says so,
	// rather than asking every block on every poll.
	stamp := fingerprint(sessions, views)
	b.mu.Lock()
	changed := b.stamp != stamp
	gen := b.detailGen
	needDetail := changed || gen != b.detailSeen
	b.mu.Unlock()
	var detail map[string]blockDetail
	if needDetail {
		blocks := map[string]string{}
		for id, view := range views {
			for _, w := range view.Windows {
				for _, layer := range w.Layers {
					for _, block := range layer.Blocks {
						blocks[block.ID] = id
					}
				}
			}
		}
		detail = b.readDetail(ctx, blocks)
	}
	b.mu.Lock()
	before := b.stamp
	b.sessions = sessions
	b.views = views
	if detail != nil {
		b.detail = detail
		if b.detailGen == gen {
			b.detailSeen = gen
		}
	}
	activeExists := false
	for _, s := range sessions {
		if s.ID == b.active {
			activeExists = true
			break
		}
	}
	// Only fall back when the window has not chosen another session while
	// this refresh was in flight; a just-created space is not in an older
	// snapshot yet.
	if !activeExists && b.activeGen == activeGen {
		if len(sessions) > 0 {
			b.active = sessions[0].ID
		} else {
			b.active = ""
		}
	}
	b.reindexLocked()
	b.stamp = stamp
	b.loadErr = nil
	after := b.stamp
	b.mu.Unlock()
	if before != after || detail != nil {
		b.changed()
	}
}

// fingerprint says cheaply whether the model changed: a view's revision goes up
// with every change the server knows about.
func fingerprint(sessions []Session, views map[string]*View) string {
	var sb strings.Builder
	for _, s := range sessions {
		sb.WriteString(s.ID)
		sb.WriteByte(0)
		sb.WriteString(s.Label)
		sb.WriteByte(0)
		if v := views[s.ID]; v != nil {
			fmt.Fprintf(&sb, "%d:%d", v.Revision, len(v.Windows))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// reindexLocked rebuilds what is derived from the views: the terminals, the
// block-to-session map, the zoom state, and the agent rows.
func (b *Backend) reindexLocked() {
	terminals := map[string]*herdr.Terminal{}
	paneOf := map[string]string{}
	zoom := map[string]string{}
	var agents []*herdr.Agent
	for _, s := range b.sessions {
		view := b.views[s.ID]
		if view == nil {
			continue
		}
		shown := b.tabs[s.ID]
		if shown == "" {
			shown = view.Active
		}
		for wi, w := range view.Windows {
			if w.ID == shown && w.TiledZoomed != "" {
				zoom[s.ID] = w.TiledZoomed
			}
			for _, layer := range w.Layers {
				for _, block := range layer.Blocks {
					paneOf[block.ID] = s.ID
					t := terminalOf(s, w, block, view, b.seen[block.ID], b.detail[block.ID])
					terminals[block.ID] = t
					if t.Status != nil && t.Word() != "" && t.Word() != "unknown" {
						agent := agentOf(s, w, block, t)
						agent.TabIndex = wi + 1
						agents = append(agents, agent)
					}
				}
			}
		}
	}
	b.terminal = terminals
	b.paneOf = paneOf
	b.zoom = zoom
	sort.SliceStable(agents, func(i, j int) bool {
		ri, rj := herdr.StatusRank(agents[i].Status), herdr.StatusRank(agents[j].Status)
		if ri != rj {
			return ri > rj
		}
		return agents[i].At > agents[j].At
	})
	b.agents = agents
	b.indexAgentAlertsLocked(agents)
}

// indexAgentAlertsLocked keeps done and blocked transitions until the window
// consumes them. The first snapshot is a baseline; a report in the space the
// window is showing, a repeated word, and a turn the person marked done stay
// quiet.
func (b *Backend) indexAgentAlertsLocked(next []*herdr.Agent) {
	statuses := make(map[string]string, len(next))
	for _, ag := range next {
		status := ag.Status
		if t := b.terminal[ag.Address]; t != nil {
			status = t.Word()
		}
		statuses[ag.Address] = status
		if !b.alertsReady || ag.Marked || status != "done" && status != "blocked" {
			continue
		}
		if b.alertStatuses[ag.Address] == status || (b.active != "" && ag.Space == b.active) {
			continue
		}
		alert := *ag
		alert.Status = status
		b.agentAlerts = append(b.agentAlerts, alert)
	}
	b.alertStatuses = statuses
	b.alertsReady = true
}

// terminalOf describes one block as a terminal. Rex keeps the program, so
// what is known comes from the block rather than from a client's own record;
// the argv, the folder and the process are not reported, and stay empty.
func terminalOf(s Session, w Window, block Block, view *View, seen bool, detail blockDetail) *herdr.Terminal {
	t := &herdr.Terminal{
		Address: block.ID,
		State:   "live",
		Title:   block.Label,
		Keep:    true,
		Labels:  map[string]string{},
	}
	// What the program itself reported wins over the label the block started
	// with, which is what a person expects a tab to say.
	if detail.Title != "" {
		t.Title = detail.Title
	}
	if t.Title == "" {
		t.Title = flavorName(block.Flavor)
	}
	if detail.Pwd != "" {
		t.Cwd = pathOf(detail.Pwd)
	}
	if st := detail.Status; st != nil {
		app := st.App
		if app == "" {
			app = st.EffectiveApp
		}
		t.Status = &herdr.Status{
			State:    st.State,
			App:      app,
			Kind:     st.Kind,
			Msg:      st.Msg,
			Title:    st.Title,
			Progress: st.Progress,
		}
	}
	if block.Owner != "" {
		t.Where = block.Owner
	}
	if seen {
		t.Turn = 1
	}
	return t
}

// flavorName is the last part of a flavor, such as shell from
// com.superlogical.terminal.shell.
func flavorName(flavor string) string {
	if i := strings.LastIndexByte(flavor, '.'); i >= 0 && i+1 < len(flavor) {
		return flavor[i+1:]
	}
	return flavor
}

func agentOf(s Session, w Window, block Block, t *herdr.Terminal) *herdr.Agent {
	name := w.Label
	if name == "" {
		name = shortID(w.ID)
	}
	return &herdr.Agent{
		Address:   block.ID,
		Pane:      block.ID,
		Space:     s.ID,
		SpaceName: s.Label,
		Tab:       w.ID,
		TabName:   name,
		Title:     t.Title,
		Status:    t.Word(),
		Marked:    t.Turn > 0,
		Program:   herdr.Program(t),
	}
}

// Close ends the connection. The server keeps the sessions it runs.
func (b *Backend) Close() {
	b.once.Do(func() {
		close(b.closed)
		_ = b.client.Close()
	})
}

// LoadError is why the model could not be read, if it could not.
func (b *Backend) LoadError() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.loadErr
}

// Places is the sessions, each as a space with its windows as tabs.
func (b *Backend) Places() []*herdr.Space {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.spacesLocked()
}

func (b *Backend) spacesLocked() []*herdr.Space {
	out := make([]*herdr.Space, 0, len(b.sessions))
	for i, s := range b.sessions {
		sp := &herdr.Space{ID: s.ID, Name: s.Label, Active: s.ID == b.active, Index: i + 1}
		view := b.views[s.ID]
		if view == nil {
			out = append(out, sp)
			continue
		}
		shown := b.tabs[s.ID]
		if shown == "" {
			shown = view.Active
		}
		for j, w := range view.Windows {
			name := w.Label
			if name == "" {
				name = shortID(w.ID)
			}
			sp.Tabs = append(sp.Tabs, &herdr.Tab{
				ID: w.ID, Name: name, Active: w.ID == shown, Index: j + 1, Root: treeOf(w),
			})
		}
		out = append(out, sp)
	}
	return out
}

// treeOf turns a window's tiled layer into the pane tree the window draws.
//
// The root is always a row, as a herdr document's is, even when the window
// holds one block: the window draws its root as a container that fills the
// area, and a block at the root would be drawn as the container and as the
// pane both.
func treeOf(w Window) *herdr.Node {
	for _, layer := range w.Layers {
		if layer.Tiled() && layer.Layout != nil {
			root := nodeOf(layer.Layout)
			if root != nil && root.Type == "block" {
				weight := 1.0
				return &herdr.Node{
					ID:       w.ID,
					Type:     "row",
					Size:     &herdr.Size{Weight: &weight},
					Children: []*herdr.Node{root},
				}
			}
			return root
		}
	}
	return nil
}

// nodeOf turns one layout node into a pane tree node. Rex divides a node by a
// fraction of its space; the window's tree divides by weight, so a split's
// ratio becomes the two children's weights.
func nodeOf(l *Layout) *herdr.Node {
	if l == nil {
		return nil
	}
	if l.Split == nil {
		weight := 1.0
		// A leaf's ID is its block, which is what the window looks the pane up
		// by, and what the pane card keys its own element with.
		return &herdr.Node{
			ID:      l.Block,
			Type:    "block",
			Size:    &herdr.Size{Weight: &weight},
			Content: &herdr.NodeContent{Terminal: l.Block},
		}
	}
	// A horizontal split puts before on the left, which a row lays out left to
	// right; a vertical one puts it on top, which is a column.
	kind := "row"
	if l.Split.Direction != "horizontal" {
		kind = "column"
	}
	weight := 1.0
	ratio := l.Split.Ratio
	if ratio <= 0 || ratio >= 1 {
		ratio = 0.5
	}
	before, after := ratio, 1-ratio
	left, right := nodeOf(l.Split.Before), nodeOf(l.Split.After)
	if left != nil {
		left.Size = &herdr.Size{Weight: &before}
	}
	if right != nil {
		right.Size = &herdr.Size{Weight: &after}
	}
	// A split's node is keyed by its split ID, which stays the same while the
	// split exists, so the window keeps the same element across views.
	return &herdr.Node{
		ID:       l.Split.ID,
		Type:     kind,
		Size:     &herdr.Size{Weight: &weight},
		Children: []*herdr.Node{left, right},
	}
}

// Active is the space and tab the window shows.
func (b *Backend) Active() (*herdr.Space, *herdr.Tab) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.activeLocked()
}

func (b *Backend) activeLocked() (*herdr.Space, *herdr.Tab) {
	for _, sp := range b.spacesLocked() {
		if sp.ID != b.active {
			continue
		}
		want := b.tabs[b.active]
		for _, tab := range sp.Tabs {
			if tab.ID == want {
				return sp, tab
			}
		}
		if view := b.views[b.active]; view != nil {
			for _, tab := range sp.Tabs {
				if tab.ID == view.Active {
					return sp, tab
				}
			}
		}
		if len(sp.Tabs) > 0 {
			return sp, sp.Tabs[0]
		}
		return sp, nil
	}
	return nil, nil
}

// ActiveSpaceID is the space the window shows.
func (b *Backend) ActiveSpaceID() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.active
}

// Tabs is the shown space's tabs.
func (b *Backend) Tabs() []*herdr.Tab {
	if sp, _ := b.Active(); sp != nil {
		return sp.Tabs
	}
	return nil
}

// Tree is one tab's pane tree.
func (b *Backend) Tree(tabID string) *herdr.Node {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, sp := range b.spacesLocked() {
		for _, tab := range sp.Tabs {
			if tab.ID == tabID {
				return tab.Root
			}
		}
	}
	return nil
}

// SpaceOf is the space a tab belongs to.
func (b *Backend) SpaceOf(tabID string) *herdr.Space {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, sp := range b.spacesLocked() {
		for _, tab := range sp.Tabs {
			if tab.ID == tabID {
				return sp
			}
		}
	}
	return nil
}

// SpaceName is a space's name.
func (b *Backend) SpaceName(sp *herdr.Space) string {
	if sp == nil {
		return ""
	}
	return sp.Name
}

// windowOfLocked finds the session and window a tab names.
func (b *Backend) windowOfLocked(tabID string) (string, *Window) {
	for _, s := range b.sessions {
		view := b.views[s.ID]
		if view == nil {
			continue
		}
		for i := range view.Windows {
			if view.Windows[i].ID == tabID {
				return s.ID, &view.Windows[i]
			}
		}
	}
	return "", nil
}

// sessionOfLocked finds the session that holds a block.
func (b *Backend) sessionOfLocked(block string) (string, *Window) {
	for _, s := range b.sessions {
		view := b.views[s.ID]
		if view == nil {
			continue
		}
		for i := range view.Windows {
			w := &view.Windows[i]
			for _, layer := range w.Layers {
				for _, bb := range layer.Blocks {
					if bb.ID == block {
						return s.ID, w
					}
				}
			}
		}
	}
	return "", nil
}

// Panes is the panes of one tab.
func (b *Backend) Panes(tabID string) []herdr.PaneInfo {
	b.mu.Lock()
	defer b.mu.Unlock()
	session, window := b.windowOfLocked(tabID)
	if window == nil {
		return nil
	}
	var out []herdr.PaneInfo
	for _, layer := range window.Layers {
		if !layer.Tiled() || layer.Minimized() {
			continue
		}
		for _, block := range layer.Blocks {
			out = append(out, b.paneLocked(session, *window, block))
		}
	}
	return out
}

func (b *Backend) paneLocked(session string, w Window, block Block) herdr.PaneInfo {
	info := herdr.PaneInfo{
		Pane:     block.ID,
		Terminal: block.ID,
		Tab:      w.ID,
		Title:    block.Label,
		Focused:  w.Focused == block.ID,
		Movable:  true,
	}
	if t := b.terminal[block.ID]; t != nil {
		info.Title = t.Title
		info.Cwd = t.Cwd
		info.Status = t.Word()
		info.Program = herdr.Program(t)
	}
	if b.zoom[session] == block.ID {
		info.Zoomed = true
	}
	return info
}

// FocusedPane is the pane that receives typing.
func (b *Backend) FocusedPane() herdr.PaneInfo {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, tab := b.activeLocked()
	if tab == nil {
		return herdr.PaneInfo{}
	}
	session, window := b.windowOfLocked(tab.ID)
	if window == nil || window.Focused == "" {
		return herdr.PaneInfo{}
	}
	for _, layer := range window.Layers {
		for _, block := range layer.Blocks {
			if block.ID == window.Focused {
				return b.paneLocked(session, *window, block)
			}
		}
	}
	return herdr.PaneInfo{}
}

// FocusedTerminal is the terminal the focused pane shows.
func (b *Backend) FocusedTerminal() string { return b.FocusedPane().Terminal }

// Zoomed is the terminal zoomed to fill its window, "" when none is.
func (b *Backend) Zoomed() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.zoom[b.active]
}

// PaneKeys is the panes the window shows and the panes it may keep, keyed the
// way the window's own view names them: pane and terminal.
func (b *Backend) PaneKeys() (visible, live map[string]bool) {
	visible, live = map[string]bool{}, map[string]bool{}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, t := range b.terminal {
		visible[t.Address+"|"+t.Address] = true
		live[t.Address+"|"+t.Address] = true
	}
	return visible, live
}

// Terminals is every terminal the server runs.
func (b *Backend) Terminals() []*herdr.Terminal {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]*herdr.Terminal, 0, len(b.terminal))
	for _, t := range b.terminal {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out
}

// Terminal is one terminal by its address.
func (b *Backend) Terminal(addr string) *herdr.Terminal {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.terminal[addr]
}

// Agents is the rows of the agent list.
func (b *Backend) Agents() []*herdr.Agent {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]*herdr.Agent(nil), b.agents...)
}

// TakeAgentAlerts hands over the done and blocked transitions the window has
// not announced yet, for agents outside the space shown when they happened.
func (b *Backend) TakeAgentAlerts() []herdr.Agent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := append([]herdr.Agent(nil), b.agentAlerts...)
	b.agentAlerts = nil
	return out
}

// SpacePrograms is what runs in each space.
func (b *Backend) SpacePrograms() map[string]herdr.ProgramInfo {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]herdr.ProgramInfo{}
	for _, ag := range b.agents {
		out[ag.Space] = ag.Program
	}
	return out
}

// Branch is the git branch of the shown space, which Rex does not report.
func (b *Backend) Branch() string { return "" }

// GitOf is a space's git state, which Rex does not report.
func (b *Backend) GitOf(sp *herdr.Space) herdr.GitStat { return herdr.GitStat{} }

// Machines is the machines blocks run on. A Rex server runs its own, so there
// is one, named for the server.
func (b *Backend) Machines() []*herdr.Machine {
	return []*herdr.Machine{{Name: "rex", Target: "rex", State: "connected"}}
}

// MachineNamed is one machine by name.
func (b *Backend) MachineNamed(name string) *herdr.Machine {
	for _, m := range b.Machines() {
		if m.Name == name {
			return m
		}
	}
	return nil
}

// MachineHome is a machine's home folder, which Rex does not report.
func (b *Backend) MachineHome(name string) string { return "" }

// MachineReady reports whether a machine can run blocks.
func (b *Backend) MachineReady(name string) bool { return name == "" || name == "rex" }

// RefreshMachines reads the machine list again; a Rex server has only itself.
func (b *Backend) RefreshMachines() {}

// AddMachine, RemoveMachine and AddMachineInTerminal change a machine list
// that a Rex server does not have: it runs its own blocks. They say so rather
// than pretending to succeed.
func (b *Backend) AddMachine(target, name string) error {
	return errors.New("a Rex server runs its own blocks: there is no machine to add")
}

func (b *Backend) AddMachineInTerminal(target string) (string, error) {
	return "", errors.New("a Rex server runs its own blocks: there is no machine to add")
}

func (b *Backend) RemoveMachine(name string) error {
	return errors.New("a Rex server runs its own blocks: there is no machine to remove")
}

// ConnectMachine has nothing to connect: the server is the connection.
func (b *Backend) ConnectMachine(name string) error { return nil }

// Exec runs a command on a machine, which a Rex server does only inside a
// block. A caller that needs the result starts a block and reads its screen.
func (b *Backend) Exec(on, cwd string, argv []string, timeout time.Duration) (herdr.ExecResult, error) {
	return herdr.ExecResult{}, errors.New("a Rex server runs commands in a block, not on its own")
}

// Put writes a file to a machine. Rex has its own upload call, which this
// backend does not speak yet.
func (b *Backend) Put(terminalName, name string, data []byte) (herdr.PutResult, error) {
	return herdr.PutResult{}, errors.New("uploading a file to a Rex server is not supported yet")
}

// SetActive shows a space.
func (b *Backend) SetActive(spaceID string) {
	b.mu.Lock()
	b.active = spaceID
	b.activeGen++
	b.mu.Unlock()
	b.attachTo(spaceID)
	b.changed()
}

// SelectSpace shows a space, by 1-based index or by ID, as Herdr does.
func (b *Backend) SelectSpace(index int, id string) {
	b.mu.Lock()
	switch {
	case id != "":
		found := false
		for _, s := range b.sessions {
			if s.ID == id {
				found = true
				break
			}
		}
		if !found {
			b.mu.Unlock()
			return
		}
		b.active = id
		b.activeGen++
	case index > 0 && index <= len(b.sessions):
		b.active = b.sessions[index-1].ID
		b.activeGen++
	default:
		b.mu.Unlock()
		return
	}
	target := b.active
	b.mu.Unlock()
	b.attachTo(target)
	b.changed()
}

// SelectTab shows one tab of the shown space, which is one of its windows.
func (b *Backend) SelectTab(id string) {
	b.mu.Lock()
	session, window := b.windowOfLocked(id)
	if window != nil {
		b.tabs[session] = window.ID
		b.active = session
		b.activeGen++
	}
	b.mu.Unlock()
	if session == "" {
		return
	}
	b.attachTo(session)
	b.changed()
	b.call("session.focus_window", map[string]any{"session_id": session, "window_id": id})
}

// NextSpace moves to another space.
func (b *Backend) NextSpace(delta int) {
	b.mu.Lock()
	if len(b.sessions) == 0 || delta == 0 {
		b.mu.Unlock()
		return
	}
	at := 0
	for i, s := range b.sessions {
		if s.ID == b.active {
			at = i
		}
	}
	n := len(b.sessions)
	at = ((at+delta)%n + n) % n
	b.active = b.sessions[at].ID
	b.activeGen++
	target := b.active
	b.mu.Unlock()
	b.attachTo(target)
	b.changed()
}

// NextTab moves to another tab of the shown space.
func (b *Backend) NextTab(delta int) {
	b.mu.Lock()
	session := b.active
	view := b.views[session]
	if view == nil || len(view.Windows) == 0 || delta == 0 {
		b.mu.Unlock()
		return
	}
	shown := b.tabs[session]
	if shown == "" {
		shown = view.Active
	}
	at := 0
	for i, w := range view.Windows {
		if w.ID == shown {
			at = i
		}
	}
	n := len(view.Windows)
	at = ((at+delta)%n + n) % n
	id := view.Windows[at].ID
	b.tabs[session] = id
	b.mu.Unlock()
	b.changed()
	b.call("session.focus_window", map[string]any{"session_id": session, "window_id": id})
}

// MoveSpace reorders the sessions. index is the 1-based place the session
// should take, as the window's sidebar drag gives it; the server takes the
// session that will follow the moved one.
func (b *Backend) MoveSpace(id string, index int) {
	b.mu.Lock()
	order, before, ok := reorderSessions(b.sessions, id, index)
	if !ok {
		b.mu.Unlock()
		return
	}
	b.sessions = order
	b.mu.Unlock()
	b.attachTo(id)
	b.changed()
	params := map[string]any{"session_id": id}
	if before != "" {
		params["before_session_id"] = before
	}
	b.call("session.move", params)
}

// reorderSessions places id at the 1-based index and returns the new order
// and the session that follows it, "" when it is last.
func reorderSessions(sessions []Session, id string, index int) ([]Session, string, bool) {
	from := -1
	for i, s := range sessions {
		if s.ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return sessions, "", false
	}
	rest := make([]Session, 0, len(sessions)-1)
	rest = append(rest, sessions[:from]...)
	rest = append(rest, sessions[from+1:]...)
	at := min(max(index-1, 0), len(rest))
	before := ""
	if at < len(rest) {
		before = rest[at].ID
	}
	out := make([]Session, 0, len(sessions))
	out = append(out, rest[:at]...)
	out = append(out, sessions[from])
	out = append(out, rest[at:]...)
	return out, before, true
}

// MoveTab reorders a session's windows, placing the tab before another.
// index is the 1-based place in the window order.
func (b *Backend) MoveTab(id string, index int) {
	b.mu.Lock()
	session, _ := b.windowOfLocked(id)
	view := b.views[session]
	var before string
	if view != nil {
		order, next, ok := reorderWindows(view.Windows, id, index)
		if !ok {
			b.mu.Unlock()
			return
		}
		view.Windows = order
		before = next
	}
	b.mu.Unlock()
	if session == "" {
		return
	}
	b.attachTo(session)
	b.changed()
	params := map[string]any{"session_id": session, "window_id": id}
	if before != "" {
		params["before_window_id"] = before
	}
	b.call("session.move_window", params)
}

// reorderWindows places the window id at the 1-based index and returns the
// new order and the window that follows it, "" when it is last.
func reorderWindows(windows []Window, id string, index int) ([]Window, string, bool) {
	from := -1
	for i, w := range windows {
		if w.ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return windows, "", false
	}
	rest := make([]Window, 0, len(windows)-1)
	rest = append(rest, windows[:from]...)
	rest = append(rest, windows[from+1:]...)
	at := min(max(index-1, 0), len(rest))
	before := ""
	if at < len(rest) {
		before = rest[at].ID
	}
	out := make([]Window, 0, len(windows))
	out = append(out, rest[:at]...)
	out = append(out, windows[from])
	out = append(out, rest[at:]...)
	return out, before, true
}

// MoveMachine reorders the machines, of which a Rex server has one.
func (b *Backend) MoveMachine(name string, index int) {}

// Go moves focus in a direction, leaving focus where no pane is that way.
func (b *Backend) Go(direction string) {
	pane := b.FocusedPane()
	if pane.Pane == "" {
		return
	}
	b.call("session.focus_direction", map[string]any{
		"session_id": b.sessionOfPane(pane.Pane), "direction": direction,
	})
}

// sessionOfPane is the session that holds a block.
func (b *Backend) sessionOfPane(block string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.paneOf[block]
}

// ZoomPane fills the window with a pane, or puts it back.
func (b *Backend) ZoomPane(pane string) {
	b.mu.Lock()
	session := b.paneOf[pane]
	if session == "" {
		b.mu.Unlock()
		return
	}
	zoom := b.zoom[session] != pane
	if zoom {
		b.zoom[session] = pane
	} else {
		delete(b.zoom, session)
	}
	b.mu.Unlock()
	b.changed()
	b.call("session.zoom_block", map[string]any{
		"session_id": session, "block_id": pane, "zoom": zoom,
	})
}

// FocusPane gives a pane the keyboard.
func (b *Backend) FocusPane(pane string) {
	if session := b.sessionOfPane(pane); session != "" {
		b.call("session.focus_block", map[string]any{
			"session_id": session, "block_id": pane,
		})
	}
}

// FocusTerminal gives a terminal's pane the keyboard, and reports whether the
// window shows it at all.
func (b *Backend) FocusTerminal(addr string) bool {
	if b.Terminal(addr) == nil {
		return false
	}
	b.FocusPane(addr)
	return true
}

// SetWeights resizes two neighbouring panes. The window names them by weight,
// which is how its own tree shares space; Rex names a border by the two blocks
// on either side of it and the fraction the first one gets, so the weights
// become that fraction.
func (b *Backend) SetWeights(tabID string, weights map[string]float64) bool {
	if len(weights) != 2 {
		return false
	}
	var one, other string
	var oneWeight, otherWeight float64
	for id, w := range weights {
		if one == "" {
			one, oneWeight = id, w
			continue
		}
		other, otherWeight = id, w
	}
	b.mu.Lock()
	session, window := b.windowOfLocked(tabID)
	var layout *Layout
	if window != nil {
		for _, layer := range window.Layers {
			if layer.Tiled() {
				layout = layer.Layout
			}
		}
	}
	b.mu.Unlock()
	if session == "" || layout == nil {
		return false
	}
	direction, flip, ok := findBorder(layout, one, other)
	if !ok {
		return false
	}
	// The border runs one way between these two blocks; which of them sits on
	// the before side decides what the ratio means.
	before, beforeWeight := one, oneWeight
	after := other
	if flip {
		before, beforeWeight = other, otherWeight
		after = one
	}
	total := beforeWeight + otherWeight
	if total <= 0 {
		return false
	}
	ratio := beforeWeight / total
	if ratio <= 0 || ratio >= 1 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := b.client.CallInto(ctx, "session.resize_pane", map[string]any{
		"session_id":      session,
		"direction":       direction,
		"before_block_id": before,
		"after_block_id":  after,
		"ratio":           ratio,
	}, nil)
	if err != nil {
		return false
	}
	// The server's next view carries the new ratio, so the window redraws from
	// what the server says rather than from a guess.
	b.scheduleRefresh()
	return true
}

// findBorder walks a layout for the split that divides two blocks, and says
// which way that split runs and whether the caller has the two the other way
// round from the layout.
func findBorder(l *Layout, one, other string) (direction string, flip, ok bool) {
	if l == nil || l.Split == nil {
		return "", false, false
	}
	s := l.Split
	switch {
	case holds(s.Before, one) && holds(s.After, other):
		return s.Direction, false, true
	case holds(s.Before, other) && holds(s.After, one):
		return s.Direction, true, true
	}
	// Both on the same side: the border between them is deeper.
	if holds(s.Before, one) && holds(s.Before, other) {
		return findBorder(s.Before, one, other)
	}
	if holds(s.After, one) && holds(s.After, other) {
		return findBorder(s.After, one, other)
	}
	return "", false, false
}

// holds reports whether a layout node contains a block.
func holds(l *Layout, block string) bool {
	if l == nil {
		return false
	}
	if l.Split == nil {
		return l.Block == block
	}
	return holds(l.Split.Before, block) || holds(l.Split.After, block)
}

// NewSpace makes a session with one window and a shell. folder starts the
// shell there; empty lets the server use its home directory. Rex shells take
// no argv creation option, so argv is ignored.
func (b *Backend) NewSpace(name, folder string, machine string, argv []string) (*herdr.Space, *herdr.Tab, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	made, err := b.client.NewSession(ctx, name, ShellNode(folder))
	if err != nil {
		return nil, nil, err
	}
	b.mu.Lock()
	b.active = made.ID
	b.activeGen++
	if len(made.Windows) > 0 {
		b.tabs[made.ID] = made.Windows[0].WindowID
	}
	b.mu.Unlock()
	b.refreshAll(ctx)
	b.changed()
	for _, sp := range b.Places() {
		if sp.ID == made.ID {
			var tab *herdr.Tab
			if len(sp.Tabs) > 0 {
				tab = sp.Tabs[0]
			}
			return sp, tab, nil
		}
	}
	return nil, nil, fmt.Errorf("rex: session %s did not appear", made.ID)
}

// NewTab adds a window to the shown session. With no folder it starts in the
// folder of the focused pane, else the server's home.
func (b *Backend) NewTab(name, folder string, argv []string) (*herdr.Tab, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b.mu.Lock()
	session := b.active
	b.mu.Unlock()
	if session == "" {
		return nil, errors.New("rex: no session to add a window to")
	}
	if folder == "" {
		folder = b.FocusedPane().Cwd
	}
	made, err := b.client.NewWindow(ctx, session, name, ShellNode(folder))
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.tabs[session] = made.WindowID
	b.mu.Unlock()
	b.refreshAll(ctx)
	for _, sp := range b.Places() {
		if sp.ID != session {
			continue
		}
		for _, tab := range sp.Tabs {
			if tab.ID == made.WindowID {
				return tab, nil
			}
		}
	}
	return &herdr.Tab{ID: made.WindowID, Name: name}, nil
}

// RenameSpace renames a session.
func (b *Backend) RenameSpace(id, name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b.attachTo(id)
	if err := b.client.SetLabel(ctx, id, name); err != nil {
		return
	}
	b.mu.Lock()
	for i := range b.sessions {
		if b.sessions[i].ID == id {
			b.sessions[i].Label = name
		}
	}
	b.mu.Unlock()
	b.changed()
}

// RenameTab renames a window.
func (b *Backend) RenameTab(id, name string) {
	b.mu.Lock()
	session, _ := b.windowOfLocked(id)
	b.mu.Unlock()
	if session == "" {
		return
	}
	b.call("session.set_window_label", map[string]any{
		"session_id": session, "window_id": id, "label": name,
	})
}

// CloseSpace ends a session and everything it runs, undoably, as a person
// closing a space expects.
func (b *Backend) CloseSpace(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b.attachTo(id)
	if err := b.client.Destroy(ctx, id, true); err != nil {
		return
	}
	b.mu.Lock()
	delete(b.views, id)
	delete(b.tabs, id)
	delete(b.zoom, id)
	delete(b.attached, id)
	kept := b.sessions[:0]
	for _, s := range b.sessions {
		if s.ID != id {
			kept = append(kept, s)
		}
	}
	b.sessions = kept
	if b.active == id {
		b.active = ""
		if len(b.sessions) > 0 {
			b.active = b.sessions[0].ID
		}
		b.activeGen++
	}
	b.reindexLocked()
	b.mu.Unlock()
	b.changed()
	b.scheduleRefresh()
}

// CloseTab closes a window and the blocks in it, undoably.
func (b *Backend) CloseTab(id string) {
	b.mu.Lock()
	session, _ := b.windowOfLocked(id)
	b.mu.Unlock()
	if session == "" {
		return
	}
	b.attachTo(session)
	b.call("session.close_window", map[string]any{"session_id": session, "window_id": id, "undoable": true})
	b.scheduleRefresh()
}

// ClosePane closes one pane's block, undoably, as a person closing it expects.
func (b *Backend) ClosePane(pane string) {
	b.mu.Lock()
	session := b.paneOf[pane]
	b.mu.Unlock()
	if session == "" {
		return
	}
	b.attachTo(session)
	b.call("block.close", map[string]any{"session_id": session, "block_id": pane, "undoable": true})
	b.scheduleRefresh()
}

// UndoClose reopens what this client closed most recently: a block, a window
// or a session, if the server still holds it. It then shows what came back.
func (b *Backend) UndoClose() (spaceID, tabID, paneID string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	session, window, block, err := b.client.CloseUndo(ctx)
	if err != nil {
		return "", "", "", err
	}
	b.refreshAll(ctx)
	b.mu.Lock()
	if session != "" {
		b.active = session
		b.activeGen++
		if window != "" {
			b.tabs[session] = window
		}
	}
	b.mu.Unlock()
	b.changed()
	return session, window, block, nil
}

// ClosePaneIfTerminal closes a pane when it still shows the expected terminal,
// so a pane whose terminal changed is left alone.
func (b *Backend) ClosePaneIfTerminal(pane, expectedTerminal string) bool {
	if b.Terminal(expectedTerminal) == nil {
		return false
	}
	b.ClosePane(pane)
	return true
}

// Split divides the focused pane and starts a shell beside it.
func (b *Backend) Split(direction string, argv []string) (*herdr.PaneInfo, error) {
	return b.splitWith(direction, ShellNode(""))
}

// splitWith divides the focused pane and adds node beside it.
func (b *Backend) splitWith(direction string, node *Node) (*herdr.PaneInfo, error) {
	pane := b.FocusedPane()
	if pane.Pane == "" {
		return nil, errors.New("rex: no pane to split")
	}
	vertical, before := false, false
	switch direction {
	case "down":
		vertical = true
	case "left":
		before = true
	case "up":
		vertical, before = true, true
	}
	dir, side := "horizontal", "after"
	if vertical {
		dir = "vertical"
	}
	if before {
		side = "before"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	made, err := b.client.Split(ctx, b.sessionOfPane(pane.Pane), pane.Pane, dir, side, 0.5, node)
	if err != nil {
		return nil, err
	}
	if len(made.BlockIDs) == 0 {
		return nil, errors.New("rex: the split made no block")
	}
	block := made.BlockIDs[0]
	b.refreshAll(ctx)
	info := b.paneIn(pane.Tab, block)
	return &info, nil
}

// paneIn reads a pane by its block, once the model has caught up.
func (b *Backend) paneIn(tabID, block string) herdr.PaneInfo {
	for _, p := range b.Panes(tabID) {
		if p.Pane == block {
			return p
		}
	}
	return herdr.PaneInfo{Pane: block, Terminal: block, Tab: tabID}
}

// Swap trades the focused pane with its neighbour, which the window's own keys
// name as a direction.
func (b *Backend) Swap(direction string) {
	b.Go(direction)
}

// RecoverPane brings back a pane's terminal. A Rex block keeps running, so the
// block it names is already there.
func (b *Backend) RecoverPane(paneID, expectedTerminal string) (string, error) {
	if b.Terminal(expectedTerminal) != nil {
		return expectedTerminal, nil
	}
	return "", errors.New("rex: the block is gone")
}

// WriteDoc saves the model. A Rex server keeps the model itself.
func (b *Backend) WriteDoc() {}

// SaveView and LoadView are the window's own saved view, which this backend
// leaves to the window.
func (b *Backend) SaveView() {}

func (b *Backend) LoadView() {}

// KeepTerminal gives a running terminal a pane in the shown tab. A Rex block is
// always in a window, so this focuses it instead.
func (b *Backend) KeepTerminal(addr string) (string, error) {
	if b.Terminal(addr) == nil {
		return "", fmt.Errorf("rex: no block %q", addr)
	}
	b.FocusPane(addr)
	return addr, nil
}

// HideTerminal takes a terminal off the screen, leaving it running.
func (b *Backend) HideTerminal(pane string) { b.ClosePane(pane) }

// ParkTerminal leaves a terminal running with no pane, which Rex does when a
// block is detached. This backend leaves it where it is.
func (b *Backend) ParkTerminal(addr string) {}

// KillTerminal ends a block's program.
func (b *Backend) KillTerminal(addr string) { b.ClosePane(addr) }

// MarkDone records that a person read an agent's turn as done.
func (b *Backend) MarkDone(addr string, done bool) {
	b.mu.Lock()
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	if done {
		b.seen[addr] = true
	} else {
		delete(b.seen, addr)
	}
	b.reindexLocked()
	b.mu.Unlock()
	b.changed()
}

// QueryOf is the terminal a pane shows in place of its own, which this backend
// never does.
func (b *Backend) QueryOf(pane string) string { return "" }

// ShowTerminal shows a terminal in a pane.
func (b *Backend) ShowTerminal(addr, pane string) { b.FocusPane(pane) }

// RunOnMachine runs a command: a Rex server runs one in a block, so this
// splits the focused pane and answers with the new block.
func (b *Backend) RunOnMachine(argv []string, on string) (string, error) {
	pane, err := b.Split("right", argv)
	if err != nil {
		return "", err
	}
	return pane.Terminal, nil
}

// OpenTerminal starts a terminal in a folder: a split for right or down,
// otherwise a tab, or a new space when nothing is open.
func (b *Backend) OpenTerminal(argv []string, folder, place string) {
	if sp, tab := b.Active(); sp == nil || tab == nil {
		_, _, _ = b.NewSpace("", folder, "", argv)
		return
	}
	switch place {
	case "right", "down":
		_, _ = b.splitWith(place, ShellNode(folder))
	default:
		_, _ = b.NewTab("", folder, argv)
	}
}

// Attach views one terminal: what it writes is read, what is typed is sent,
// and the size and colors go to the server, which keeps the program.
//
// A block follows its owner for size and colors, so this claims the block
// before showing it, and gives it up when the view ends.
func (b *Backend) Attach(addr string, cols, rows int, fg, bg, cursor ui.Color, cellW, cellH int) (*herdr.Attach, error) {
	b.mu.Lock()
	session := b.paneOf[addr]
	b.mu.Unlock()
	if session == "" {
		return nil, fmt.Errorf("rex: no block %q", addr)
	}
	b.attachTo(session)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// A view that cannot claim the block still shows it; it just cannot set
	// its size.
	_ = b.client.Own(ctx, session, addr)
	data, err := b.client.OpenData(ctx, session, addr)
	if err != nil {
		return nil, err
	}
	sized := cols > 0 && rows > 0
	if sized {
		_ = b.client.ResizePixels(ctx, session, addr, cols, rows, cellW, cellH)
	}
	t := &target{
		data: data, stream: make(chan herdr.Chunk, 64), apc: newAPCReader(data.Nonce),
		backend: b, session: session, block: addr, done: make(chan struct{}),
	}
	go t.pump()
	if sized {
		// The attach's own resize already gave the server this grid; mark
		// the stream drawable so the screen replacing the snapshot is asked
		// for without waiting for a later resize that may never come.
		t.sized()
	}
	resize := func(cols, rows, cellW, cellH int) error {
		// The first resize is the view telling this stream the size it shows,
		// which is when the screen can be drawn where it belongs.
		t.sized()
		return b.client.ResizePixels(context.Background(), session, addr, cols, rows, cellW, cellH)
	}
	write := func(p []byte) (int, error) {
		if err := b.client.Type(context.Background(), session, addr, string(p)); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	theme := func(fg, bg, cursor ui.Color, cellW, cellH int) error {
		return b.client.SetTheme(context.Background(), session, addr, fg, bg, cursor)
	}
	detach := func() {
		t.stop()
		_ = b.client.Disown(context.Background(), session, addr)
	}
	// ResizeByConn is left off on purpose. It makes the screen take its size
	// only from a resize the stream carries, and Rex's stream carries none:
	// the grid comes out of a Rex message, not out of an escape sequence. With
	// it on, the screen would keep its starting size and drop the text this
	// path draws. The cost is that a line wraps here at this view's width
	// rather than at the server's.
	return herdr.NewStreamView(t.output, write, resize, theme, t.endError, detach, fg, bg, cursor, cellW, cellH), nil
}

// target is one terminal's stream, as a view reads it.
type target struct {
	data   *Data
	stream chan herdr.Chunk

	// apc splits what the program wrote from Rex's own messages, which carry
	// the grid and the colors the server set.
	apc *apcReader
	// backend, session and block name the terminal, so that the screen can be
	// asked for as text when the stream opens with a snapshot this app cannot
	// decode.
	backend *Backend
	session string
	block   string
	// seenSnapshot says the stream's first chunk has been handled. wantScreen
	// says the screen still has to be drawn in place of the snapshot, drawable
	// says the view has told this stream its size, and drew says it is done.
	seenSnapshot bool
	wantScreen   bool
	drawable     bool
	drew         bool
	// size is the grid the server last reported, which the view lays out at
	// instead of the size it fits: the program wrote its output for that
	// grid.
	mu   sync.Mutex
	size *Resize
	end  error

	done     chan struct{}
	stopOnce sync.Once
}

// herdrStream is one read of the stream, told to the view.
type herdrStream = herdr.Chunk

// Chunk is one read of a terminal's stream: the bytes, or the error that
// ended it. A backend pushes these at a view.
type Chunk struct {
	Data []byte
	Err  error
}

// pump reads the stream and hands what it reads to the view, one read at a
// time. It splits out Rex's own messages, which carry the grid and the colors,
// and hands on only what the program wrote. It stops when the view ends or the
// stream does.
func (t *target) pump() {
	for {
		select {
		case <-t.done:
			return
		default:
		}
		chunk, err := t.data.Read(context.Background())
		if len(chunk) > 0 {
			chunk = t.snapshot(chunk)
			pass, messages := t.apc.feed(chunk)
			for _, m := range messages {
				t.control(m)
			}
			if len(pass) > 0 && !t.deliver(herdr.Chunk{Data: pass}) {
				return
			}
		}
		if err != nil {
			t.finish(err)
			return
		}
	}
}

// snapshotMagic opens the binary snapshot Rex sends before a terminal's output.
const snapshotMagic = "GHOSTSNP"

// snapshot handles the opening of a stream. Rex starts each data connection
// with one message holding a snapshot of the terminal in Ghostty's binary
// format, and everything after it is what the program wrote. A libghostty
// terminal decodes such a snapshot; this app's cannot, because MyGo binds
// terminal_vt_write and the formatter but not snapshot_decoder.
//
// So the snapshot's message is dropped, and the screen is drawn from the
// server's own reading of it, com.superlogical.terminal.format, which is the
// screen as text. What that costs is the styles and the scrollback the snapshot
// carried; what it keeps is the screen, which is what a person needs to see.
func (t *target) snapshot(chunk []byte) []byte {
	t.mu.Lock()
	seen := t.seenSnapshot
	t.mu.Unlock()
	if seen {
		return chunk
	}
	t.mu.Lock()
	t.seenSnapshot = true
	t.mu.Unlock()
	if len(chunk) < len(snapshotMagic) || string(chunk[:len(snapshotMagic)]) != snapshotMagic {
		// The stream did not open with a snapshot, so this chunk is the
		// program's output and belongs on the screen.
		return chunk
	}
	// One message holds the whole snapshot, so nothing of it is left over.
	// The screen comes from the server instead, drawn once the view has told
	// this stream the size it shows: text laid out before that would be laid
	// out at the size the terminal started with, and the view's first resize
	// would reflow it away.
	t.mu.Lock()
	t.wantScreen = true
	t.mu.Unlock()
	t.drawScreenIfReady()
	return nil
}

// drawScreenIfReady draws the screen once the view has told this stream its
// size, which is when the text will land where it belongs.
func (t *target) drawScreenIfReady() {
	t.mu.Lock()
	ready := t.wantScreen && t.drawable && !t.drew
	if ready {
		t.drew = true
	}
	t.mu.Unlock()
	if ready {
		t.drawScreen()
	}
}

// sized notes the size the view shows, which is what makes drawing the screen
// worth doing.
func (t *target) sized() {
	t.mu.Lock()
	t.drawable = true
	t.mu.Unlock()
	t.drawScreenIfReady()
}

// drawScreen asks the server for the terminal's screen as text and hands it to
// the view, which is what stands in for a snapshot this app cannot decode.
func (t *target) drawScreen() {
	if t.backend == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	text, err := t.backend.client.Screen(ctx, t.session, t.block)
	if err != nil || text == "" {
		return
	}
	t.deliver(herdr.Chunk{Data: screenAsVT(text)})
}

// screenAsVT turns a screen of plain text into escape sequences a terminal
// draws: the screen is cleared first, and each line ends with a carriage
// return and a line feed.
func screenAsVT(text string) []byte {
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J")
	for i, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(line)
	}
	return []byte(b.String())
}

// control applies one of Rex's messages to the view.
func (t *target) control(m ControlMessage) {
	switch m.Type {
	case "resize":
		if r, ok := resizeOf(m); ok && r.Cols > 0 && r.Rows > 0 {
			t.mu.Lock()
			t.size = &r
			t.mu.Unlock()
		}
	case "theme":
		// The colors are the view's to show, and the window sets them from its
		// own theme, so a theme message is recorded only for a caller that
		// asks. What matters here is that it never reaches the screen.
	case "child_exited":
		if e, ok := childExitedOf(m); ok {
			t.mu.Lock()
			if t.end == nil {
				if e.ExitCode != nil && *e.ExitCode != 0 {
					t.end = fmt.Errorf("the program exited with status %d", *e.ExitCode)
				} else {
					t.end = io.EOF
				}
			}
			t.mu.Unlock()
		}
	}
}

// grid is the size the server reported, and whether it reported one.
func (t *target) grid() (Resize, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.size == nil {
		return Resize{}, false
	}
	return *t.size, true
}

// deliver hands one chunk to the view, and reports whether the view is still
// there to take it. A view that has stopped is not waited for.
func (t *target) deliver(c herdr.Chunk) bool {
	select {
	case t.stream <- c:
		return true
	case <-t.done:
		return false
	}
}

// finish records why the stream ended and tells the view, unless it has
// already gone.
func (t *target) finish(err error) {
	t.mu.Lock()
	if t.end == nil {
		t.end = err
	}
	t.mu.Unlock()
	t.deliver(herdr.Chunk{Err: err})
}

// output is the channel the view reads.
func (t *target) output() <-chan herdr.Chunk { return t.stream }

// endError says why the stream ended, once it has.
func (t *target) endError() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.end != nil {
		return t.end
	}
	return errors.New("rex: the stream ended")
}

// stop ends the stream and lets the reader go.
func (t *target) stop() {
	t.stopOnce.Do(func() {
		close(t.done)
		_ = t.data.Close()
	})
}

// call runs a method the window's action asked for, and keeps a failure from
// stopping the window: the next refresh shows what really happened.
func (b *Backend) call(method string, params map[string]any) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _, _ = b.client.Call(ctx, method, params)
}

// attachTo joins one session explicitly, so the connection may open data
// streams for its blocks and claim them. With session.attach_all active the
// connection can already call methods on every session; this is only needed
// before data.connect / own_block. Calling session.attach again is safe.
func (b *Backend) attachTo(session string) {
	if session == "" || b.client == nil {
		return
	}
	b.mu.Lock()
	if b.attached == nil {
		b.attached = map[string]bool{}
	}
	if b.attached[session] {
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := b.client.Attach(ctx, session); err != nil {
		return
	}
	b.noteAttached(session)
}

// blockDetail is what the server reports about one block beyond its place in
// the view: the title a program set, the folder it reported, and what it says
// it is doing.
type blockDetail struct {
	Title  string
	Pwd    string
	Status *StatusRecord
}

// readDetail asks every block what it says about itself, and keeps the answers
// for the next build of the model. It is best effort: a block that went away
// between the view and this call simply has no detail.
func (b *Backend) readDetail(ctx context.Context, blocks map[string]string) map[string]blockDetail {
	out := make(map[string]blockDetail, len(blocks))
	for block, session := range blocks {
		var d blockDetail
		if title, err := b.client.Title(ctx, session, block); err == nil {
			d.Title = title
		}
		if pwd, err := b.client.Pwd(ctx, session, block); err == nil {
			d.Pwd = pwd
		}
		if records, err := b.client.ProgramStatus(ctx, session, block); err == nil {
			d.Status = RootRecord(records)
		}
		out[block] = d
	}
	return out
}

// pathOf is the directory a terminal reported: a file:// URL becomes a path,
// and a plain path stays as it is.
func pathOf(pwd string) string {
	if rest, ok := strings.CutPrefix(pwd, "file://"); ok {
		// A file URL's path may be percent-escaped, and a host is possible.
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			if unescaped, err := url.PathUnescape(rest[i:]); err == nil {
				return unescaped
			}
			return rest[i:]
		}
		return rest
	}
	return pwd
}
