package rex

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// stripEscapes drops escape sequences, leaving the text a person would read.
func stripEscapes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		// Skip the sequence: CSI ends on a letter, OSC on BEL or ESC \.
		if i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < '@' || s[i] > '~') {
				i++
			}
			continue
		}
		i++
	}
	return b.String()
}

// TestBackendAttachPath is the path the window takes to show a terminal:
// Places, then Active, then FocusedPane, then Attach. A failure here is a pane
// that draws nothing.
func TestBackendAttachPath(t *testing.T) {
	b, err := Open()
	if err != nil {
		t.Skip("no Rex server:", err)
	}
	defer b.Close()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && b.FocusedPane().Terminal == "" {
		time.Sleep(200 * time.Millisecond)
	}
	pane := b.FocusedPane()
	if pane.Terminal == "" {
		t.Skip("the server has no focused terminal")
	}
	t.Logf("pane %s terminal %s", pane.Pane, pane.Terminal)
	fg := ui.Color{R: 220, G: 220, B: 220}
	bg := ui.Color{R: 20, G: 20, B: 20}
	cur := ui.Color{R: 255, G: 255, B: 255}
	view, err := b.Attach(pane.Terminal, 100, 30, fg, bg, cur, 8, 16)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	defer view.Close()
	// The screen stands in for the snapshot this app cannot decode, so a view
	// must end up with text a person can see, not only the clear sequence.
	var got strings.Builder
	buf := make([]byte, 8192)
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		read := make(chan int, 1)
		go func() {
			n, _ := view.Read(buf)
			read <- n
		}()
		select {
		case n := <-read:
			if n == 0 {
				t.Fatal("the view ended")
			}
			got.Write(buf[:n])
		case <-time.After(5 * time.Second):
			t.Fatal("the view read nothing in 5s")
		}
		// Text with something in it, not only escape sequences.
		if strings.TrimSpace(stripEscapes(got.String())) != "" {
			break
		}
	}
	text := stripEscapes(got.String())
	if strings.TrimSpace(text) == "" {
		t.Fatalf("the view got no text, only %d bytes of escapes", got.Len())
	}
	t.Logf("the view shows %d bytes of text", len(strings.TrimSpace(text)))
	_ = context.Background()
}
