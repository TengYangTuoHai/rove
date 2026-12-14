package rex

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestDetailReadsTheServer checks the three calls that describe one block: its
// title, the folder a program reported, and what it says it is doing.
func TestDetailReadsTheServer(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	// A program sets its own title and reports its folder through OSC 7, which
	// a shell integration does. Set both from the shell, then read them back.
	err := c.CallInto(ctx, "com.superlogical.terminal.write", map[string]any{
		"session_id": session, "block_id": block,
		"args": map[string]any{"data": "printf '\\033]2;rove-title\\007'; cd /tmp; printf '\\033]7;file://localhost/tmp\\007'\r"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var title, pwd string
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		title, _ = c.Title(ctx, session, block)
		pwd, _ = c.Pwd(ctx, session, block)
		if title == "rove-title" && pwd != "" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if title != "rove-title" {
		t.Errorf("title %q, want rove-title", title)
	}
	if pwd == "" {
		t.Fatal("no folder was reported")
	}
	if got := pathOf(pwd); !strings.HasSuffix(got, "/tmp") {
		t.Errorf("pathOf(%q) = %q, want it to end in /tmp", pwd, got)
	}
	// A program that reports nothing has no records, which is not an error.
	records, err := c.ProgramStatus(ctx, session, block)
	if err != nil {
		t.Fatal(err)
	}
	if RootRecord(records) != nil && records[0].State == "" {
		t.Errorf("the root record has no state: %+v", records[0])
	}
}

// TestPathOf checks the folder a terminal reports, both ways it writes one.
func TestPathOf(t *testing.T) {
	cases := map[string]string{
		"file://localhost/tmp":  "/tmp",
		"file:///Users/me/proj": "/Users/me/proj",
		"file:///tmp/a%20b":     "/tmp/a b",
		"/plain/path":           "/plain/path",
		"":                      "",
	}
	for in, want := range cases {
		if got := pathOf(in); got != want {
			t.Errorf("pathOf(%q) = %q, want %q", in, got, want)
		}
	}
}
