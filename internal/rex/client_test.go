package rex

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// live connects to the server running on this machine, and skips the test
// when there is none: the protocol tests below run anywhere, but only a real
// server can say the shapes below are what it really sends.
func live(t *testing.T) *Client {
	t.Helper()
	if testing.Short() {
		t.Skip("needs a running Rex server")
	}
	endpoint, err := DefaultEndpoint()
	if err != nil {
		t.Skip("no Rex server on this machine:", err)
	}
	if _, err := os.Stat(endpoint); err != nil {
		t.Skip("no Rex server on this machine:", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c, err := Connect(ctx, Config{Endpoint: endpoint, Client: ClientInfo{
		Kind: "agent", Platform: "macos", Name: "rove-test", Version: "0.0.0",
	}})
	if err != nil {
		t.Skip("cannot reach the Rex server:", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestConnectHello(t *testing.T) {
	c := live(t)
	if c.Hello.Protocol != Protocol {
		t.Fatalf("protocol %q, want %q", c.Hello.Protocol, Protocol)
	}
	// A server older than this package names an older revision, which it
	// translates to and from.
	if c.Hello.APIRevision < 0 {
		t.Fatalf("api revision %d", c.Hello.APIRevision)
	}
	if c.Hello.Client == nil || c.Hello.Client.ID == "" {
		t.Fatalf("no client id in the welcome: %+v", c.Hello.Client)
	}
	if !strings.HasPrefix(c.Hello.Client.ID, "client:") {
		t.Fatalf("client id %q does not start with client:", c.Hello.Client.ID)
	}
}

func TestSessionList(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sessions, err := c.SessionList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sessions {
		if !strings.HasPrefix(s.ID, "session:") {
			t.Errorf("session id %q does not start with session:", s.ID)
		}
		if s.Label == "" {
			t.Errorf("session %s has no label", s.ID)
		}
	}
}

func TestViewMatchesBlocks(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sessions, err := c.SessionList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) == 0 {
		t.Skip("the server has no sessions")
	}
	session := sessions[0].ID
	// A connection must attach before it can read a session's view.
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	view, err := c.View(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	if view.SessionID != session {
		t.Fatalf("view is for %q, want %q", view.SessionID, session)
	}
	// Every block the view places must also come back from list_blocks,
	// which lists the detached ones as well.
	blocks, err := c.Blocks(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]ListedBlock{}
	for _, b := range blocks {
		listed[b.ID] = b
	}
	placed := 0
	for _, w := range view.Windows {
		for _, layer := range w.Layers {
			if layer.Layout == nil && len(layer.Blocks) > 0 {
				t.Errorf("layer %s holds blocks but no layout", layer.ID)
			}
			for _, b := range layer.Blocks {
				placed++
				if _, ok := listed[b.ID]; !ok {
					t.Errorf("block %s is in the view but not in list_blocks", b.ID)
				}
			}
			checkLayout(t, layer, layer.Layout, [4]float64{0, 0, 1, 1})
		}
	}
	if placed == 0 {
		t.Skip("the session has no placed blocks")
	}
	if view.Revision == 0 {
		t.Logf("revision is 0: the session has not changed since it was created")
	}
}

// checkLayout checks the tree the server sent: every node has either a block
// or a split, a split's halves sit inside it, and their rects match the ratio.
func checkLayout(t *testing.T, layer Layer, node *Layout, within [4]float64) {
	t.Helper()
	if node == nil {
		return
	}
	rect := node.Rect
	for i, v := range []float64{rect[2], rect[3]} {
		if v <= 0 {
			t.Errorf("layer %s: rect %v has no %s", layer.ID, rect, []string{"width", "height"}[i])
		}
	}
	if node.Block != "" && node.Split != nil {
		t.Errorf("layer %s: node has both a block and a split", layer.ID)
	}
	if node.Block == "" && node.Split == nil {
		t.Errorf("layer %s: node has neither a block nor a split", layer.ID)
	}
	if node.Split == nil {
		return
	}
	s := node.Split
	if s.Direction != "horizontal" && s.Direction != "vertical" {
		t.Errorf("layer %s: split direction %q", layer.ID, s.Direction)
	}
	if s.Ratio <= 0 || s.Ratio >= 1 {
		t.Errorf("layer %s: split ratio %v is not between 0 and 1", layer.ID, s.Ratio)
	}
	if s.Before == nil || s.After == nil {
		t.Fatalf("layer %s: split %s is missing a half", layer.ID, s.ID)
	}
	// The halves' sizes follow the ratio, which is what a front-end lays out
	// from when it draws the split itself.
	const slack = 0.001
	if s.Direction == "horizontal" {
		if got, want := s.Before.Rect[2], rect[2]*s.Ratio; abs(got-want) > slack*max(1, want) {
			t.Errorf("layer %s: before width %v, want %v", layer.ID, got, want)
		}
		if got, want := s.Before.Rect[2]+s.After.Rect[2], rect[2]; abs(got-want) > slack {
			t.Errorf("layer %s: halves span %v, want %v", layer.ID, got, want)
		}
	} else {
		if got, want := s.Before.Rect[3], rect[3]*s.Ratio; abs(got-want) > slack*max(1, want) {
			t.Errorf("layer %s: before height %v, want %v", layer.ID, got, want)
		}
		if got, want := s.Before.Rect[3]+s.After.Rect[3], rect[3]; abs(got-want) > slack {
			t.Errorf("layer %s: halves span %v, want %v", layer.ID, got, want)
		}
	}
	checkLayout(t, layer, s.Before, rect)
	checkLayout(t, layer, s.After, rect)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestDecodeEvent(t *testing.T) {
	// The shapes below are the ones the server's own page documents, so this
	// test says the decoder reads them, without a server.
	cases := []struct {
		name    string
		payload string
		session string
		typ     string
		ok      bool
	}{
		{
			name:    "a session's event is unwrapped",
			payload: `{"type":"session_event","payload":{"session_id":"session:1","event":{"type":"block_created","payload":{"block_id":"block:1"}}}}`,
			session: "session:1",
			typ:     "block_created",
			ok:      true,
		},
		{
			name:    "a server event has no session",
			payload: `{"type":"session_created","payload":{"session":{"session_id":"session:1","label":"work"}}}`,
			typ:     "session_created",
			ok:      true,
		},
		{
			name:    "a type this package does not know still decodes",
			payload: `{"type":"something_new","payload":{}}`,
			typ:     "something_new",
			ok:      true,
		},
		{
			name:    "a broken message is skipped",
			payload: `not json`,
			ok:      false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session, ev, ok := DecodeEvent(json.RawMessage(tc.payload))
			if ok != tc.ok {
				t.Fatalf("ok %v, want %v", ok, tc.ok)
			}
			if !ok {
				return
			}
			if session != tc.session {
				t.Errorf("session %q, want %q", session, tc.session)
			}
			if ev.Type != tc.typ {
				t.Errorf("type %q, want %q", ev.Type, tc.typ)
			}
		})
	}
}

func TestCorruptEventDoesNotStopTheLoop(t *testing.T) {
	// The read loop skips what it cannot parse, so a newer server's message
	// cannot take the connection down. This test holds the skip's contract
	// without a server: DecodeEvent reports failure rather than panicking.
	if _, _, ok := DecodeEvent(json.RawMessage(`[]`)); ok {
		t.Fatal("an array decoded as an event")
	}
}
