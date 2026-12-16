package ui

import "github.com/egoist/mygo/plugins/terminal"

// pointerShapeReset clears a program's OSC 22 pointer shape, back to the
// terminal's own cursor. A pane shows a terminal the core keeps, so a program
// that asks for "wait" or "progress" and exits before resetting it leaves
// that shape behind unless Rove clears it when the shell returns.
const pointerShapeReset = "\x1b]22;\x1b\\"

// terminalAtPrompt reports whether a terminal's shell owns its foreground
// again, or the terminal has finished: the moments a program's left-over
// pointer shape must not stay.
func (a *App) terminalAtPrompt(addr string) bool {
	if a.S == nil || addr == "" {
		return false
	}
	record := a.S.Terminal(addr)
	if record == nil {
		return false
	}
	return record.State == "finished" || record.ShellInFront()
}

// resetPointerShapeAtPrompt feeds the OSC 22 reset into the view once the
// terminal returns to its shell, so a shape the previous program asked for
// does not linger over the prompt.
func (a *App) resetPointerShapeAtPrompt(term *terminal.Terminal, addr string, atPrompt *bool) {
	if term == nil {
		return
	}
	now := a.terminalAtPrompt(addr)
	if now && !*atPrompt {
		term.Feed([]byte(pointerShapeReset))
	}
	*atPrompt = now
}

// resetPeekPointerShape clears the same OSC 22 shape in a peeked terminal.
func (a *App) resetPeekPointerShape(addr string, term *terminal.Terminal) {
	if term == nil {
		return
	}
	now := a.terminalAtPrompt(addr)
	a.mu.Lock()
	was := a.peek.atPrompt
	if a.peek.addr == addr && a.peek.term == term {
		a.peek.atPrompt = now
	}
	a.mu.Unlock()
	if now && !was {
		term.Feed([]byte(pointerShapeReset))
	}
}
