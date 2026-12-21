package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// ownSession makes a session with one shell for one test, and destroys it
// afterwards. It returns the session and its only block.
func ownSession(t *testing.T, c *Client) (session, block string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var made struct {
		ID     string `json:"session_id"`
		Blocks []struct {
			BlockIDs []string `json:"block_ids"`
		} `json:"initial_windows"`
	}
	err := c.CallInto(ctx, "session.create", map[string]any{
		"label": "rove-test",
		"initial_windows": []any{
			map[string]any{
				"layout": map[string]any{
					"block": map[string]any{"flavor": "com.superlogical.terminal.shell"},
				},
			},
		},
	}, &made)
	if err != nil {
		t.Fatal(err)
	}
	if made.ID == "" || len(made.Blocks) == 0 || len(made.Blocks[0].BlockIDs) == 0 {
		t.Fatalf("session.create made no block: %+v", made)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _, _ = c.Call(ctx, "session.destroy", map[string]any{"session_id": made.ID})
	})
	return made.ID, made.Blocks[0].BlockIDs[0]
}

// TestDataStreamReadsOutput is the end-to-end test: a shell of its own, a data
// connection to it, a command typed through the control connection, and the
// command's output read from the stream.
func TestDataStreamReadsOutput(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	data, err := c.OpenData(ctx, session, block)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = data.Close() }()
	if data.Nonce == 0 {
		t.Fatal("the welcome carried no channel nonce")
	}

	// The stream opens with a snapshot of the terminal, then everything the
	// program writes.
	first, err := data.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 {
		t.Fatal("the stream opened with no snapshot")
	}

	marker := fmt.Sprintf("rove-%d", time.Now().UnixNano())
	typed := fmt.Sprintf("echo %s\r", marker)
	err = c.CallInto(ctx, "com.superlogical.terminal.write", map[string]any{
		"session_id": session, "block_id": block,
		"args": map[string]any{"data": typed},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Read until the marker shows up, which is the program's output arriving
	// through the data connection rather than through a polled snapshot.
	var got bytes.Buffer
	got.Write(first)
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(got.String(), marker) {
			break
		}
		readCtx, cancelRead := context.WithTimeout(ctx, 5*time.Second)
		chunk, err := data.Read(readCtx)
		cancelRead()
		if err != nil {
			t.Fatalf("after %d bytes: %v", got.Len(), err)
		}
		got.Write(chunk)
	}
	if !strings.Contains(got.String(), marker) {
		t.Fatalf("the marker never arrived; read %d bytes", got.Len())
	}
	if data.Received() == uint64(len(first)) {
		t.Errorf("Received() %d did not grow", data.Received())
	}
}

// TestFormatReadsScreen checks the other way to read a terminal: the screen as
// plain text, which needs no data connection.
func TestFormatReadsScreen(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	marker := fmt.Sprintf("screen-%d", time.Now().UnixNano())
	err := c.CallInto(ctx, "com.superlogical.terminal.write", map[string]any{
		"session_id": session, "block_id": block,
		"args": map[string]any{"data": "echo " + marker + "\r"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Content string `json:"content"`
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		err = c.CallInto(ctx, "com.superlogical.terminal.format", map[string]any{
			"session_id": session, "block_id": block,
		}, &out)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.Content, marker) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("the screen never showed the marker; it read %q", out.Content)
}

// TestEventsArrive checks that a session's events reach OnEvent, and that a
// change to the view arrives as a revision a client can compare.
func TestEventsArrive(t *testing.T) {
	c := live(t)
	events := make(chan Event, 64)
	c.SetHandlers(func(payload json.RawMessage) {
		_, ev, ok := DecodeEvent(payload)
		if !ok {
			return
		}
		select {
		case events <- ev:
		default:
		}
	}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	view, err := c.Attach(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	// Renaming the session changes the view, so the server must say so.
	err = c.CallInto(ctx, "session.set_label", map[string]any{
		"session_id": session, "label": "rove-test-renamed",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sawChange := false
	timeout := time.After(30 * time.Second)
	for !sawChange {
		select {
		case ev := <-events:
			if ev.Type != "session_view_changed" {
				continue
			}
			var changed Changed
			if err := json.Unmarshal(ev.Payload, &changed); err != nil {
				t.Fatal(err)
			}
			if changed.Revision > view.Revision {
				sawChange = true
			}
		case <-timeout:
			t.Fatal("no session_view_changed arrived")
		}
	}
	// The block the session was made with is still there, and still a
	// terminal.
	blocks, err := c.Blocks(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range blocks {
		if b.ID == block {
			found = true
			if b.Creator != "com.superlogical.terminal" {
				t.Errorf("block %s has creator %q", b.ID, b.Creator)
			}
		}
	}
	if !found {
		t.Fatalf("block %s is gone from the session", block)
	}
}
