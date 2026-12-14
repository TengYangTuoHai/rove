package rex

import (
	"context"
	"encoding/json"
)

// Session is one session as session.list names it.
type Session struct {
	ID    string `json:"session_id"`
	Label string `json:"label"`
}

// View is a session's structure, as session.view returns it: windows, their
// layers, and the blocks in them.
type View struct {
	// Revision goes up by one with each change to the view. A view with a
	// higher revision is newer, even across a server restart, where it jumps
	// ahead. Compare revisions only within one session.
	Revision  uint64   `json:"revision"`
	SessionID string   `json:"session_id"`
	Label     string   `json:"label"`
	Active    string   `json:"active_window_id"`
	Windows   []Window `json:"windows"`
}

// Window is one tab of a session: a layout of blocks, and floating layers
// above it.
type Window struct {
	ID string `json:"window_id"`
	// Label is what the person called the window, empty when they did not.
	Label string `json:"label"`
	// Focused is the block that receives typing while the window is active.
	Focused string `json:"focused_block_id"`
	// Zoomed is the focused block when it fills the window. If it equals
	// TiledZoomed, the tiled layer's block is zoomed; otherwise the block is
	// in a floating layer and draws over every layer.
	Zoomed      string  `json:"zoomed_block_id"`
	TiledZoomed string  `json:"tiled_zoomed_block_id"`
	Layers      []Layer `json:"layers"`
}

// Layer is one surface of a window: the tiled layer that fills it, or a
// floating one above.
type Layer struct {
	ID string `json:"layer_id"`
	// Kind is "tiled" or "floating". A kind this package does not know is
	// drawn as floating, as the server asks.
	Kind string `json:"kind"`
	// Bounds is [x, y, w, h] as fractions of the window.
	Bounds [4]float64 `json:"bounds"`
	// State is "minimized" for a floating layer that is not drawn; its
	// blocks keep running.
	State string `json:"state"`
	// Layout is the tree that divides the layer, nil when it holds nothing.
	Layout *Layout `json:"layout"`
	// Blocks are the layer's blocks in layout order.
	Blocks []Block `json:"blocks"`
}

// Tiled reports whether the layer fills the window.
func (l Layer) Tiled() bool { return l.Kind == "tiled" }

// Minimized reports whether the person folded the layer away.
func (l Layer) Minimized() bool { return l.State == "minimized" }

// Layout is one node of the tree that divides a layer: a block, or a split
// that holds another node on each side.
type Layout struct {
	// Rect is [x, y, w, h] as fractions of the window.
	Rect [4]float64 `json:"rect"`
	// Block is the block at this node, set only when Split is nil.
	Block string `json:"block_id"`
	// Split divides this node in two, set only when Block is empty.
	Split *Split `json:"split"`
}

// Split divides a node's space: before gets Ratio of it, after the rest.
type Split struct {
	// ID stays the same while the split exists, so it matches across views.
	ID string `json:"split_id"`
	// Direction is "horizontal" to put before on the left, or "vertical" to
	// put it on top. A direction this package does not know is drawn
	// horizontal, as the server asks.
	Direction string  `json:"direction"`
	Ratio     float64 `json:"ratio"`
	Before    *Layout `json:"before"`
	After     *Layout `json:"after"`
}

// Block is one application in a window. Today that is always a terminal.
type Block struct {
	ID    string `json:"block_id"`
	Label string `json:"label"`
	// Creator is the creator that made the block, such as
	// com.superlogical.terminal; Flavor is the way it was made, such as
	// com.superlogical.terminal.shell.
	Creator string `json:"creator_name"`
	Flavor  string `json:"flavor"`
	// Host identifies the machine and account the block runs as. It matches
	// the server's own host_id for a block on this machine.
	Host string `json:"host_id"`
	// Owner is the client that owns the block, which sets its size and
	// colors. Empty when nothing owns it.
	Owner string `json:"owner"`
}

// ListedBlock is one block as session.list_blocks names it, which also lists
// the blocks no window holds.
type ListedBlock struct {
	Block
	// Placement is "placed" or "detached". A value this package does not know
	// is treated as detached, as the server asks.
	Placement string `json:"placement"`
	Window    string `json:"window_id"`
}

// Detached reports whether no window holds the block.
func (b ListedBlock) Detached() bool { return b.Placement != "placed" }

// SessionList asks the server for its sessions.
func (c *Client) SessionList(ctx context.Context) ([]Session, error) {
	var out struct {
		Sessions []Session `json:"sessions"`
	}
	if err := c.CallInto(ctx, "session.list", nil, &out); err != nil {
		return nil, err
	}
	return out.Sessions, nil
}

// View reads one session's windows, layouts and blocks.
func (c *Client) View(ctx context.Context, session string) (*View, error) {
	var view View
	if err := c.CallInto(ctx, "session.view", map[string]any{"session_id": session}, &view); err != nil {
		return nil, err
	}
	return &view, nil
}

// Blocks lists every block in a session, including the ones no window holds.
func (c *Client) Blocks(ctx context.Context, session string) ([]ListedBlock, error) {
	var out struct {
		Blocks []ListedBlock `json:"blocks"`
	}
	if err := c.CallInto(ctx, "session.list_blocks", map[string]any{"session_id": session}, &out); err != nil {
		return nil, err
	}
	return out.Blocks, nil
}

// Attach subscribes this connection to one session: its events arrive, and
// its blocks can be opened as data connections. It returns the session's view
// as it stands now, which the server wraps in the reply.
func (c *Client) Attach(ctx context.Context, session string) (*View, error) {
	var out struct {
		ClientID string `json:"client_id"`
		View     View   `json:"view"`
	}
	if err := c.CallInto(ctx, "session.attach", map[string]any{"session_id": session}, &out); err != nil {
		return nil, err
	}
	return &out.View, nil
}

// BlockEvent is one event a session sent: the session it came from, and the
// event inside.
type blockEvent struct {
	SessionID string          `json:"session_id"`
	Event     json.RawMessage `json:"event"`
}

// Event is the outer shape of every event this package reads: its name, and
// its fields.
type Event struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// DecodeEvent reads an event message's payload. A session's events arrive
// inside a session_event, which this unwraps, so a caller sees the session
// it came from and the event itself.
func DecodeEvent(payload json.RawMessage) (session string, ev Event, ok bool) {
	var outer struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(payload, &outer); err != nil {
		return "", Event{}, false
	}
	if outer.Type == "session_event" {
		var in blockEvent
		if err := json.Unmarshal(outer.Payload, &in); err != nil {
			return "", Event{}, false
		}
		var inner Event
		if err := json.Unmarshal(in.Event, &inner); err != nil {
			return "", Event{}, false
		}
		return in.SessionID, inner, true
	}
	// A server event is already the event itself: its type names it, and its
	// payload holds its fields.
	if outer.Type == "" {
		return "", Event{}, false
	}
	return "", Event{Type: outer.Type, Payload: outer.Payload}, true
}

// Changed is a session_view_changed event: only the new revision, which says
// whether the view a caller holds is behind.
type Changed struct {
	Revision uint64 `json:"revision"`
}
