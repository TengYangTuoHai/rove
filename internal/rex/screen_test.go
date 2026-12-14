package rex

import (
	"strings"
	"testing"
)

// TestScreenAsVT checks the stand-in for a snapshot: the screen's text turned
// into what a terminal draws.
func TestScreenAsVT(t *testing.T) {
	got := string(screenAsVT("one\ntwo\n"))
	if !strings.HasPrefix(got, "\x1b[H\x1b[2J") {
		t.Errorf("does not clear first: %q", got)
	}
	if !strings.Contains(got, "one\r\ntwo") {
		t.Errorf("lines are not laid out: %q", got)
	}
	if strings.HasSuffix(got, "\r\n") {
		t.Errorf("leaves a trailing line: %q", got)
	}
}

// TestSnapshotIsDropped checks that the opening snapshot's message is dropped,
// that the screen is asked for in its place, and that everything after it is
// passed through as the program wrote it.
func TestSnapshotIsDropped(t *testing.T) {
	tgt := &target{done: make(chan struct{})}
	snap := append([]byte("GHOSTSNP\x01\x00"), make([]byte, 64)...)
	if got := tgt.snapshot(snap); got != nil {
		t.Errorf("the snapshot was passed to the screen: %d bytes", len(got))
	}
	// Everything after the snapshot is the program's output, untouched: a
	// stream carries the snapshot in one message, so nothing of it remains.
	for _, after := range []string{"Last login: Mon Dec 14", "\x1b[1m\x1b[32m  .KMMMMM"} {
		if got := tgt.snapshot([]byte(after)); string(got) != after {
			t.Errorf("output after the snapshot came out as %q", got)
		}
	}
	// A stream that opens without a snapshot is left alone from the first byte.
	fresh := &target{done: make(chan struct{})}
	plain := []byte("no snapshot here")
	if got := fresh.snapshot(plain); string(got) != string(plain) {
		t.Errorf("a stream with no snapshot was changed: %q", got)
	}
}
