package rex

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/egoist/mygo/ui"
)

// FlavorShell is the flavor that starts a shell, the usual first block.
const FlavorShell = "com.superlogical.terminal.shell"

// Node is one node of a layout to create: a block from a flavor, or a split
// that holds another node on each side.
type Node struct {
	// Block starts one new block from a flavor.
	Block string `json:"-"`
	// Label names the new block.
	Label string `json:"-"`
	// Options are the flavor's creation options, such as the shell's cwd.
	Options map[string]any `json:"-"`
	// Direction is "horizontal" to put Before on the left, or "vertical" to
	// put it on top. Set only for a split.
	Direction string `json:"-"`
	// Ratio is the fraction of the space Before gets. Zero means half.
	Ratio float64 `json:"-"`
	// Before and After are a split's two halves.
	Before, After *Node
}

// BlockNode is a leaf that starts one block from a flavor.
func BlockNode(flavor string) *Node { return &Node{Block: flavor} }

// ShellNode starts a shell in cwd, or the server's home when cwd is empty.
// The shell flavor accepts one creation option, cwd.
func ShellNode(cwd string) *Node {
	n := BlockNode(FlavorShell)
	if cwd != "" {
		n.Options = map[string]any{"cwd": cwd}
	}
	return n
}

// SplitNode divides a space in two.
func SplitNode(direction string, before, after *Node, ratio float64) *Node {
	return &Node{Direction: direction, Before: before, After: after, Ratio: ratio}
}

// MarshalJSON writes the node the way the server's layout field wants it: a
// node holds either a block or a split, never both.
func (n *Node) MarshalJSON() ([]byte, error) {
	if n == nil {
		return []byte("null"), nil
	}
	if n.Block != "" {
		block := map[string]any{"flavor": n.Block}
		if n.Label != "" {
			block["label"] = n.Label
		}
		if len(n.Options) > 0 {
			block["options"] = n.Options
		}
		return json.Marshal(map[string]any{"block": block})
	}
	out := map[string]any{
		"split": map[string]any{
			"direction": n.Direction,
			"before":    n.Before,
			"after":     n.After,
		},
	}
	if n.Ratio > 0 {
		out["split"].(map[string]any)["ratio"] = n.Ratio
	}
	return json.Marshal(out)
}

// Created is what a call that starts blocks answers. session.create names a
// session and the windows it made; session.new_window and session.new_split
// name the blocks they made and the session's revision afterwards.
type Created struct {
	ID       string    `json:"session_id"`
	WindowID string    `json:"window_id"`
	AnchorID string    `json:"anchor_id"`
	BlockIDs []string  `json:"block_ids"`
	SplitIDs []string  `json:"split_ids"`
	Revision uint64    `json:"revision"`
	Windows  []Created `json:"initial_windows"`
}

// AllBlocks is every block the created windows hold, in the order the server
// made them.
func (c *Created) AllBlocks() []string {
	if c == nil {
		return nil
	}
	if len(c.Windows) == 0 {
		return c.BlockIDs
	}
	var out []string
	for _, w := range c.Windows {
		out = append(out, w.BlockIDs...)
	}
	return out
}

// NewSession makes a session. With no windows it starts empty.
func (c *Client) NewSession(ctx context.Context, label string, windows ...*Node) (*Created, error) {
	params := map[string]any{"label": label}
	if len(windows) > 0 {
		initial := make([]any, 0, len(windows))
		for _, node := range windows {
			initial = append(initial, map[string]any{"layout": node})
		}
		params["initial_windows"] = initial
	}
	var out Created
	if err := c.CallInto(ctx, "session.create", params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// NewWindow adds a window to a session, in front of the others.
func (c *Client) NewWindow(ctx context.Context, session, label string, layout *Node) (*Created, error) {
	params := map[string]any{"session_id": session, "layout": layout}
	if label != "" {
		params["window_label"] = label
	}
	var out Created
	if err := c.CallInto(ctx, "session.new_window", params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Split divides a block's space and starts new blocks beside it. A direction
// of "horizontal" puts the new blocks on the left of side "before", or on the
// right of side "after".
func (c *Client) Split(ctx context.Context, session, anchor, direction, side string, ratio float64, layout *Node) (*Created, error) {
	params := map[string]any{
		"session_id": session,
		"anchor_id":  anchor,
		"direction":  direction,
		"side":       side,
		"layout":     layout,
		// The window shows a split by focusing its new block; the server's
		// default leaves focus on the old pane and keeps a zoom.
		"focus": true,
	}
	if ratio > 0 {
		params["ratio"] = ratio
	}
	var out Created
	if err := c.CallInto(ctx, "session.new_split", params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Focus gives a block the keyboard, making its window active.
func (c *Client) Focus(ctx context.Context, session, block string) error {
	return c.CallInto(ctx, "session.focus_block", map[string]any{
		"session_id": session, "block_id": block,
	}, nil)
}

// SetLabel renames a session. An empty label restores the one the server
// chose.
func (c *Client) SetLabel(ctx context.Context, session, label string) error {
	return c.CallInto(ctx, "session.set_label", map[string]any{
		"session_id": session, "label": label,
	}, nil)
}

// Type writes text to a terminal as if it had been typed. Escape sequences
// stand for keys that are not text, such as "\u001b[A" for the up arrow.
func (c *Client) Type(ctx context.Context, session, block, data string) error {
	return c.CallInto(ctx, "com.superlogical.terminal.write", map[string]any{
		"session_id": session, "block_id": block,
		"args": map[string]any{"data": data},
	}, nil)
}

// SendEvent sends an input event to a block, such as a key press, a paste, or
// a pointer report. Its payload is the event's own fields.
func (c *Client) SendEvent(ctx context.Context, session, block, kind string, payload any) error {
	event := map[string]any{"type": kind}
	if payload != nil {
		event["payload"] = payload
	}
	return c.CallInto(ctx, "block.event", map[string]any{
		"session_id": session, "block_id": block, "event": event,
	}, nil)
}

// CloseBlock ends a block and the program in it. An undoable close holds the
// block for about a minute, so that CloseUndo can bring it back.
func (c *Client) CloseBlock(ctx context.Context, session, block string, undoable bool) error {
	return c.CallInto(ctx, "block.close", map[string]any{
		"session_id": session, "block_id": block, "undoable": undoable,
	}, nil)
}

// CloseUndo puts back what this client closed most recently: a block, a
// window, or a session. It returns the session, window and block the restored
// thing now lives in, any of which may be empty.
func (c *Client) CloseUndo(ctx context.Context) (session, window, block string, err error) {
	var out struct {
		SessionID string `json:"session_id"`
		WindowID  string `json:"window_id"`
		BlockID   string `json:"block_id"`
	}
	err = c.CallInto(ctx, "client.undo_close", nil, &out)
	return out.SessionID, out.WindowID, out.BlockID, err
}

// Destroy ends a session and everything it runs. A connection can act on one
// session at a time, so this attaches first: the server refuses a call on a
// session the connection has not attached to. With undoable set the server
// holds the session for about a minute so CloseUndo can bring it back.
func (c *Client) Destroy(ctx context.Context, session string, undoable ...bool) error {
	if _, err := c.Attach(ctx, session); err != nil {
		return err
	}
	params := map[string]any{"session_id": session}
	if len(undoable) > 0 && undoable[0] {
		params["undoable"] = true
	}
	return c.CallInto(ctx, "session.destroy", params, nil)
}

// Own claims a block for this client. While a terminal has an owner, it takes
// its size and colors from that client, which is how a viewer resizes the
// program it shows.
func (c *Client) Own(ctx context.Context, session, block string) error {
	return c.CallInto(ctx, "session.own_block", map[string]any{
		"session_id": session, "block_ids": []string{block},
	}, nil)
}

// Disown releases a block this client claimed.
func (c *Client) Disown(ctx context.Context, session, block string) error {
	return c.CallInto(ctx, "session.disown_block", map[string]any{
		"session_id": session, "block_ids": []string{block},
	}, nil)
}

// AttachAll makes this connection follow the whole server, so that a list of
// sessions stays current and methods may name any session. It cannot open data
// connections: only session.attach and session.bootstrap allow that.
func (c *Client) AttachAll(ctx context.Context, scope string) ([]Session, error) {
	if scope == "" {
		scope = "session"
	}
	var out struct {
		Sessions []Session `json:"sessions"`
	}
	if err := c.CallInto(ctx, "session.attach_all", map[string]any{"event_scope": scope}, &out); err != nil {
		return nil, err
	}
	return out.Sessions, nil
}

// Resize tells a terminal its grid, and the size of a cell when it is known.
// It applies at once to a block this client owns.
func (c *Client) Resize(ctx context.Context, session, block string, cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return c.CallInto(ctx, "com.superlogical.terminal.resize", map[string]any{
		"session_id": session, "block_id": block,
		"args": map[string]any{"columns": cols, "rows": rows},
	}, nil)
}

// ResizePixels tells a terminal its grid and the size of one cell, which a
// program's pointer reports in pixels need.
func (c *Client) ResizePixels(ctx context.Context, session, block string, cols, rows, cellW, cellH int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	args := map[string]any{"columns": cols, "rows": rows}
	if cellW > 0 && cellH > 0 {
		args["cell_width_px"] = cellW
		args["cell_height_px"] = cellH
	}
	return c.CallInto(ctx, "com.superlogical.terminal.resize", map[string]any{
		"session_id": session, "block_id": block, "args": args,
	}, nil)
}

// SetTheme replaces a terminal's default colors, which the program's questions
// about its colors are answered with.
func (c *Client) SetTheme(ctx context.Context, session, block string, fg, bg, cursor ui.Color) error {
	hex := func(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	return c.CallInto(ctx, "com.superlogical.terminal.set_theme", map[string]any{
		"session_id": session, "block_id": block,
		"args": map[string]any{
			"foreground": hex(fg), "background": hex(bg), "cursor": hex(cursor),
		},
	}, nil)
}

// Screen reads a terminal's screen as plain text, which is the whole screen
// rather than only what changed.
func (c *Client) Screen(ctx context.Context, session, block string) (string, error) {
	var out struct {
		Content string `json:"content"`
	}
	if err := c.CallInto(ctx, "com.superlogical.terminal.format", map[string]any{
		"session_id": session, "block_id": block,
	}, &out); err != nil {
		return "", err
	}
	return out.Content, nil
}

// StatusRecord is one report a program made through the Program Status
// Protocol: what it is doing, and what it said about it.
type StatusRecord struct {
	ID           string `json:"id"`
	State        string `json:"state"` // idle, working, done, blocked or error
	Kind         string `json:"kind"`  // permission, question or auth (blocked)
	App          string `json:"app"`
	EffectiveApp string `json:"effective_app"` // app, or the nearest parent's
	Title        string `json:"title"`
	Msg          string `json:"msg"`
	Progress     *int   `json:"progress"`
	Updated      string `json:"updated_at"`
}

// ProgramStatus reads what the program in a terminal says it is doing. The
// root record is the one that holds the reports which give no ID, and a
// child's app is inherited from its parent.
func (c *Client) ProgramStatus(ctx context.Context, session, block string) ([]StatusRecord, error) {
	var out struct {
		Records []StatusRecord `json:"records"`
	}
	if err := c.CallInto(ctx, "com.superlogical.terminal.program_status", map[string]any{
		"session_id": session, "block_id": block,
	}, &out); err != nil {
		return nil, err
	}
	return out.Records, nil
}

// RootRecord is the record a terminal's own status is read from: the one that
// holds the reports which give no ID, else the first that reported a state.
func RootRecord(records []StatusRecord) *StatusRecord {
	for i := range records {
		if records[i].ID == "" {
			return &records[i]
		}
	}
	if len(records) > 0 {
		return &records[0]
	}
	return nil
}

// Title reads the terminal's title, as a program last set it.
func (c *Client) Title(ctx context.Context, session, block string) (string, error) {
	var out struct {
		Title string `json:"title"`
	}
	if err := c.CallInto(ctx, "com.superlogical.terminal.title", map[string]any{
		"session_id": session, "block_id": block,
	}, &out); err != nil {
		return "", err
	}
	return out.Title, nil
}

// Pwd reads the directory a program in the terminal reported, which it does
// with OSC 7. The result is a file:// URL or a plain path, and empty when no
// program has reported one.
func (c *Client) Pwd(ctx context.Context, session, block string) (string, error) {
	var out struct {
		Pwd string `json:"pwd"`
	}
	if err := c.CallInto(ctx, "com.superlogical.terminal.pwd", map[string]any{
		"session_id": session, "block_id": block,
	}, &out); err != nil {
		return "", err
	}
	return out.Pwd, nil
}
