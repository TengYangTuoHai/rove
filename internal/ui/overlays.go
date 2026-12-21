package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	"rove/internal/herdr"
)

// paletteCommand is one entry of the command palette.
type paletteCommand struct {
	Title   string
	Group   string
	Action  string
	Keyword string
}

// paletteCommands are the commands the palette offers, as Rove names them.
var paletteCommands = append([]paletteCommand{
	{"New tab", "Tab", "tab.new", "tab agent new task"},
	{"Go to a tab, space or agent…", "Tab", "mod.open:picker", "switch jump find"},
	{"Rename tab", "Tab", "tab.rename", "tab"},
	{"Close tab", "Tab", "tab.close", "tab kill"},
	{"Undo close", "Tab", "app.undo_close", "reopen restore closed"},
	{"Next tab", "Tab", "tab.next", "tab"},
	{"Previous tab", "Tab", "tab.prev", "tab"},
	{"Split right", "Pane", "pane.split:right", "vertical"},
	{"Split down", "Pane", "pane.split:down", "horizontal"},
	{"Close pane", "Pane", "pane.close", "kill"},
	{"Zoom pane", "Pane", "pane.zoom", "maximize fullscreen"},
	{"Focus pane left", "Pane", "pane.go:left", "move go"},
	{"Focus pane right", "Pane", "pane.go:right", "move go"},
	{"Focus pane up", "Pane", "pane.go:up", "move go"},
	{"Focus pane down", "Pane", "pane.go:down", "move go"},
	{"Swap pane left", "Pane", "pane.swap:left", "move"},
	{"Swap pane right", "Pane", "pane.swap:right", "move"},
	{"Swap pane up", "Pane", "pane.swap:up", "move"},
	{"Swap pane down", "Pane", "pane.swap:down", "move"},
	{"New space", "Space", "space.new", "workspace"},
	{"Rename space", "Space", "space.rename", "workspace"},
	{"Close space", "Space", "space.close", "workspace kill"},
	{"Next space", "Space", "space.next", "workspace"},
	{"Previous space", "Space", "space.prev", "workspace"},
	{"Toggle sidebar", "Layout", "layout.toggle:sidebar", "sidebar show hide"},
	{"New terminal", "Terminal", "terminal.open", "shell"},
	{"Find in terminal", "Terminal", "terminal.find", "search output scrollback"},
	{"Find next match", "Terminal", "terminal.find_next", "search output older"},
	{"Find previous match", "Terminal", "terminal.find_previous", "search output newer"},
	{"Copy terminal text", "Terminal", "terminal.copy_all", "clipboard select output"},
	{"Paste", "Terminal", "terminal.paste", "clipboard"},
	{"Next agent", "Agent", "agent.next", ""},
	{"Previous agent", "Agent", "agent.prev", ""},
	{"Minimize window", "Window", "window.minimize", ""},
	{"Maximize window", "Window", "window.maximize", "restore"},
	{"Close window", "Window", "window.close", "quit"},
	{"Settings", "App", "app.settings", "preferences options config look font theme sound"},
	{"Check for updates", "App", "app.check_updates", "upgrade version release"},
	{"Keys", "App", "app.help", "keybindings shortcuts help"},
	{"Welcome", "App", "app.welcome", "intro start onboarding"},
	{"Zoom in", "App", "app.zoom_in", "bigger font size"},
	{"Zoom out", "App", "app.zoom_out", "smaller font size"},
	{"Reset zoom", "App", "app.zoom_reset", "font size"},
	{"Quit Rove", "App", "app.quit", "exit"},
	{"Theme: graphite", "App", "app.theme:graphite", "colors look"},
	{"Theme: ink", "App", "app.theme:ink", "colors look"},
	{"Theme: moss", "App", "app.theme:moss", "colors look"},
	{"Theme: paper", "App", "app.theme:paper", "colors look"},
}, keroThemeCommands()...)

func keroThemeCommands() []paletteCommand {
	var commands []paletteCommand
	for _, name := range keroThemes {
		commands = append(commands, paletteCommand{"Theme: " + name, "App", "app.theme:" + name, "colors look"})
	}
	return commands
}

// paletteGroupOrder is the palette's grouping.
var paletteGroupOrder = []string{"Tab", "Pane", "Space", "Layout", "Terminal", "Agent", "Window", "App"}

// paletteItems is what the command palette offers, in the order it shows
// them: the groups in turn, each command with the name, the group and the
// key Rove gives it.
func (a *App) paletteItems() []command.Item {
	commands := make([]paletteCommand, 0, len(paletteCommands))
	for _, c := range paletteCommands {
		if c.Action == "app.undo_close" {
			if _, ok := a.S.(Undoer); !ok {
				continue
			}
		}
		// The English name and group stay searchable in any language.
		c.Keyword += " " + c.Title + " " + c.Group
		if strings.HasPrefix(c.Title, "Theme: ") {
			c.Title = a.tr("Theme: %s", strings.TrimPrefix(c.Title, "Theme: "))
		} else {
			c.Title = a.tr(c.Title)
		}
		c.Group = a.tr(c.Group)
		commands = append(commands, c)
	}
	items := make([]command.Item, 0, len(commands))
	for _, group := range paletteGroupOrder {
		for _, c := range commands {
			if c.Group != a.tr(group) {
				continue
			}
			items = append(items, command.Item{
				ID:       c.Action,
				Title:    c.Title,
				Detail:   c.Group,
				Keywords: c.Keyword,
				Shortcut: paletteShortcut(c.Action),
			})
		}
	}
	return items
}

// paletteShortcut is the key the palette draws for an action, as the app
// binds it.
func paletteShortcut(action string) command.Shortcut {
	mods, key, ok := parseBinding(KeyFor(action))
	if !ok {
		return command.Shortcut{}
	}
	return command.Shortcut{Mods: mods, Key: key}
}

// fuzzyScore matches the letters of q in order in text.
func fuzzyScore(q, text string) (int, bool) {
	score := 0
	at := 0
	run := 0
	for _, r := range q {
		i := strings.IndexRune(text[at:], r)
		if i < 0 {
			return 0, false
		}
		i += at
		start := i == 0 || strings.ContainsRune(" :.-_/", rune(text[i-1]))
		if i == at && run > 0 {
			run++
		} else {
			run = 0
		}
		score++
		if start {
			score += 6
		}
		score += run * 3
		at = i + utf8.RuneLen(r)
	}
	return score, true
}

// drawDialogs draws what covers the window's own content: the app's
// overlays, the command palette and a close confirmation.
func (a *App) drawDialogs(c *ui.Context) {
	a.overlays(c)
	a.commandPalette(c)
	a.closeConfirm(c)
}

// overlays draws the toast stack and whatever panel is over the window.
func (a *App) overlays(c *ui.Context) {
	defer a.toasts(c)
	if a.overlay == "" {
		return
	}
	ui.Overlay(c, func() {
		backdrop := ui.Box(c).Absolute().Fill()
		switch a.overlay {
		case "welcome":
			a.welcomeOverlay(c)
		case "machine-add":
			if st := a.addMachineSnapshot(); st.term == "" && backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.machineAddOverlay(c)
		case "settings":
			if a.T.Dark {
				backdrop.Background(ui.RGBA(8, 9, 11, 0.50))
			} else {
				backdrop.Background(ui.RGBA(20, 21, 24, 0.30))
			}
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.settingsOverlay(c)
		case "help":
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.helpOverlay(c)
		case "picker":
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.pickerOverlay(c)
		case "new-menu":
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.newMenuOverlay(c)
		case "menu":
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.contextMenuOverlay(c)
		case "prompt":
			backdrop.Background(ui.RGBA(0, 0, 0, 0.25))
			a.promptOverlay(c)
		case "files":
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.filesOverlay(c)
		case "peek":
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.peekOverlay(c)
		case "changes":
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
			a.changesOverlay(c)
		default:
			// A name with no screen would leave a backdrop that eats clicks.
			if backdrop.Clicked() {
				a.CloseOverlay()
			}
		}
	})
}

// card is a floating card the app draws for its own screens.
func (a *App) card(c *ui.Context, width, height float32) ui.Element {
	t := a.T
	return ui.Column(c).Width(width).Height(height).Radius(12).Background(t.Popover).
		Border(1, t.Border).Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.45)).Clip()
}

// commandPalette is the searchable list of every command, over the window.
// It draws its own scrim, so it is not one of the app's overlays.
func (a *App) commandPalette(c *ui.Context) {
	a.palette.Label = a.tr("commands")
	a.palette.Placeholder = a.tr("Type a command…")
	a.palette.Width = 620
	a.palette.Height = min(a.H*0.6, 460)
	if id, chosen := command.Palette(c, &a.palette, a.paletteItems()); chosen {
		a.Run(id)
	}
}

// welcomeOverlay is the first-run welcome.
func (a *App) welcomeOverlay(c *ui.Context) {
	t := a.T
	width, height := float32(660), float32(600)
	panel := a.card(c, width, height).Absolute().Top((a.H - height) / 2).Left((a.W - width) / 2)
	panel.Children(func() {
		head := ui.Row(c).Height(64).FillWidth().PaddingX(24).Gap(10).AlignItems(ui.Center)
		head.Children(func() {
			a.logo(c, 26)
			ui.Text(c, a.tr("Welcome to Rove")).FontSize(a.fontSize(17)).FontWeight(600).TextColor(t.Foreground)
			ui.Box(c).PaddingX(6).Radius(4).Border(1, t.Border).Children(func() {
				ui.Text(c, a.tr("BETA")).FontSize(a.fontSize(10)).FontWeight(600).TextColor(t.Dim)
			})
			ui.Spacer(c)
			ui.Text(c, a.tr("Drag to move")).FontSize(a.fontSize(12)).TextColor(t.Dim)
			close := ui.Box(c).Size(26, 26).Radius(6).Center()
			if close.Hovered() {
				close.Background(t.Hover)
			}
			close.Cursor(ui.CursorPointer)
			close.Children(func() { a.icon(c, "close", 14, t.Dim) })
			if close.Clicked() {
				a.CloseOverlay()
			}
		})
		ui.Scroll(c).Height(height - 128).Children(func() {
			ui.Column(c).FillWidth().Padding(24, 32, 0, 32).Gap(14).Children(func() {
				ui.Text(c, a.tr("Rove runs your terminals in the background")).FontSize(a.fontSize(21)).FontWeight(600).TextColor(t.Foreground)
				ui.Text(c, a.tr("The terminals and agents you open here don't live in this window. They run in herdr-core, a small background program on your computer. Close Rove, update it, or let it crash, and your agents keep working. Open it again and everything is where you left it, as long as the computer is on.")).
					FontSize(a.fontSize(13.5)).TextColor(t.Muted).Wrap()
				a.welcomeFeature(c, t, "welcome-bot", a.tr("Agents tell you when they need you"),
					a.tr("A ring while one works, “Needs you” when it asks something, a sound when it finishes."))
				a.welcomeFeature(c, t, "welcome-messages", a.tr("Agents can start helpers"),
					a.tr("They show up under the agent that started them. Click one to watch it."))
				a.welcomeFeature(c, t, "layers", a.tr("Your other machines, in the same window"),
					a.tr("A server or a Mac mini runs its own herdr-core, so its agents keep going even while this laptop sleeps."))
				ui.Box(c).Height(1).FillWidth().Background(t.Border)
				ui.Row(c).Height(52).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tr("Appearance")).FontSize(a.fontSize(13)).TextColor(t.Muted).Width(150)
					a.settingsSegmentedOn(c, appearanceNames, &a.settings.Appearance, a.setAppearance)
				})
				ui.Row(c).Height(52).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tr("Size")).FontSize(a.fontSize(13)).TextColor(t.Muted).Width(150)
					a.stepper(c, fmt.Sprintf("%.0f%%", a.Zoom*100))
				})
			})
		})
		foot := ui.Row(c).Height(64).FillWidth().PaddingX(24).AlignItems(ui.Center)
		foot.Children(func() {
			for i := 0; i < 4; i++ {
				dot := ui.Box(c).Size(8, 8).Radius(4).MarginX(2)
				if i == 0 {
					dot.Background(t.Foreground)
				} else {
					dot.Background(t.Dim)
				}
			}
			ui.Spacer(c)
			btn := ui.Row(c).Height(36).PaddingX(16).Gap(8).Radius(9).Background(t.Solid).AlignItems(ui.Center)
			btn.Cursor(ui.CursorPointer)
			btn.Children(func() {
				ui.Text(c, a.tr("Next")).FontSize(a.fontSize(13)).FontWeight(600).TextColor(t.SolidForeground)
				a.icon(c, "chevron-right", 14, t.SolidForeground)
			})
			if btn.Clicked() {
				a.CloseOverlay()
			}
		})
	})
}

// welcomeFeature is one row of the welcome's features.
func (a *App) welcomeFeature(c *ui.Context, t *Theme, icon, title, body string) {
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Box(c).Size(34, 34).Radius(8).Background(t.Raised).Center().Children(func() {
			if svg := iconSVG(icon); svg != nil {
				ui.Icon(c, svg).Size(18, 18).TextColor(t.Muted)
			}
		})
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(a.fontSize(13.5)).FontWeight(600).TextColor(t.Foreground)
			ui.Text(c, body).FontSize(a.fontSize(12.5)).TextColor(t.Dim).Wrap()
		})
	})
}

// keyChips draws a binding as the help shows it.
func (a *App) keyChips(c *ui.Context, keys string) {
	t := a.T
	parts := bindingChips(keys)
	ui.Row(c).Gap(3).Children(func() {
		for _, p := range parts {
			ui.Box(c).PaddingX(5).Radius(4).Border(1, t.Border).Background(t.Raised).Children(func() {
				ui.Text(c, p).FontSize(a.fontSize(11)).TextColor(t.Dim)
			})
		}
	})
}

// bindingChips splits "cmd-shift-p" into the symbols each key shows.
func bindingChips(keys string) []string {
	if strings.HasSuffix(keys, "--") {
		return append(strings.Split(strings.TrimSuffix(keys, "--"), "-"), "-")
	}
	return strings.Split(keys, "-")
}

// helpOverlay lists every key binding.
func (a *App) helpOverlay(c *ui.Context) {
	t := a.T
	width, height := float32(640), a.H*0.8
	panel := a.card(c, width, height).Absolute().Top((a.H - height) / 2).Left((a.W - width) / 2).Padding(20).Gap(10)
	panel.Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, a.tr("Keys")).FontSize(a.fontSize(17)).FontWeight(600).TextColor(t.Foreground).Grow(1)
			close := ui.Box(c).Size(26, 26).Radius(6).Center()
			if close.Hovered() {
				close.Background(t.Hover)
			}
			close.Children(func() { a.icon(c, "close", 14, t.Dim) })
			if close.Clicked() {
				a.CloseOverlay()
			}
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for _, b := range Bindings() {
					if b.Section != "global" {
						continue
					}
					ui.Row(c).Height(28).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.shortcutName(b.Action)).FontSize(a.fontSize(12)).TextColor(t.Muted).Grow(1)
						a.keyChips(c, b.Keys)
					})
				}
			})
		})
	})
}

// pickerEntry is one result of the go-to picker: a space, a tab or an agent.
type pickerEntry struct {
	kind    string // "space", "tab" or "agent"
	spaceID string
	tabID   string
	paneID  string
	label   string
	sub     string
	icon    string
	program herdr.ProgramInfo
}

// pickerEntries lists the spaces, tabs and agents matching the query, in
// that order. A tab matches by its own name or its space's name; an agent by
// its title, space, tab or program.
func (a *App) pickerEntries() []pickerEntry {
	query := strings.ToLower(strings.TrimSpace(a.picker.Query))
	match := func(values ...string) bool {
		if query == "" {
			return true
		}
		for _, value := range values {
			if strings.Contains(strings.ToLower(value), query) {
				return true
			}
		}
		return false
	}
	var out []pickerEntry
	for _, sp := range a.S.Places() {
		name := a.S.SpaceName(sp)
		if match(name) {
			out = append(out, pickerEntry{kind: "space", spaceID: sp.ID, label: name, icon: "folder"})
		}
		for _, tab := range sp.Tabs {
			label := herdr.TabName(tab, tab.Index)
			if match(label, tab.Name, name) {
				out = append(out, pickerEntry{kind: "tab", spaceID: sp.ID, tabID: tab.ID, label: label, sub: name, icon: "terminal"})
			}
		}
	}
	for _, ag := range a.S.Agents() {
		label := ag.Title
		if label == "" {
			label = ag.SpaceName
		}
		if label == "" {
			label = ag.Address
		}
		sub := ag.SpaceName
		if ag.TabName != "" {
			if sub != "" {
				sub += " · " + ag.TabName
			} else {
				sub = ag.TabName
			}
		}
		if match(label, ag.Title, ag.SpaceName, ag.TabName, ag.Program.Name) {
			out = append(out, pickerEntry{
				kind: "agent", spaceID: ag.Space, tabID: ag.Tab, paneID: ag.Pane,
				label: label, sub: sub, program: ag.Program,
			})
		}
	}
	return out
}

// pickerMove moves the picker's selection within its current results.
func (a *App) pickerMove(delta int) {
	n := len(a.pickerEntries())
	if n == 0 {
		a.picker.At = 0
		return
	}
	at := a.picker.At + delta
	if at < 0 {
		at = 0
	}
	if at >= n {
		at = n - 1
	}
	a.picker.At = at
}

// choosePicker shows the tab, space or agent the chosen row names.
func (a *App) choosePicker(i int) {
	entries := a.pickerEntries()
	if i < 0 || i >= len(entries) {
		return
	}
	e := entries[i]
	switch e.kind {
	case "space":
		a.S.SelectSpace(0, e.spaceID)
	case "tab":
		a.S.SelectTab(e.tabID)
	case "agent":
		if e.spaceID != "" {
			a.S.SelectSpace(0, e.spaceID)
		}
		if e.tabID != "" {
			a.S.SelectTab(e.tabID)
		}
		if e.paneID != "" {
			a.S.FocusPane(e.paneID)
		}
	}
	a.CloseOverlay()
}

// pickerOverlay goes to a space, tab or agent.
func (a *App) pickerOverlay(c *ui.Context) {
	t := a.T
	width, height := float32(560), float32(480)
	panel := a.card(c, width, height).Absolute().Top(80).Left((a.W - width) / 2).Padding(16).Gap(8)
	panel.Children(func() {
		field := ui.Row(c).Height(36).PaddingX(10).Gap(10).Radius(9).Border(1, t.Accent).Background(t.Background).AlignItems(ui.Center)
		field.Children(func() {
			a.icon(c, "search", 15, t.Dim)
			input := ui.TextInputBase(c, &a.picker.Query).Grow(1).FontSize(a.fontSize(12.8)).TextColor(t.Foreground).
				Placeholder(a.tr("Go to a tab, space or agent…")).AutoFocus()
			input.HandleInput(func(ev ui.InputEvent) bool {
				if ev.Kind != ui.InputKeyDown {
					return false
				}
				switch ev.Key {
				case ui.KeyDown:
					a.pickerMove(1)
					a.Repaint()
					return true
				case ui.KeyUp:
					a.pickerMove(-1)
					a.Repaint()
					return true
				}
				return false
			})
			if input.Changed() {
				a.picker.At = 0
			}
			if input.Submitted() {
				a.choosePicker(a.picker.At)
			}
		})
		entries := a.pickerEntries()
		if a.picker.At >= len(entries) {
			a.picker.At = max(0, len(entries)-1)
		}
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				if len(entries) == 0 {
					ui.Text(c, a.tr("Nothing matches %q.", a.picker.Query)).FontSize(a.fontSize(12.5)).TextColor(t.Dim).Padding(8)
					return
				}
				for i, e := range entries {
					row := ui.Row(c).Height(30).FillWidth().PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center)
					if i == a.picker.At {
						row.Background(t.Selected)
						row.ScrollIntoView()
					} else if row.Hovered() {
						row.Background(t.Hover)
					}
					row.Cursor(ui.CursorPointer)
					row.Children(func() {
						if e.kind == "agent" && e.program.Name != "" {
							a.programTile(c, e.program, sideTileWidth, sideTileHeight)
						} else {
							a.icon(c, e.icon, 14, t.Muted)
						}
						ui.Text(c, e.label).FontSize(a.fontSize(13)).TextColor(t.Foreground).Grow(1).MinWidth(0).SingleLine()
						if e.sub != "" {
							ui.Text(c, e.sub).FontSize(a.fontSize(11.5)).TextColor(t.Dim).Shrink(0).MaxWidth(180).Ellipsis("…")
						}
					})
					if row.Clicked() {
						a.choosePicker(i)
					}
				}
			})
		})
	})
}

// newMenuOverlay starts a terminal, a space, or an agent.
func (a *App) newMenuOverlay(c *ui.Context) {
	t := a.T
	width, height := float32(250), float32(300)
	x, y := a.menuX, a.menuY
	if x == 0 && y == 0 {
		x = a.W - width - 10
		y = 72
	} else {
		x -= width - 12
		if x < 8 {
			x = 8
		}
		if y+height > a.H-8 {
			y = a.H - height - 8
		}
	}
	panel := a.card(c, width, height).Absolute().Top(y).Left(x).Padding(5).Gap(0)
	panel.Children(func() {
		item := func(icon, label, hint string, action func()) {
			row := ui.Row(c).Height(31).FillWidth().PaddingX(9).Gap(10).Radius(7).AlignItems(ui.Center)
			if row.Hovered() {
				row.Background(t.Selected)
			}
			row.Cursor(ui.CursorPointer)
			row.Children(func() {
				a.icon(c, icon, 14, t.Foreground)
				ui.Text(c, label).FontSize(a.fontSize(12.8)).TextColor(t.Foreground).Grow(1)
				if hint != "" {
					ui.Text(c, hint).FontSize(a.fontSize(11)).TextColor(t.Dim)
				}
			})
			if row.Clicked() {
				a.CloseOverlay()
				action()
			}
		}
		item("terminal", a.tr("Terminal"), prettyKeys(KeyFor("tab.new")), a.newTab)
		ui.Row(c).Height(26).FillWidth().Padding(8, 9, 0, 9).Children(func() {
			ui.Text(c, a.tr("Start an agent")).FontSize(a.fontSize(11)).TextColor(t.Dim)
		})
		ui.Text(c, a.tr("No agents to start from the app yet.")).FontSize(a.fontSize(12.8)).TextColor(t.Dim).Padding(9, 0, 6, 9)
		ui.Box(c).Height(1).Margin(4, 5).Background(t.Border)
		item("plus", a.tr("New space"), prettyKeys(KeyFor("space.new")), a.newSpace)
	})
}

// contextMenuOverlay is a right-click menu.
func (a *App) contextMenuOverlay(c *ui.Context) {
	t := a.T
	items := a.menuItems
	if len(items) == 0 {
		return
	}
	height := float32(8 + len(items)*30)
	panel := a.card(c, 200, height).Absolute().Top(a.menuY).Left(a.menuX).Padding(4).Gap(0)
	panel.Children(func() {
		for _, item := range items {
			row := ui.Row(c).Height(30).FillWidth().PaddingX(8).Gap(8).Radius(6).AlignItems(ui.Center)
			if row.Hovered() {
				row.Background(t.Hover)
			}
			row.Cursor(ui.CursorPointer)
			row.Children(func() {
				a.icon(c, item.Icon, 14, t.Muted)
				ui.Text(c, item.Label).FontSize(a.fontSize(12.8)).TextColor(t.Foreground).Grow(1)
			})
			action, do := item.Action, item.Do
			if row.Clicked() {
				a.CloseOverlay()
				if do != nil {
					do()
				} else {
					a.Run(action)
				}
			}
		}
	})
}

// openMenuAt shows a menu at a point of the window.
func (a *App) openMenuAt(x, y float32, items []MenuItem) {
	if x+200 > a.W {
		x = a.W - 200
	}
	if y+float32(8+len(items)*30) > a.H {
		y = a.H - float32(8+len(items)*30)
	}
	a.menuX, a.menuY = x, y
	a.menuItems = items
	a.OpenOverlay("menu")
}

// MenuItem is one row of a context menu.
type MenuItem struct {
	Label  string
	Icon   string
	Action string
	Do     func()
}

// promptOverlay asks for a name.
func (a *App) promptOverlay(c *ui.Context) {
	t := a.T
	width := float32(380)
	panel := a.card(c, width, 190).Absolute().Top((a.H - 190) / 2).Left((a.W - width) / 2).Padding(20).Gap(12)
	panel.Children(func() {
		ui.Text(c, a.prompt.Title).FontSize(a.fontSize(15)).FontWeight(600).TextColor(t.Foreground)
		ui.Text(c, a.prompt.Hint).FontSize(a.fontSize(12)).TextColor(t.Dim).Wrap()
		input := ui.TextInput(c, &a.prompt.Value).AutoFocus().FontSize(a.fontSize(13))
		submit := func() {
			action, target := a.prompt.Command, a.prompt.Target
			value := a.prompt.Value
			a.CloseOverlay()
			switch action {
			case "tab.rename":
				a.S.RenameTab(target, value)
			case "space.rename":
				a.S.RenameSpace(target, value)
			}
		}
		if input.Submitted() {
			submit()
		}
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			cancel := ui.Button(c, a.tr("Cancel"))
			if cancel.Clicked() {
				a.CloseOverlay()
			}
			ok := ui.PrimaryButton(c, a.tr("Save"))
			if ok.Clicked() {
				submit()
			}
		})
	})
}

// toasts draws the notes at the bottom right.
func (a *App) toasts(c *ui.Context) {
	a.mu.Lock()
	notes := append([]Toast(nil), a.notes...)
	a.mu.Unlock()
	if len(notes) == 0 {
		return
	}
	t := a.T
	ui.Overlay(c, func() {
		ui.Column(c).Absolute().Right(16).Bottom(40).Gap(8).AlignItems(ui.End).Children(func() {
			for _, n := range notes {
				card := ui.Column(c).Width(320).Padding(12).Gap(3).Radius(10).Background(t.Popover).
					Border(1, t.Border).Shadow(0, 12, 30, 0, ui.RGBA(0, 0, 0, 0.4))
				card.Children(func() {
					ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
						color := t.Foreground
						switch n.Level {
						case "error":
							color = t.Blocked
						case "success":
							color = t.Done
						}
						ui.Text(c, n.Title).FontSize(a.fontSize(12.5)).FontWeight(600).TextColor(color).Grow(1).Ellipsis("…")
						a.iconButton(c, "close", 22, a.tr("Dismiss notification"), func() { a.expireToast(n.id) })
					})
					if n.Body != "" {
						ui.Text(c, n.Body).FontSize(a.fontSize(11.5)).TextColor(t.Muted).Wrap()
					}
				})
			}
		})
	})
}

// filesOverlay and changesOverlay list the shown folder's files.
func (a *App) filesOverlay(c *ui.Context) {
	t := a.T
	width, height := float32(420), a.H*0.7
	panel := a.card(c, width, height).Absolute().Top(80).Left((a.W - width) / 2).Padding(16).Gap(8)
	panel.Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, a.tr("Files")).FontSize(a.fontSize(16)).FontWeight(600).TextColor(t.Foreground).Grow(1)
			close := ui.Box(c).Size(24, 24).Center()
			close.Children(func() { a.icon(c, "close", 13, t.Dim) })
			if close.Clicked() {
				a.CloseOverlay()
			}
		})
		dir := a.S.FocusedPane().Cwd
		if dir == "" {
			dir = homeDir()
		}
		ui.Text(c, herdr.ShortFolder(dir)).FontSize(a.fontSize(12)).TextColor(t.Dim)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				entries, err := readDir(dir)
				if err != nil {
					ui.Text(c, err.Error()).FontSize(a.fontSize(12)).TextColor(t.Dim)
					return
				}
				for _, e := range entries {
					row := ui.Row(c).Height(26).FillWidth().PaddingX(6).Gap(8).Radius(5).AlignItems(ui.Center)
					if row.Hovered() {
						row.Background(t.Hover)
					}
					row.Children(func() {
						if e.IsDir() {
							a.icon(c, "folder", 13, t.Muted)
						} else {
							a.icon(c, "file", 13, t.Dim)
						}
						ui.Text(c, e.Name()).FontSize(a.fontSize(12.5)).TextColor(t.Muted).Grow(1).Ellipsis("…")
					})
				}
			})
		})
	})
}

func (a *App) changesOverlay(c *ui.Context) {
	t := a.T
	width, height := float32(420), a.H*0.7
	panel := a.card(c, width, height).Absolute().Top(80).Left((a.W - width) / 2).Padding(16).Gap(8)
	panel.Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, a.tr("Changes")).FontSize(a.fontSize(16)).FontWeight(600).TextColor(t.Foreground).Grow(1)
			close := ui.Box(c).Size(24, 24).Center()
			close.Children(func() { a.icon(c, "close", 13, t.Dim) })
			if close.Clicked() {
				a.CloseOverlay()
			}
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				dir := a.S.FocusedPane().Cwd
				if dir == "" {
					dir = homeDir()
				}
				lines, err := gitStatus(dir)
				if err != nil || len(lines) == 0 {
					ui.Text(c, a.tr("No changes.")).FontSize(a.fontSize(12.5)).TextColor(t.Dim)
					return
				}
				for _, line := range lines {
					ui.Text(c, line).Font("monospace").FontSize(a.fontSize(11.5)).TextColor(t.Muted)
				}
			})
		})
	})
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
