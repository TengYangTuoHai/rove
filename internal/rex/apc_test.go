package rex

import (
	"strings"
	"testing"
)

// TestAPCReaderSeparates checks the split between what a program wrote and the
// messages Rex placed in the stream.
func TestAPCReaderSeparates(t *testing.T) {
	const nonce = 12345
	msg := "\x1b_rex1;12345;{\"type\":\"resize\",\"cols\":120,\"rows\":40}\x1b\\"
	cases := []struct {
		name     string
		stream   string
		wantPass string
		wantMsg  int
	}{
		{"a message alone", msg, "", 1},
		{"text around a message", "ab" + msg + "cd", "abcd", 1},
		{"two messages", msg + "x" + msg, "x", 2},
		{"no message", "plain text", "plain text", 0},
		{
			name:     "a program's look-alike stays on the screen",
			stream:   "\x1b_rex1;999;{\"type\":\"resize\"}\x1b\\",
			wantPass: "\x1b_rex1;999;{\"type\":\"resize\"}\x1b\\",
			wantMsg:  0,
		},
		{
			name:     "an unrelated APC is passed through",
			stream:   "\x1b_kitty-ish payload\x1b\\",
			wantPass: "\x1b_kitty-ish payload\x1b\\",
			wantMsg:  0,
		},
		{
			name:     "an ESC that is not an APC keeps its bytes",
			stream:   "a\x1b[1mb",
			wantPass: "a\x1b[1mb",
			wantMsg:  0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newAPCReader(nonce)
			pass, msgs := r.feed([]byte(tc.stream))
			if string(pass) != tc.wantPass {
				t.Errorf("passed %q, want %q", pass, tc.wantPass)
			}
			if len(msgs) != tc.wantMsg {
				t.Errorf("%d messages, want %d", len(msgs), tc.wantMsg)
			}
		})
	}
}

// TestAPCReaderAcrossChunks checks that a message split between two reads
// comes out whole, which is what a stream of 64 KiB pieces does routinely.
func TestAPCReaderAcrossChunks(t *testing.T) {
	const stream = "before\x1b_rex1;7;{\"type\":\"theme\",\"background\":\"#000000\"}\x1b\\after"
	r := newAPCReader(7)
	var pass []byte
	var msgs []ControlMessage
	// Feed one byte at a time, the worst case.
	for i := 0; i < len(stream); i++ {
		p, m := r.feed([]byte{stream[i]})
		pass = append(pass, p...)
		msgs = append(msgs, m...)
	}
	if string(pass) != "beforeafter" {
		t.Errorf("passed %q", pass)
	}
	if len(msgs) != 1 {
		t.Fatalf("%d messages", len(msgs))
	}
	th, ok := themeOf(msgs[0])
	if !ok {
		t.Fatalf("not a theme: %+v", msgs[0])
	}
	if th.Background != "#000000" {
		t.Errorf("background %q", th.Background)
	}
}

// TestAPCReaderUnclosed checks that an APC a program opens and never closes
// does not swallow the rest of the stream.
func TestAPCReaderUnclosed(t *testing.T) {
	r := newAPCReader(1)
	big := strings.Repeat("x", apcLimit+50)
	pass, _ := r.feed([]byte("\x1b_" + big))
	if len(pass) == 0 {
		t.Fatal("the reader held everything")
	}
	// What it hands on must be the program's own bytes, introducer included.
	if !strings.Contains(string(pass), "xxxx") {
		t.Error("the program's bytes were lost")
	}
}

// TestMessageReaders checks the three message kinds the stream carries.
func TestMessageReaders(t *testing.T) {
	resize := ControlMessage{Type: "resize", JSON: []byte(`{"cols":80,"rows":24,"cell_width_px":8,"cell_height_px":16,"owner":"client:1"}`)}
	r, ok := resizeOf(resize)
	if !ok || r.Cols != 80 || r.Rows != 24 || r.CellW != 8 || r.CellH != 16 {
		t.Fatalf("resize %+v ok=%v", r, ok)
	}
	if r.Owner == nil || *r.Owner != "client:1" {
		t.Errorf("owner %v", r.Owner)
	}
	if _, ok := themeOf(resize); ok {
		t.Error("a resize was read as a theme")
	}
	exit := ControlMessage{Type: "child_exited", JSON: []byte(`{"exit_code":3}`)}
	e, ok := childExitedOf(exit)
	if !ok || e.ExitCode == nil || *e.ExitCode != 3 {
		t.Fatalf("child_exited %+v ok=%v", e, ok)
	}
	if _, ok := childExitedOf(resize); ok {
		t.Error("a resize was read as an exit")
	}
}
