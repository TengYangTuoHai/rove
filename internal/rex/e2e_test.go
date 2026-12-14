package rex

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestStreamCarriesControlMessages is the end-to-end check of the APC split: a
// real terminal's stream starts with a snapshot, and the grid the server set
// comes out of a Rex message, not out of the program's bytes.
func TestStreamCarriesControlMessages(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	if err := c.Own(ctx, session, block); err != nil {
		t.Fatal(err)
	}
	if err := c.ResizePixels(ctx, session, block, 100, 30, 8, 16); err != nil {
		t.Fatal(err)
	}
	data, err := c.OpenData(ctx, session, block)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()

	// Read until a resize message arrives, which the server sends right after
	// the snapshot and again whenever the size changes.
	apc := newAPCReader(data.Nonce)
	var passed strings.Builder
	deadline := time.Now().Add(30 * time.Second)
	var grid Resize
	found := false
	for time.Now().Before(deadline) && !found {
		readCtx, cancelRead := context.WithTimeout(ctx, 5*time.Second)
		chunk, err := data.Read(readCtx)
		cancelRead()
		if err != nil {
			t.Fatalf("after %d bytes: %v", passed.Len(), err)
		}
		pass, messages := apc.feed(chunk)
		passed.Write(pass)
		for _, m := range messages {
			if r, ok := resizeOf(m); ok {
				grid, found = r, true
			}
		}
	}
	if !found {
		t.Fatalf("no resize message in %d bytes of stream", passed.Len())
	}
	if grid.Cols != 100 || grid.Rows != 30 {
		t.Errorf("the server reported %dx%d, want 100x30", grid.Cols, grid.Rows)
	}
	// Nothing of Rex's own messages may reach the screen.
	if strings.Contains(passed.String(), "rex1;") {
		t.Error("a Rex message was passed to the terminal")
	}
	// The program's own output still comes through.
	marker := "after-apc-" + strings.Repeat("y", 6)
	if err := c.Type(ctx, session, block, "echo "+marker+"\r"); err != nil {
		t.Fatal(err)
	}
	for time.Now().Before(deadline) {
		if strings.Contains(passed.String(), marker) {
			return
		}
		readCtx, cancelRead := context.WithTimeout(ctx, 5*time.Second)
		chunk, err := data.Read(readCtx)
		cancelRead()
		if err != nil {
			t.Fatalf("waiting for the marker: %v", err)
		}
		pass, _ := apc.feed(chunk)
		passed.Write(pass)
	}
	t.Fatalf("the program's output never arrived; %d bytes read", passed.Len())
}
