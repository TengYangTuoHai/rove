package rex

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestSplitAndFocus checks the mutation path a window needs: split a block,
// and give the new one focus. Both change what session.view reports.
func TestSplitAndFocus(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	before, err := c.View(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	made, err := c.Split(ctx, session, block, "horizontal", "after", 0.5, BlockNode(FlavorShell))
	if err != nil {
		t.Fatal(err)
	}
	if len(made.BlockIDs) != 1 {
		t.Fatalf("split made %d blocks, want 1", len(made.BlockIDs))
	}
	newness := made.BlockIDs[0]
	if err := c.Focus(ctx, session, newness); err != nil {
		t.Fatal(err)
	}
	after, err := c.View(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision <= before.Revision {
		t.Errorf("revision %d did not grow past %d", after.Revision, before.Revision)
	}
	// The new block sits beside the old one in the tiled layer's layout.
	var found bool
	for _, w := range after.Windows {
		if w.Focused != newness {
			continue
		}
		found = true
		for _, layer := range w.Layers {
			if layer.Tiled() && layer.Layout != nil {
				if layer.Layout.Split == nil {
					t.Errorf("the layer has no split after session.new_split")
				}
			}
		}
	}
	if !found {
		t.Fatalf("the new block %s has no focus", newness)
	}
	// A window holding two blocks reports both.
	blocks, err := c.Blocks(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) < 2 {
		t.Errorf("%d blocks after a split, want 2", len(blocks))
	}
}

// TestTypedKeysReachTheProgram checks that what is typed arrives as bytes in
// the terminal, by running a command and reading its output back.
func TestTypedKeysReachTheProgram(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	marker := "sent-" + strings.Repeat("x", 8)
	if err := c.Type(ctx, session, block, "echo "+marker+"\r"); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Content string `json:"content"`
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if err := c.CallInto(ctx, "com.superlogical.terminal.format", map[string]any{
			"session_id": session, "block_id": block,
		}, &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.Content, marker) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("the program never printed %q; the screen read %q", marker, out.Content)
}

// TestLabelAndDestroy checks the two ends of a session's life: renaming it, and
// ending it.
func TestLabelAndDestroy(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var made Created
	if err := c.CallInto(ctx, "session.create", map[string]any{"label": "rove-gone"}, &made); err != nil {
		t.Fatal(err)
	}
	id := made.ID
	if !strings.HasPrefix(id, "session:") {
		t.Fatalf("session.create answered %q", id)
	}
	sessions, err := c.SessionList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, s := range sessions {
		if s.ID == id {
			listed = true
			if s.Label != "rove-gone" {
				t.Errorf("label %q, want rove-gone", s.Label)
			}
		}
	}
	if !listed {
		t.Fatalf("the new session is not in the list: %+v", sessions)
	}
	// A connection must attach to a session before any call that names it in
	// session_id, which is every call below.
	if _, err := c.Attach(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLabel(ctx, id, "rove-renamed"); err != nil {
		t.Fatal(err)
	}
	sessions, err = c.SessionList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	renamed := false
	for _, s := range sessions {
		if s.ID == id && s.Label == "rove-renamed" {
			renamed = true
		}
	}
	if !renamed {
		t.Errorf("session %s was not renamed", id)
	}
	if err := c.Destroy(ctx, id); err != nil {
		t.Fatal(err)
	}
	sessions, err = c.SessionList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sessions {
		if s.ID == id {
			t.Fatalf("session %s is still there after session.destroy", id)
		}
	}
}

// TestShellNodeCarriesCwd checks the block layout JSON: a shell created in a
// folder sends the shell flavor's cwd option, and one without a folder sends
// no options at all.
func TestShellNodeCarriesCwd(t *testing.T) {
	data, err := json.Marshal(ShellNode("/tmp/work"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Block struct {
			Flavor  string         `json:"flavor"`
			Options map[string]any `json:"options"`
		} `json:"block"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Block.Flavor != FlavorShell || doc.Block.Options["cwd"] != "/tmp/work" {
		t.Fatalf("layout = %s", data)
	}
	plain, err := json.Marshal(BlockNode(FlavorShell))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "options") {
		t.Fatalf("empty shell node has options: %s", plain)
	}
}
