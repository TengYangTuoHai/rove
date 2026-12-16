package ui

import (
	"sync"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// pointerShapeBackend is a backend with just the terminal records the
// pointer-shape reset reads.
type pointerShapeBackend struct {
	Backend
	mu   sync.Mutex
	term *herdr.Terminal
}

func (b *pointerShapeBackend) Terminal(string) *herdr.Terminal {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.term == nil {
		return nil
	}
	cp := *b.term
	return &cp
}

func (b *pointerShapeBackend) Places() []*herdr.Space { return nil }

func (b *pointerShapeBackend) set(term *herdr.Terminal) {
	b.mu.Lock()
	b.term = term
	b.mu.Unlock()
}

func liveTerminal(pid int, fg *herdr.Foreground) *herdr.Terminal {
	return &herdr.Terminal{Address: "t1", State: "live", Pid: &pid, Foreground: fg}
}

// TestPointerShapeClearsWhenProgramExits starts with a program asking for the
// wait pointer through OSC 22. Once its shell owns the terminal again, the
// view must clear that shape; while the program still owns it, it stays.
func TestPointerShapeClearsWhenProgramExits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after *herdr.Terminal
	}{
		{"shell prompt", liveTerminal(7, &herdr.Foreground{Pid: 7, Name: "zsh", Argv: []string{"/bin/zsh", "-l"}})},
		{"finished terminal", &herdr.Terminal{Address: "t1", State: "finished"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			RegisterFonts()
			backend := &pointerShapeBackend{}
			backend.set(liveTerminal(7, &herdr.Foreground{Pid: 8, Name: "claude", Argv: []string{"claude"}}))
			app := NewApp(nil, ThemeByName("graphite"))
			app.S = backend
			conn := newPeekConn()
			opts := app.currentTerminalOptions()
			opts.Conn, opts.Theme = conn, terminalTheme(app.T)
			term, err := terminal.New(opts)
			if err != nil {
				t.Fatal(err)
			}
			defer term.Close()
			app.terms["p1|t1"] = &paneTerm{key: "p1|t1", pane: "p1", addr: "t1", term: term}
			app.W, app.H = 600, 300
			tt := myui.NewTester(func(c *myui.Context) {
				app.terminalView(c, herdr.PaneInfo{Pane: "p1", Terminal: "t1", Focused: true})
			}, 600, 300)
			tt.Frame()
			tt.Move(300, 150)
			tt.Frame()
			term.Feed([]byte("\x1b]22;wait\x07"))
			tt.Move(310, 150)
			tt.Frame()
			if got := tt.Cursor(); got != myui.CursorWait {
				t.Fatalf("cursor after OSC 22 wait = %v, want wait", got)
			}
			backend.set(liveTerminal(7, &herdr.Foreground{Pid: 8, Name: "claude", Argv: []string{"claude"}}))
			tt.Move(320, 150)
			tt.Frame()
			if got := tt.Cursor(); got != myui.CursorWait {
				t.Fatalf("cursor while the program still runs = %v, want wait", got)
			}
			backend.set(tc.after)
			tt.Move(330, 150)
			tt.Frame()
			if got := tt.Cursor(); got != myui.CursorText {
				t.Fatalf("cursor after the program ended = %v, want text", got)
			}
		})
	}
}
