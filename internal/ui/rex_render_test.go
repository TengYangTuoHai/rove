package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"rove/internal/rex"
)

// TestRexViewReachesTheScreen checks the whole path a Rex pane takes: the
// backend's view feeds a terminal, and the terminal's snapshot has text in it.
// It is the check that catches a stream that arrives but draws nothing.
func TestRexViewReachesTheScreen(t *testing.T) {
	if testing.Short() {
		t.Skip("needs a running Rex server")
	}
	backend, err := rex.Open()
	if err != nil {
		t.Skip("no Rex server:", err)
	}
	defer backend.Close()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && backend.FocusedPane().Terminal == "" {
		time.Sleep(200 * time.Millisecond)
	}
	pane := backend.FocusedPane()
	if pane.Terminal == "" {
		t.Skip("the server has no focused terminal")
	}
	theme := ThemeByName("graphite")
	app := NewApp(nil, theme)
	conn := newPeekConnection(func(cols, rows, cellW, cellH int) (peekStream, error) {
		return backend.Attach(pane.Terminal, cols, rows, theme.TerminalForeground, theme.Background, theme.Cursor, cellW, cellH)
	})
	opts := app.currentTerminalOptions()
	opts.Conn, opts.Theme = conn, terminalTheme(theme)
	opts.NoExitMessage = true
	t.Logf("font %+v size %v contrast %v", opts.Font.Family, opts.Font.Size, opts.MinimumContrast)
	term, err := terminal.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	// The window's own terminal options must not defeat the stream: this is
	// the check that a Rex pane draws with the options the app really uses.
	// A view is what sizes the terminal, so one is made here as the window
	// would make it.
	tester := ui.NewTester(func(c *ui.Context) {
		terminal.View(c, term).Fill()
	}, 800, 600)
	tester.Frame()
	for i := 0; i < 60; i++ {
		time.Sleep(200 * time.Millisecond)
		snap := term.Snapshot()
		if hasText(snap) {
			t.Logf("the terminal shows text after %d ms", (i+1)*200)
			return
		}
	}
	t.Fatal("the terminal never showed any text")
}

// hasText reports whether a snapshot has a line with text on it, ignoring the
// escape sequences that carry styles and cursor moves.
func hasText(snap []byte) bool {
	run := 0
	for i := 0; i < len(snap); i++ {
		c := snap[i]
		if c == 0x1b {
			// Skip a CSI, OSC or APC sequence.
			if i+1 < len(snap) {
				switch snap[i+1] {
				case '[':
					i += 2
					for i < len(snap) && (snap[i] < '@' || snap[i] > '~') {
						i++
					}
				case ']', '_':
					end := snap[i+1]
					i += 2
					for i < len(snap) {
						if snap[i] == 0x07 || (snap[i] == 0x1b && i+1 < len(snap) && snap[i+1] == '\\') || (end == '_' && snap[i] == 0x1b) {
							break
						}
						i++
					}
				default:
					i++
				}
			}
			run = 0
			continue
		}
		if c >= 0x20 && c < 0x7f {
			run++
			if run >= 4 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}
