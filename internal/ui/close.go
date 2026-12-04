package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

type closeState struct {
	kind  string
	names []string
	run   func()
}

// requestClose keeps the original target while the person decides, even if
// another window changes the active tab in the shared document meanwhile.
func (a *App) requestClose(command, target string) {
	if a.closeAsk {
		return
	}
	spaces := a.S.Places()
	for _, sp := range spaces {
		for _, tab := range sp.Tabs {
			tab.Root = a.S.Tree(tab.ID)
		}
	}
	st := closeState{
		kind:  strings.TrimSuffix(command, ".close"),
		names: closeWarnings(command, target, spaces, a.S.Terminal),
		run:   func() { a.closeTarget(command, target) },
	}
	if len(st.names) == 0 {
		st.run()
		return
	}
	a.CloseOverlay()
	a.closing = st
	a.closeAsk = true
	a.Repaint()
}

func closeWarnings(command, target string, spaces []*herdr.Space, terminal func(string) *herdr.Terminal) []string {
	var names []string
	seen := map[string]bool{}
	var visit func(*herdr.Node)
	visit = func(n *herdr.Node) {
		if n == nil {
			return
		}
		if command == "pane.close" && n.ID != target {
			for _, child := range n.Children {
				visit(child)
			}
			return
		}
		if n.Content != nil {
			addr := n.Content.Terminal
			if addr != "" && !seen[addr] {
				seen[addr] = true
				if term := terminal(addr); term.RunningCommand() {
					name := herdr.Program(term).Name
					if fg := term.Foreground; fg != nil && fg.Name != "" {
						name = fg.Name
					}
					names = append(names, name)
				}
			}
		}
		for _, child := range n.Children {
			visit(child)
		}
	}
	for _, sp := range spaces {
		if command == "space.close" && sp.ID != target {
			continue
		}
		for _, tab := range sp.Tabs {
			if command == "tab.close" && tab.ID != target {
				continue
			}
			visit(tab.Root)
		}
	}
	return names
}

func (a *App) closeTarget(command, target string) {
	switch command {
	case "pane.close":
		a.S.ClosePane(target)
	case "tab.close":
		a.S.CloseTab(target)
	case "space.close":
		a.S.CloseSpace(target)
	}
}

func (a *App) confirmClose() {
	st := a.closing
	a.closeAsk = false
	a.closing = closeState{}
	if st.run != nil {
		st.run()
	}
}

// closeConfirm asks whether to close what a running program would end.
// Escape cancels, as Cancel does, and a click outside the dialog is no
// answer either.
func (a *App) closeConfirm(c *ui.Context) {
	if !a.closeAsk {
		return
	}
	st := a.closing
	detail := a.tr("A program is still running in this terminal. Closing will end it.")
	if len(st.names) > 1 {
		detail = a.tr("Programs are still running in %d terminals. Closing this %s will end them.", len(st.names), a.tr(st.kind))
	}
	switch ui.AlertDialogWith(c, &a.closeAsk, a.tr("Close %s?", a.tr(st.kind)),
		detail+" ("+strings.Join(st.names, ", ")+")",
		ui.AlertButton{Label: a.tr("Cancel")},
		ui.AlertButton{Label: a.tr("Close %s", a.tr(st.kind)), Destructive: true},
	) {
	case 0: // Cancel keeps everything as it is.
		a.closing = closeState{}
	case 1:
		a.confirmClose()
	case ui.AlertDismissed:
		a.closing = closeState{}
	}
}
