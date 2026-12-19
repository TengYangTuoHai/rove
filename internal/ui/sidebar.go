package ui

import (
	"path"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// spaces draws the Spaces list of the sidebar.
func (a *App) spaces(c *ui.Context) {
	t := a.T
	states := a.spaceStates()
	ui.Column(c).Fill().Background(t.Chrome).Children(func() {
		header := ui.Row(c).Height(31).FillWidth().Padding(0, 10, 0, 16).AlignItems(ui.Center).Justify(ui.SpaceBetween)
		header.Children(func() {
			ui.Text(c, a.tr("Spaces")).FontSize(a.fontSize(11.5)).FontWeight(500).TextColor(t.Dim)
			a.iconButton(c, "plus", 26, a.tr("New space"), func() { a.newSpace() })
		})
		viewport := ui.Scroll(c).Grow(1).Padding(0, 8, 14, 8)
		scroll := ui.Local(viewport, "sort-scroll", func() ui.ScrollState { return ui.ScrollState{} })
		viewport.TrackScroll(scroll)
		layout := sideReorder{}
		viewport.Children(func() {
			layout = a.spaceItems(c, a.S.Places(), a.S.Machines(), states)
		})
		if d, to := layout.update(c, viewport, scroll); to > 0 {
			switch d.Kind {
			case "space":
				a.S.MoveSpace(d.ID, to)
			case "machine":
				a.S.MoveMachine(d.ID, to)
			case "tab":
				a.S.MoveTab(d.ID, to)
			}
		}
	})
}

// spaceItems draws the canonical order; sideReorder moves only its visuals.
func (a *App) spaceItems(c *ui.Context, places []*herdr.Space, machines []*herdr.Machine, states map[string]spaceState) sideReorder {
	layout := sideReorder{}
	ui.Column(c).FillWidth().Gap(sideRowGap).Children(func() {
		if len(places) == 0 && len(machines) == 0 {
			ui.Row(c).Height(28).PaddingX(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.tr("Loading…")).FontSize(a.fontSize(12)).TextColor(a.T.Dim)
			})
			return
		}
		if len(machines) == 0 {
			list := sideList{}
			for _, sp := range places {
				relY := list.nextY
				element, source, height, folding := a.spaceItem(c, sp, places, states, relY, &layout.tabs)
				layout.folding = layout.folding || folding
				list.add(element, source, sideDrag{Kind: "space", ID: sp.ID, From: herdr.SpaceMachine(sp)}, sp.Index, height)
			}
			layout.spaces = append(layout.spaces, list)
			return
		}
		names := []string{""}
		for _, m := range machines {
			names = append(names, m.Name)
		}
		for i, name := range names {
			group := a.machineGroup(c, name, places, machines, states)
			group.spaces.headTop = layout.groups.nextY
			group.spaces.top = layout.groups.nextY + sideRowHeight
			for j := range group.tabs {
				group.tabs[j].top += group.spaces.top
			}
			layout.tabs = append(layout.tabs, group.tabs...)
			layout.folding = layout.folding || group.folding
			layout.groups.add(group.element, group.head, sideDrag{Kind: "machine", ID: name}, i, group.height)
			if len(group.spaces.rows) > 0 {
				layout.spaces = append(layout.spaces, group.spaces)
			}
		}
	})
	return layout
}

// spaceTabsContentHeight is the room a space's tabs take under its row:
// a small gap above them and one between each pair of tab rows.
func spaceTabsContentHeight(n int) float32 {
	if n == 0 {
		return 0
	}
	return sideRowGap + float32(n)*spaceTabHeight + float32(n-1)*sideRowGap
}

// spaceItem draws a space and, while it is open, its tabs beneath it. relY is
// the space row's top in the scroll content; the tab drag list appended to
// tabs sits under that row.
func (a *App) spaceItem(c *ui.Context, sp *herdr.Space, places []*herdr.Space, states map[string]spaceState, relY float32, tabs *[]sideList) (element, source ui.Element, height float32, folding bool) {
	folded := a.spaceFolded(sp.ID)
	open := float32(1)
	if folded {
		open = 0
	}
	item := ui.Column(c.Key("space-item:" + sp.ID)).FillWidth().Transition(sideRowTransition)
	element = item
	progress := item.AnimateTo("fold", open, sideRowMotion)
	content := spaceTabsContentHeight(len(sp.Tabs))
	height = sideRowHeight + progress*content
	folding = (folded && progress > 0) || (!folded && progress < 1)
	item.Children(func() {
		source = a.spaceRow(c, sp, places, states)
		if len(sp.Tabs) == 0 || (folded && progress == 0) {
			return
		}
		// Only a folding panel is clipped: an open one leaves its rows'
		// shadows their room around the tabs.
		panel := ui.Column(c).FillWidth().Shrink(0)
		if progress < 1 {
			panel.Height(progress * content)
			panel.ClipY()
		}
		panel.Children(func() {
			ui.Box(c).Absolute().Top(sideRowGap).Bottom(sideRowGap).Left(sideTabGuide).Width(1).Background(a.T.Border)
			ui.Column(c).FillWidth().Padding(sideRowGap, 0, 0, sideTabIndent).Gap(sideRowGap).Children(func() {
				list := sideList{ID: sp.ID, top: relY + sideRowHeight + sideRowGap}
				for i, tab := range sp.Tabs {
					row := a.sideTabRow(c, sp, tab, sp.Active && tab.Active)
					drag := sideDrag{Kind: "tab", ID: tab.ID, From: sp.ID}
					row.Drag(drag)
					list.add(row, row, drag, i+1, spaceTabHeight)
				}
				*tabs = append(*tabs, list)
			})
		})
	})
	return element, source, height, folding
}

// cardRow dresses a sidebar item as the raised card the shown tab wears: a
// selected row gets the background, border and soft shadow, while every row
// keeps a transparent border so selection never shifts its content.
func (a *App) cardRow(row ui.Element, height float32, selected bool) {
	t := a.T
	row.Radius(height/2).Border(1, ui.RGBA(0, 0, 0, 0))
	if selected {
		shadow := ui.RGBA(0, 0, 0, 0.10)
		if t.Dark {
			shadow = ui.RGBA(0, 0, 0, 0.35)
		}
		row.Background(t.Raised).Border(1, t.Border).Shadow(0, 2, 8, 0, shadow)
	} else if row.Hovered() {
		row.Background(t.Hover)
	}
}

// sideTabRow is one of a space's tabs in the sidebar: its program, name,
// status and, while it is the shown tab, its close button.
func (a *App) sideTabRow(c *ui.Context, sp *herdr.Space, tab *herdr.Tab, active bool) ui.Element {
	t := a.T
	look := a.tabAppearance(tab)
	row := ui.Row(c.Key("tab-row:" + tab.ID)).Height(spaceTabHeight).FillWidth().
		PaddingX(sideRowPadding).Gap(8).AlignItems(ui.Center).Transition(sideRowTransition)
	a.cardRow(row, spaceTabHeight, active)
	row.Cursor(ui.CursorPointer)
	row.Children(func() {
		a.programTile(c, look.lead.Program, sideTileWidth, sideTileHeight)
		label := look.name
		if look.zoomed {
			label += " Z"
		}
		color := t.Muted
		weight := 400
		if active {
			color = t.Foreground
			weight = 500
		}
		ui.Text(c, label).FontSize(a.fontSize(12.5)).FontWeight(weight).TextColor(color).Grow(1).MinWidth(0).SingleLine()
		switch look.status {
		case "working":
			a.spinner(c, 12, t.Working)
		case "blocked", "done":
			ui.Box(c).Size(6, 6).Shrink(0).Radius(3).Background(t.Status(look.status))
		}
		if active && row.Hovered() {
			a.iconButton(c, "close", 22, a.tr("Close tab"), func() { a.requestClose("tab.close", tab.ID) })
		}
	})
	if row.Clicked() {
		a.S.SelectTab(tab.ID)
	}
	if row.DoubleClicked() {
		a.Prompt(a.tr("Rename tab"), a.tr("Leave empty for its title"), tab.Name, "tab.rename", tab.ID)
	}
	if row.RightClicked() {
		x, y, _ := row.PointerPosition()
		b := row.Bounds()
		id, spaceID := tab.ID, sp.ID
		a.openMenuAt(b.X+x, b.Y+y, []MenuItem{
			{Label: a.tr("Rename"), Icon: "square-pen", Do: func() {
				a.Prompt(a.tr("Rename tab"), a.tr("Leave empty for its title"), tab.Name, "tab.rename", id)
			}},
			{Label: a.tr("New tab"), Icon: "plus", Do: func() { a.S.SelectSpace(0, spaceID); a.newTab() }},
			{Label: a.tr("Close"), Icon: "close", Do: func() { a.requestClose("tab.close", id) }},
		})
	}
	return row
}

// tabAppearance is what a tab wears in the sidebar: its name, status, zoomed
// mark and the program of its lead pane.
type tabAppearance struct {
	name   string
	status string
	zoomed bool
	lead   herdr.PaneInfo
}

// tabAppearance reads what a tab shows: its status from every pane, and its
// name and program from the panel that leads it, the focused one else first.
func (a *App) tabAppearance(tab *herdr.Tab) tabAppearance {
	panes := a.S.Panes(tab.ID)
	status := ""
	zoomed := false
	lead := herdr.PaneInfo{Program: herdr.Program(nil)}
	for _, p := range panes {
		if p.Status != "" {
			status = herdr.Worse(status, p.Status)
		}
		if p.Zoomed {
			zoomed = true
		}
		if lead.Terminal == "" || p.Focused {
			lead = p
		}
	}
	name := tab.Name
	if name == "" {
		name = lead.Title
	}
	if name == "" || (strings.HasPrefix(name, "tb") && len(name) > 12) {
		name = a.tr("Terminal")
	}
	return tabAppearance{name: name, status: status, zoomed: zoomed, lead: lead}
}

// spaceFolded reports whether a space is folded to its row.
func (a *App) spaceFolded(id string) bool { return a.foldedSpaces[id] }

// toggleSpace folds a space's tabs under its row, or unfolds them, and keeps
// the fold for the next launch.
func (a *App) toggleSpace(id string) {
	if a.foldedSpaces == nil {
		a.foldedSpaces = map[string]bool{}
	}
	if a.foldedSpaces[id] {
		delete(a.foldedSpaces, id)
	} else {
		a.foldedSpaces[id] = true
	}
	a.settings.FoldedSpaces = a.foldedSpaces
}

// spaceState is what a space row wears: its most urgent agent's status.
type spaceState struct {
	status string
}

// spaceStates names each space's most urgent status.
func (a *App) spaceStates() map[string]spaceState {
	out := map[string]spaceState{}
	for _, ag := range a.S.Agents() {
		if _, ok := out[ag.Space]; !ok {
			out[ag.Space] = spaceState{status: ag.Status}
		}
	}
	return out
}

// sideDrag is a sidebar row being dragged: a space (Kind "space", From its
// machine's name) or a machine's header (Kind "machine", ID its name).
type sideDrag struct {
	Kind string
	ID   string
	From string
}

// spaceRow is one space: its avatar, name, status dot and the unusual git
// after it.
func (a *App) spaceRow(c *ui.Context, sp *herdr.Space, places []*herdr.Space, states map[string]spaceState) ui.Element {
	t := a.T
	spaceName := a.S.SpaceName(sp)
	state := states[sp.ID]
	row := ui.Row(c.Key(sideDrag{Kind: "space", ID: sp.ID})).Height(sideRowHeight).FillWidth().PaddingX(sideRowPadding).Radius(8).AlignItems(ui.Center)
	hovered := row.Hovered()
	if hovered {
		row.Background(t.Hover)
	}
	row.Cursor(ui.CursorPointer)
	folded := a.spaceFolded(sp.ID)
	if len(sp.Tabs) > 0 {
		tip := a.tr("Collapse space")
		if folded {
			tip = a.tr("Expand space")
		}
		row.Tooltip(tip)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			name := spaceName
			color := t.Dim
			if sp.Active || hovered {
				color = t.Muted
			}
			// SingleLine keeps a long name on its row's height: it ends in
			// an ellipsis rather than wrapping the row into two. Space labels
			// stay quieter than the machine headers above them and the tabs
			// nested beneath them.
			ui.Text(c, name).FontSize(a.fontSize(12)).FontWeight(500).TextColor(color).MaxWidth(170).
				SingleLine().Shrink(1).MinWidth(0)
			if state.status != "" {
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Status(state.status))
			}
			ui.Spacer(c)
			if tail := a.gitTail(sp, name); tail != "" {
				a.gitChip(c, tail)
			}
			if len(sp.Tabs) > 0 {
				icon := "chevron-down"
				if folded {
					icon = "chevron-right"
				}
				a.icon(c, icon, 11, t.Dim)
			}
		})
	})
	if row.Clicked() && len(sp.Tabs) > 0 {
		// A space row only folds or opens its tabs: switching the shown
		// terminal is the tabs' click, not this header's.
		a.toggleSpace(sp.ID)
		a.Repaint()
	}
	// Dragging a row reorders the spaces of its own machine; a space never
	// leaves the machine it runs on.
	machine := herdr.SpaceMachine(sp)
	row.Drag(sideDrag{Kind: "space", ID: sp.ID, From: machine})
	if row.RightClicked() {
		x, y, _ := row.PointerPosition()
		b := row.Bounds()
		id := sp.ID
		a.openMenuAt(b.X+x, b.Y+y, []MenuItem{
			{Label: a.tr("Rename"), Icon: "square-pen", Do: func() {
				a.Prompt(a.tr("Rename space"), a.tr("Leave empty for where its first terminal is"), sp.Name, "space.rename", id)
			}},
			{Label: a.tr("New tab"), Icon: "plus", Do: func() { a.S.SelectSpace(0, id); a.newTab() }},
			{Label: a.tr("Close"), Icon: "close", Do: func() { a.requestClose("space.close", id) }},
		})
	}
	return row
}

// gitChip is a space's unusual git as one compact chip.
func (a *App) gitChip(c *ui.Context, tail string) {
	t := a.T
	ui.Row(c).Height(17).PaddingX(4).Gap(3).Radius(4).Border(1, t.Border).AlignItems(ui.Center).
		Shrink(1).MinWidth(0).Children(func() {
		a.icon(c, "git-branch", 9, t.Dim)
		// A long branch is cut, never wrapped: the chip stays one line high
		// however little room the name leaves it.
		ui.Text(c, tail).FontSize(a.fontSize(10)).Font("JetBrains Mono").TextColor(t.Muted).MaxWidth(92).
			SingleLine().Shrink(1).MinWidth(0)
	})
}

// gitTail is what the row says after the name: repo, branch, ahead, behind.
func (a *App) gitTail(sp *herdr.Space, name string) string {
	info := a.S.GitOf(sp)
	if info.Branch == "" && info.Repo == "" {
		return ""
	}
	branch := info.Branch
	if branch == "HEAD" {
		branch = "detached"
	}
	if strings.EqualFold(branch, name) || branch == "master" || branch == "main" {
		branch = ""
	}
	repo := info.Repo
	if strings.EqualFold(repo, name) {
		repo = ""
	}
	var parts []string
	if repo != "" {
		parts = append(parts, repo)
	}
	if branch != "" {
		parts = append(parts, branch)
	}
	out := strings.Join(parts, " · ")
	if info.Ahead > 0 {
		out += " ↑" + itoa(info.Ahead)
	}
	if info.Behind > 0 {
		out += " ↓" + itoa(info.Behind)
	}
	return out
}

// agents draws the agents list of the sidebar.
func (a *App) agents(c *ui.Context) {
	t := a.T
	list := a.S.Agents()
	ui.Column(c).Fill().Background(t.Chrome).Children(func() {
		blocked, working := 0, 0
		for _, ag := range list {
			switch ag.Status {
			case "blocked":
				blocked++
			case "working":
				working++
			}
		}
		row := ui.Row(c).Height(41).FillWidth().Padding(14, 16, 5, 16).Gap(8).AlignItems(ui.Center)
		row.Children(func() {
			ui.Text(c, a.tr("Agents")).FontSize(a.fontSize(11.5)).FontWeight(500).TextColor(t.Dim)
			ui.Spacer(c)
			a.agentCount(c, "blocked", blocked)
			a.agentCount(c, "working", working)
			a.agentGroupingButton(c)
			chevron := ui.Box(c).Size(20, 20).Radius(4).Center()
			if chevron.Hovered() {
				chevron.Background(t.Hover)
			}
			chevron.Cursor(ui.CursorPointer)
			chevron.Children(func() {
				icon := "chevron-down"
				if a.agentsCollapsed {
					icon = "chevron-right"
				}
				a.icon(c, icon, 12, t.Dim)
			})
			if chevron.Clicked() {
				a.toggleAgents()
				a.Repaint()
			}
		})
		if a.agentsCollapsed {
			return
		}
		if len(list) == 0 {
			ui.Box(c).PaddingX(12).Children(func() {
				ui.Text(c, a.tr("No agent status yet. Older agents or tmux may not report.")).
					FontSize(a.fontSize(12)).TextColor(t.Dim).Wrap()
			})
			return
		}
		if a.settings.AgentsGrouping == agentsByProject {
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).FillWidth().Padding(0, 8, agentListInset, 8).Gap(2).Children(func() {
					a.agentGroups(c, list, a.S.Terminals(), a.S.Places())
				})
			})
			return
		}
		a.agentStatusView(c, list, a.S.Terminals(), a.S.Places())
	})
}

// agentCount is a status dot and count for the agents header.
func (a *App) agentCount(c *ui.Context, word string, n int) {
	if n == 0 {
		return
	}
	t := a.T
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(t.Status(word))
		ui.Text(c, itoa(n)).FontSize(a.fontSize(11)).TextColor(t.Dim)
	})
}

const (
	agentsByStatus  = "status"
	agentsByProject = "project"
)

// agentGroupingButton keeps grouping separate from folding the whole list.
func (a *App) agentGroupingButton(c *ui.Context) {
	button := ui.ButtonBase(c).Size(20, 20).Radius(4).Center().Cursor(ui.CursorPointer).
		Label(a.tr("Group agents")).Tooltip(a.tr("Group agents"))
	if button.Hovered() {
		button.Background(a.T.Hover)
	}
	button.Children(func() {
		icon := "layers"
		if a.settings.AgentsGrouping == agentsByProject {
			icon = "folder"
		}
		a.icon(c, icon, 14, a.T.Dim)
	})
	if button.Clicked() {
		b := button.Bounds()
		a.openMenuAt(b.X, b.Y+b.H, a.agentGroupingMenu())
	}
}

func (a *App) agentGroupingMenu() []MenuItem {
	items := []MenuItem{
		{Label: a.tr("Show by status"), Icon: "layers", Do: func() { a.settings.AgentsGrouping = agentsByStatus; a.Repaint() }},
		{Label: a.tr("Show by project"), Icon: "folder", Do: func() { a.settings.AgentsGrouping = agentsByProject; a.Repaint() }},
	}
	selected := 0
	if a.settings.AgentsGrouping == agentsByProject {
		selected = 1
	}
	items[selected].Icon = "check"
	return items
}

const (
	agentActive  = "active"
	agentWorking = "working"
)

type agentSectionDef struct {
	key   string
	label string
}

var agentShelfSections = []agentSectionDef{
	{agentWorking, "Working"},
}

// agentShelfMaxHeight keeps a long shelf from swallowing the active list.
const agentShelfMaxHeight float32 = 184

// agentStatusKey is the section an agent belongs to: a turn still running,
// or an agent whose sub-agent is, waits in the Working shelf, and everything
// else stays in hand in Active. A finished turn is no section of its own: it
// is a mark on its row, the same row it finished in.
func agentStatusKey(word string) string {
	if word == agentWorking {
		return agentWorking
	}
	return agentActive
}

// agentGroups draws status or project sections, keeping each agent's own
// sub-agents under its row.
func (a *App) agentGroups(c *ui.Context, list []*herdr.Agent, all []*herdr.Terminal, places []*herdr.Space) {
	if a.settings.AgentsGrouping == agentsByProject {
		a.agentProjectGroups(c, list, all, places)
		return
	}
	a.agentStatusView(c, list, all, places)
}

// agentStatusView draws T3 Code's two surfaces: the agents still in hand
// scrolling above, and the working rows in a shelf held against the bottom.
// An expanding shelf takes its room from the top, so it grows upward. The
// list of agents in hand needs no header of its own: it is the agents list,
// under the header that already names it.
func (a *App) agentStatusView(c *ui.Context, list []*herdr.Agent, all []*herdr.Terminal, places []*herdr.Space) {
	groups, subs, projects := a.agentStatusGroups(list, all, places)
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		// The top inset leaves a selected first row's shadow its room inside
		// the scroll's clip.
		ui.Column(c).FillWidth().Padding(6, 8, 0, 8).Gap(2).Children(func() {
			a.agentStatusRows(c, groups[agentActive], subs, projects)
		})
	})
	ui.Column(c).Shrink(0).FillWidth().Gap(sideRowGap).Children(func() {
		for _, sec := range agentShelfSections {
			a.agentShelf(c, sec, groups[sec.key], subs, projects)
		}
	})
}

// agentStatusGroups resolves every row once, so both surfaces agree on the
// section a parent takes from its most urgent sub-agent.
func (a *App) agentStatusGroups(list []*herdr.Agent, all []*herdr.Terminal, places []*herdr.Space) (map[string][]*herdr.Agent, map[string][]subRow, map[string]string) {
	shown := map[string]bool{}
	for _, ag := range list {
		shown[ag.Address] = true
	}
	groups := map[string][]*herdr.Agent{}
	subs := map[string][]subRow{}
	words := map[string]string{}
	for _, ag := range list {
		subs[ag.Address] = subAgents(all, shown, ag.Address, nil, 0)
		word := sectionWord(ag.Status, subs[ag.Address])
		words[ag.Address] = word
		key := agentStatusKey(word)
		groups[key] = append(groups[key], ag)
	}
	for key, mine := range groups {
		sort.SliceStable(mine, func(i, j int) bool {
			if key == agentActive {
				if ri, rj := attentionRank(words[mine[i].Address]), attentionRank(words[mine[j].Address]); ri != rj {
					return ri < rj
				}
			}
			return newer(mine[i], mine[j])
		})
	}
	return groups, subs, agentProjectLabels(list, all, places)
}

// attentionRank orders the active list: what waits on a person first, then
// what is merely in hand, and a finished turn last, under the rows it was
// left by.
func attentionRank(word string) int {
	switch word {
	case "blocked":
		return 0
	case "done":
		return 2
	}
	return 1
}

// agentShelf keeps the working rows against the bottom, folded to its header
// as T3 Code's shelves are. Folding and unfolding clip its rows to the room
// the fold shows, so the shelf slides away behind its header instead of
// popping out of the list.
func (a *App) agentShelf(c *ui.Context, sec agentSectionDef, mine []*herdr.Agent, subs map[string][]subRow, projects map[string]string) {
	expanded := a.agentShelfExpanded(sec.key, len(mine))
	open := float32(0)
	if expanded {
		open = 1
	}
	element := ui.Column(c.Key("shelf:" + sec.key)).Shrink(0).FillWidth().Gap(sideRowGap).
		Transition(sideRowTransition)
	progress := element.AnimateTo("fold", open, sideRowMotion)
	element.Children(func() {
		// The header keeps the list's row inset, while the shelf's own scroll
		// runs to the sidebar's edge as the spaces list does: its bar sits in
		// the gutter the padding leaves, not over the rows.
		ui.Column(c).FillWidth().PaddingX(8).Children(func() {
			a.agentShelfHead(c, sec, len(mine), expanded)
		})
		if len(mine) == 0 || (!expanded && progress == 0) {
			return
		}
		content := min(agentShelfRowsHeight(mine, subs), agentShelfMaxHeight)
		panel := ui.Column(c).FillWidth().Shrink(0)
		if progress < 1 {
			panel.Height(progress * content)
			panel.ClipY()
		}
		panel.Children(func() {
			ui.Scroll(c).Shrink(0).MaxHeight(agentShelfMaxHeight).Padding(0, 8, 0, 8).Children(func() {
				ui.Column(c).FillWidth().Padding(6, 0, agentListInset, 0).Gap(sideRowGap).Children(func() {
					a.agentStatusRows(c, mine, subs, projects)
				})
			})
		})
	})
}

// agentShelfRowsHeight is the room a shelf's rows take at rest, with the gap
// between them, so the fold clips them at the same height they settle at. The
// shelf shows under status grouping alone, where every agent row is two lines
// high.
func agentShelfRowsHeight(mine []*herdr.Agent, subs map[string][]subRow) float32 {
	if len(mine) == 0 {
		return 0
	}
	// The shelf's rows carry the inner padding its selected card's shadow
	// needs, so the fold clips at the height they settle at.
	h := 6 + agentListInset
	for i, ag := range mine {
		if i > 0 {
			h += sideRowGap
		}
		h += agentRowHeight
		for range subs[ag.Address] {
			h += sideRowGap + sideRowHeight
		}
	}
	return h
}

// The working shelf's fold, as a person can leave it: open, closed, or
// neither, which is where Rove opens the shelf while it has rows to show.
const (
	agentsFoldOpen   = "open"
	agentsFoldClosed = "closed"
)

// agentShelfExpanded tells whether a shelf shows its rows: working rows open
// their shelf by themselves, until a person folds it away.
func (a *App) agentShelfExpanded(key string, rows int) bool {
	if key != agentWorking {
		return false
	}
	switch a.agentsWorkingFold {
	case agentsFoldOpen:
		return true
	case agentsFoldClosed:
		return false
	}
	return rows > 0
}

// toggleAgentShelf keeps the fold a person chose, in place of the shelf that
// opens itself.
func (a *App) toggleAgentShelf(key string, expanded bool) {
	if key != agentWorking {
		return
	}
	fold := agentsFoldOpen
	if expanded {
		fold = agentsFoldClosed
	}
	a.agentsWorkingFold = fold
	a.settings.AgentsWorkingFold = fold
}

// agentShelfHead names a shelf: its word and count, and the chevron that
// folds its rows away.
func (a *App) agentShelfHead(c *ui.Context, sec agentSectionDef, n int, expanded bool) {
	t := a.T
	head := ui.Row(c).Height(30).FillWidth().PaddingX(8).Gap(6).AlignItems(ui.Center).Shrink(0).
		Radius(6).Cursor(ui.CursorPointer)
	if head.Hovered() {
		head.Background(t.Hover)
	}
	color := t.Dim
	if sec.key == agentWorking {
		color = t.Working
	}
	head.Children(func() {
		ui.Text(c, a.tr(sec.label)).FontSize(a.fontSize(11)).FontWeight(500).TextColor(color)
		ui.Text(c, itoa(n)).FontSize(a.fontSize(11)).TextColor(t.Dim)
		ui.Spacer(c)
		icon := "chevron-right"
		if expanded {
			icon = "chevron-down"
		}
		a.icon(c, icon, 12, t.Dim)
	})
	if head.Clicked() {
		a.toggleAgentShelf(sec.key, expanded)
		a.Repaint()
	}
}

func (a *App) agentStatusRows(c *ui.Context, mine []*herdr.Agent, subs map[string][]subRow, projects map[string]string) {
	for _, ag := range mine {
		a.agentRow(c, ag, projects[ag.Address])
		for _, sub := range subs[ag.Address] {
			a.subAgentRow(c, sub)
		}
	}
}

func (a *App) agentProjectGroups(c *ui.Context, list []*herdr.Agent, all []*herdr.Terminal, places []*herdr.Space) {
	t := a.T
	shown := map[string]bool{}
	for _, ag := range list {
		shown[ag.Address] = true
	}
	// A parent takes its most urgent sub-agent's place in the list.
	section := map[string]string{}
	subs := map[string][]subRow{}
	for _, ag := range list {
		subs[ag.Address] = subAgents(all, shown, ag.Address, nil, 0)
		section[ag.Address] = sectionWord(ag.Status, subs[ag.Address])
	}
	for _, group := range agentProjects(list, all, places, section) {
		label := group.Label
		if group.Folder == "" {
			label = a.tr("Unknown project")
		}
		folded := a.foldedProjects[group.agentProject.foldKey()]
		open := float32(1)
		if folded {
			open = 0
		}
		// Each project folds on its own, its header staying put while the
		// rows below slide up behind it. The panel's height is already the
		// animated value, so the projects after it follow the layout at once
		// instead of springing after a target still on the way.
		element := ui.Column(c.Key("project:" + group.agentProject.foldKey())).FillWidth().Gap(sideRowGap).
			Transition(sideRowTransition)
		progress := element.AnimateTo("fold", open, sideRowMotion)
		element.Children(func() {
			head := ui.Row(c).Height(30).FillWidth().PaddingX(8).Gap(6).AlignItems(ui.Center).
				Radius(6).Cursor(ui.CursorPointer).Tooltip(group.Folder)
			if head.Hovered() {
				head.Background(t.Hover)
			}
			head.Children(func() {
				ui.Text(c, label).FontSize(a.fontSize(11)).FontWeight(500).TextColor(t.Dim).
					Shrink(1).MinWidth(0).SingleLine()
				ui.Text(c, itoa(len(group.Agents))).FontSize(a.fontSize(11)).TextColor(t.Dim)
				ui.Spacer(c)
				if group.Machine != "" {
					a.machineName(c, group.Machine)
				}
				icon := "chevron-down"
				if folded {
					icon = "chevron-right"
				}
				a.icon(c, icon, 11, t.Dim)
			})
			if head.Clicked() {
				a.toggleProject(group.agentProject)
				a.Repaint()
			}
			if folded && progress == 0 {
				return
			}
			rows := len(group.Agents)
			for _, ag := range group.Agents {
				rows += len(subs[ag.Address])
			}
			content := agentProjectRowsHeight(rows)
			panel := ui.Column(c).FillWidth().Shrink(0).Gap(sideRowGap)
			if progress < 1 {
				panel.Height(progress * content)
				panel.ClipY()
			}
			panel.Children(func() {
				for _, ag := range group.Agents {
					a.agentRow(c, ag, "")
					for _, sub := range subs[ag.Address] {
						a.subAgentRow(c, sub)
					}
				}
			})
		})
	}
}

// agentProjectRowsHeight is the room rows of one project take at rest, with
// the gap between them, so a fold clips them at the height they settle at.
func agentProjectRowsHeight(rows int) float32 {
	if rows == 0 {
		return 0
	}
	return float32(rows)*sideRowHeight + float32(rows-1)*sideRowGap
}

// foldKey names a project in the settings file: the machine and the working
// directory are what identify it.
func (p agentProject) foldKey() string {
	return p.Machine + "\x00" + p.Folder
}

// toggleProject folds a project's agents under its header, or unfolds them,
// and keeps the fold for the next launch.
func (a *App) toggleProject(p agentProject) {
	if a.foldedProjects == nil {
		a.foldedProjects = map[string]bool{}
	}
	key := p.foldKey()
	if a.foldedProjects[key] {
		delete(a.foldedProjects, key)
	} else {
		a.foldedProjects[key] = true
	}
	a.settings.FoldedProjects = a.foldedProjects
}

// agentProject identifies a working directory on one machine. Names of spaces
// and repositories are presentation only: neither identifies a project.
type agentProject struct {
	Machine string
	Folder  string
}

type agentProjectGroup struct {
	agentProject
	Label  string
	Agents []*herdr.Agent
}

// agentProjectLabels names each agent's project by agent address, as the base
// name of the folder it works in: a status row stays short and never repeats a
// path. Project grouping still shows full paths where base names collide.
func agentProjectLabels(list []*herdr.Agent, all []*herdr.Terminal, places []*herdr.Space) map[string]string {
	labels := make(map[string]string, len(list))
	for _, group := range agentProjects(list, all, places, nil) {
		label := ""
		if group.Folder != "" {
			label = path.Base(group.Folder)
		}
		for _, ag := range group.Agents {
			labels[ag.Address] = label
		}
	}
	return labels
}

// agentProjects resolves the same cwd as a pane (foreground, terminal, space),
// without filesystem access: a remote path belongs to its remote machine.
func agentProjects(list []*herdr.Agent, all []*herdr.Terminal, places []*herdr.Space, sections map[string]string) []agentProjectGroup {
	terminals := make(map[string]*herdr.Terminal, len(all))
	for _, term := range all {
		terminals[term.Address] = term
	}
	spaceFolders := make(map[[2]string]string, len(places))
	for _, sp := range places {
		spaceFolders[[2]string{herdr.SpaceMachine(sp), sp.ID}] = sp.Folder
	}
	groups := []agentProjectGroup{}
	indices := map[agentProject]int{}
	for _, ag := range list {
		dir := ""
		if term := terminals[ag.Address]; term != nil {
			if term.Foreground != nil {
				dir = term.Foreground.Cwd
			}
			if dir == "" {
				dir = term.Cwd
			}
		}
		if dir == "" {
			dir = spaceFolders[[2]string{ag.Machine, ag.Space}]
		}
		if dir != "" {
			// Windows cwd may also arrive from a machine running Windows.
			if (len(dir) > 2 && dir[1] == ':' && (dir[2] == '\\' || dir[2] == '/')) || strings.HasPrefix(dir, `\\`) {
				dir = strings.ReplaceAll(dir, `\`, "/")
			}
			dir = path.Clean(dir)
		}
		project := agentProject{Machine: ag.Machine, Folder: dir}
		at, ok := indices[project]
		if !ok {
			at = len(groups)
			indices[project] = at
			label := ""
			if dir != "" {
				label = path.Base(dir)
			}
			groups = append(groups, agentProjectGroup{agentProject: project, Label: label})
		}
		groups[at].Agents = append(groups[at].Agents, ag)
	}
	// A basename is compact until it becomes ambiguous; then show the full
	// path. A remote machine also has its own chip in the project header.
	names := map[string]int{}
	for _, group := range groups {
		names[group.Label]++
	}
	for i := range groups {
		group := &groups[i]
		if names[group.Label] > 1 {
			group.Label = group.Folder
		}
		sort.SliceStable(group.Agents, func(i, j int) bool {
			a, b := group.Agents[i], group.Agents[j]
			aw, bw := a.Status, b.Status
			if word := sections[a.Address]; word != "" {
				aw = word
			}
			if word := sections[b.Address]; word != "" {
				bw = word
			}
			if ar, br := herdr.StatusRank(aw), herdr.StatusRank(bw); ar != br {
				return ar > br
			}
			return newer(a, b)
		})
	}
	// Project headers stay put as statuses change; unavailable cwd goes last.
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if (a.Folder == "") != (b.Folder == "") {
			return a.Folder != ""
		}
		if an, bn := strings.ToLower(a.Label), strings.ToLower(b.Label); an != bn {
			return an < bn
		}
		if a.Machine != b.Machine {
			return a.Machine < b.Machine
		}
		return a.Folder < b.Folder
	})
	return groups
}

// newer orders agents by when their status last changed, newest first; a
// turn count breaks ties when the core has no timestamp for them.
func newer(a, b *herdr.Agent) bool {
	if a.At != b.At {
		return a.At > b.At
	}
	return a.Seq > b.Seq
}

// subRow is a sub-agent under its parent's row, with the tree lines in front
// of it.
type subRow struct {
	Term  *herdr.Terminal
	Lines []string
}

// subWord is a sub-agent's word as the list shows it: an error reads as
// blocked, and done as idle — a sub-agent reports to its parent, and the
// parent's done is the news (as Herdr's agents list does).
func subWord(word string) string {
	switch word {
	case "error":
		return "blocked"
	case "done":
		return "idle"
	}
	return word
}

// sectionWord is the section a row is drawn in: its own word, or the more
// urgent word of a sub-agent under it.
func sectionWord(word string, subs []subRow) string {
	for _, sub := range subs {
		if w := subWord(sub.Term.Word()); herdr.StatusRank(w) > herdr.StatusRank(word) {
			word = w
		}
	}
	return word
}

// subAgents lists the live terminals an agent started, depth first, each with
// the lines that lead to it: a worker started from an agent's terminal has no
// pane of its own, and Herdr lists it under its parent. A sub-agent a pane
// already shows is a row of its own, so only its children are added there.
func subAgents(all []*herdr.Terminal, shown map[string]bool, parent string, lead []string, depth int) []subRow {
	if depth > 8 {
		return nil
	}
	var kids []*herdr.Terminal
	for _, term := range all {
		if term.State != "live" || term.Parent == nil || *term.Parent != parent {
			continue
		}
		kids = append(kids, term)
	}
	// A worker's latest change leads, like the agent rows above.
	sort.SliceStable(kids, func(i, j int) bool { return kids[i].StatusAt() > kids[j].StatusAt() })
	var out []subRow
	for i, term := range kids {
		line, next := "├", "│"
		if i == len(kids)-1 {
			line, next = "└", ""
		}
		lines := append(append([]string{}, lead...), line)
		if !shown[term.Address] {
			out = append(out, subRow{Term: term, Lines: lines})
		}
		out = append(out, subAgents(all, shown, term.Address, append(append([]string{}, lead...), next), depth+1)...)
	}
	return out
}

// subAgentRow is a sub-agent under the agent that started it: indented, with
// the tree lines that lead to it, its program's logo and its name. It has no
// pane, so a click looks at it over the tab, as Herdr's agents list does.
func (a *App) subAgentRow(c *ui.Context, sub subRow) {
	t := a.T
	term := sub.Term
	peeked := a.overlay == "peek" && a.peek.addr == term.Address
	row := ui.Row(c.Key(term.Address)).Height(26).FillWidth().PaddingX(7).AlignItems(ui.Center).
		Transition(sideAgentTransition)
	a.cardRow(row, 26, peeked)
	row.Cursor(ui.CursorPointer)
	row.Children(func() {
		for _, line := range sub.Lines {
			ui.Box(c).Width(11).Height(26).Center().Children(func() {
				ui.Text(c, line).FontSize(a.fontSize(12)).TextColor(t.Input)
			})
		}
		ui.Box(c).Width(8)
		a.programTile(c, herdr.Program(term), subTileWidth, subTileHeight)
		ui.Box(c).Width(8)
		color := t.Muted
		if peeked {
			color = t.Foreground
		}
		ui.Text(c, terminalName(term, term.Address)).FontSize(a.fontSize(12.5)).TextColor(color).Grow(1).MinWidth(0).SingleLine()
		a.agentStatusEnd(c, subWord(term.Word()))
	})
	if row.Clicked() {
		a.peekTerminal(term.Address)
	}
}

// agentRow is one agent. Under status grouping it is two lines high: the
// name, then the machine it runs on before the project it works in. Project
// grouping keeps the 26 px row, since its header already names both.
func (a *App) agentRow(c *ui.Context, ag *herdr.Agent, project string) {
	t := a.T
	twoLines := a.settings.AgentsGrouping != agentsByProject
	row := ui.Row(c.Key(ag.Address)).FillWidth().Gap(8).AlignItems(ui.Center).
		Transition(sideAgentTransition)
	height := float32(26)
	if twoLines {
		// The tile centers on the whole two-line row, so a row reads as one
		// item: its program beside the name, the project under both. The
		// padding leaves the border its room, so selected and plain rows keep
		// the same content box.
		height = agentRowHeight
		row.Height(agentRowHeight).Padding(1, 7, 1, 7)
	} else {
		row.Height(26).PaddingX(7)
	}
	a.cardRow(row, height, ag.Focused)
	row.Cursor(ui.CursorPointer)
	row.Children(func() {
		a.programTile(c, ag.Program, sideTileWidth, sideTileHeight)
		name := ag.Title
		if name == "" {
			name = ag.SpaceName
			if !strings.HasPrefix(ag.TabName, ag.SpaceName) && ag.TabName != "" && ag.TabName != "1" {
				name += " · " + ag.TabName
			}
		}
		color := t.Foreground
		if ag.Status == "idle" && !ag.Focused {
			color = t.Muted
		}
		if twoLines {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				top := ui.Row(c).Height(agentTitleLine).FillWidth().Gap(8).AlignItems(ui.Center)
				top.Children(func() {
					ui.Text(c, name).FontSize(a.fontSize(12.5)).TextColor(color).Grow(1).MinWidth(0).SingleLine()
				})
				bottom := ui.Row(c).Height(agentMetaLine).FillWidth().Gap(6).AlignItems(ui.Center)
				bottom.Children(func() {
					label := project
					if label == "" {
						label = a.tr("Unknown project")
					}
					// The same chip the project headers use, before the
					// project it works in, so a remote agent reads like a
					// remote project at a glance.
					if ag.Machine != "" {
						a.machineName(c, ag.Machine)
						ui.Text(c, "·").FontSize(a.fontSize(10.5)).TextColor(t.Dim).Shrink(0)
					}
					ui.Text(c, label).FontSize(a.fontSize(10.5)).TextColor(t.Muted).Grow(1).MinWidth(0).SingleLine()
				})
			})
		} else {
			ui.Text(c, name).FontSize(a.fontSize(12.5)).TextColor(color).Grow(1).MinWidth(0).SingleLine()
		}
		// The status mark centers on the whole row, not just its title line.
		a.agentStatusEnd(c, ag.Status)
	})
	if row.Clicked() {
		a.S.FocusPane(ag.Pane)
	}
}

// The two lines of an agent row, and the slot that closes its title line:
// every status closes in the same width, so a row keeps its title's room as
// one word becomes another.
const (
	agentRowHeight float32 = 40
	agentTitleLine float32 = 18
	agentMetaLine  float32 = 14
	agentMarkSlot  float32 = 20
	// agentListInset is the air under the list's last row, between it and the
	// footer's line.
	agentListInset float32 = 6
)

// agentMarkSlot draws one mark in the slot that ends a row, against its right
// edge, where the status sits.
func (a *App) agentMarkSlot(c *ui.Context, mark func()) {
	ui.Box(c).Width(agentMarkSlot).Shrink(0).AlignItems(ui.End).Justify(ui.Center).Children(mark)
}

// agentStatusEnd draws a row's status against its right edge: the small
// marks share one slot, so a row keeps its width from one word to the next,
// while the pill that names itself takes the room it needs.
func (a *App) agentStatusEnd(c *ui.Context, word string) {
	if word == "blocked" {
		a.agentStatus(c, word)
		return
	}
	a.agentMarkSlot(c, func() { a.agentStatus(c, word) })
}

// machineName names the machine an agent runs on, beside its project: a
// server and its name in the dim ink of the line it shares, without the box
// that would take the room of the row. An agent on this computer has none.
func (a *App) machineName(c *ui.Context, name string) {
	t := a.T
	ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
		a.icon(c, "server", 9, t.Dim)
		ui.Text(c, name).FontSize(a.fontSize(10)).TextColor(t.Muted).MaxWidth(92).
			SingleLine().Shrink(1).MinWidth(0)
	})
}

// agentStatus is the working spinner, the Needs you pill, the idle ring or
// the done dot.
func (a *App) agentStatus(c *ui.Context, word string) {
	t := a.T
	switch word {
	case "working":
		a.spinner(c, 12, t.Working)
	case "blocked":
		ui.Box(c).Height(18).PaddingX(6).Radius(5).Center().Background(Alpha(t.Blocked, 0.15)).Children(func() {
			ui.Text(c, a.tr("Needs you")).FontSize(a.fontSize(10.5)).FontWeight(600).TextColor(t.Blocked)
		})
	case "idle":
		ui.Box(c).Size(7, 7).Radius(4).Border(1.5, t.Idle)
	case "done":
		ui.Box(c).Size(7, 7).Radius(4).Background(t.Done)
	}
}

// newSpace starts a space in the home folder of the shown machine.
func (a *App) newSpace() {
	sp, _ := a.S.Active()
	on := ""
	if sp != nil && sp.Machine != nil {
		on = *sp.Machine
	}
	a.newSpaceOn(on)
}

// newSpaceOn starts a space on one machine ("" is this computer).
func (a *App) newSpaceOn(machine string) {
	go func() {
		if _, _, err := a.S.NewSpace("", "", machine, nil); err != nil {
			a.toast(a.tr("Cannot start a space"), err.Error(), "error")
		}
	}()
}

// itoa is fmt.Sprint for small positive numbers.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// machineGroup draws one machine's spaces under its header, once a second
// machine is known.
func (a *App) machineGroup(c *ui.Context, name string, places []*herdr.Space, machines []*herdr.Machine, states map[string]spaceState) sideGroup {
	t := a.T
	var mine []*herdr.Space
	for _, sp := range places {
		if herdr.SpaceMachine(sp) == name {
			mine = append(mine, sp)
		}
	}
	var info *herdr.Machine
	for _, m := range machines {
		if m.Name == name {
			info = m
		}
	}
	connected := name == "" || (info != nil && info.Connected())
	// The dot says whether the machine answers, in the colors the Machines
	// settings page gives the same states. Idle's grey is Dim's own grey, so a
	// connected machine used to look no different from a machine away.
	state := "asleep"
	if name == "" {
		state = "connected"
	}
	if info != nil && info.State != "" {
		state = info.State
	}
	folded := a.foldedMachines[name]
	ready := a.S.MachineReady(name)
	group := sideGroup{height: sideRowHeight, spaces: sideList{nextY: sideRowGap}}
	element := ui.Column(c.Key(sideDrag{Kind: "machine", ID: name})).FillWidth().
		Transition(sideRowTransition)
	open := float32(1)
	if folded {
		open = 0
	}
	progress := element.AnimateTo("fold", open, sideRowMotion)
	group.element = element
	element.Children(func() {
		head := ui.Row(c.Key("header")).Height(sideRowHeight).FillWidth().PaddingX(sideRowPadding).Gap(sideMachineGap).Radius(8).AlignItems(ui.Center)
		group.head = head
		head.Cursor(ui.CursorPointer)
		var plus ui.Element
		head.Children(func() {
			icon := "monitor"
			if name != "" {
				icon = "server"
			}
			a.icon(c, icon, sideMachineIcon, t.Muted)
			label := name
			if label == "" {
				label = a.tr("This computer")
			}
			ui.Text(c, label).FontSize(a.fontSize(12)).FontWeight(500).TextColor(t.Muted).Grow(1).Ellipsis("…")
			if info != nil && info.StopsAtLogout() {
				tip := a.tr("Agents stop when you disconnect. Click for the fix.")
				mark := ui.Box(c).Size(15, 15).Shrink(0).Radius(4).Center().Label(tip).Tooltip(tip).
					Background(Alpha(t.Blocked, 0.15)).Cursor(ui.CursorPointer)
				mark.Children(func() {
					ui.Text(c, "!").FontSize(a.fontSize(10)).FontWeight(700).TextColor(t.Blocked)
				})
				if mark.Clicked() {
					a.settings.Section = "machines"
					a.OpenOverlay("settings")
				}
			}
			if !connected {
				ui.Text(c, a.tr(machineStateText(state))).FontSize(a.fontSize(11)).TextColor(t.Dim)
			} else {
				plus = ui.Box(c).Size(16, 16).Radius(4).Center()
				if plus.Hovered() {
					plus.Background(t.Hover)
				}
				plus.Cursor(ui.CursorPointer)
				plus.Children(func() { a.icon(c, "plus", 11, t.Muted) })
				if plus.Clicked() {
					a.newSpaceOn(name)
				}
			}
			ui.Box(c).Size(6, 6).Radius(3).Background(a.machineStateColor(state))
			chevron := "chevron-down"
			if folded {
				chevron = "chevron-right"
			}
			a.icon(c, chevron, 11, t.Dim)
		})
		// The plus is its own hover surface; light the header only outside it, so
		// the two never stack into a brighter patch.
		if head.Hovered() && !(connected && plus.Hovered()) {
			head.Background(t.Hover)
		}
		if head.Clicked() {
			a.toggleMachine(name)
		}
		// The header drags the whole group; the viewport owns its drop target.
		if name != "" {
			head.Drag(sideDrag{Kind: "machine", ID: name})
		}
		if folded && progress == 0 {
			return
		}
		if len(mine) == 0 && !ready && !connected {
			return
		}
		// The rows sit in a box clipped to the fold, so they leave and come
		// back with the group rather than under the next machine. Building
		// them first measures the tab rows a space holds, so the clip and the
		// groups below follow a space folding its tabs as well.
		panel := ui.Column(c).FillWidth().Shrink(0)
		var content float32
		switch {
		case len(mine) > 0:
			var inner float32
			rows := 0
			panel.Children(func() {
				ui.Box(c).Absolute().Top(sideRowGap).Bottom(sideRowGap).Left(sideTreeGuide).Width(1).Background(t.Border)
				ui.Column(c).FillWidth().Shrink(0).Padding(sideRowGap, 0, 0, sideTreeIndent).Gap(sideRowGap).Children(func() {
					for _, sp := range mine {
						relY := group.spaces.nextY
						item, source, height, folding := a.spaceItem(c, sp, places, states, relY, &group.tabs)
						group.folding = group.folding || folding
						group.spaces.add(item, source, sideDrag{Kind: "space", ID: sp.ID, From: name}, sp.Index, height)
						inner += height
						rows++
					}
				})
			})
			if rows > 0 {
				content = sideRowGap + inner + float32(rows-1)*sideRowGap
			}
		case ready:
			panel.Children(func() {
				ui.Box(c).Absolute().Top(sideRowGap).Bottom(sideRowGap).Left(sideTreeGuide).Width(1).Background(t.Border)
				ui.Column(c).FillWidth().Shrink(0).Padding(sideRowGap, 0, 0, sideTreeIndent).Gap(sideRowGap).Children(func() {
					row := ui.Row(c).Height(sideRowHeight).FillWidth().PaddingX(sideRowPadding).Gap(sideMachineGap).AlignItems(ui.Center).Radius(8)
					if row.Hovered() {
						row.Background(t.Hover)
					}
					row.Cursor(ui.CursorPointer)
					row.Children(func() {
						a.icon(c, "plus", 12, t.Dim)
						ui.Text(c, a.tr("New space there")).FontSize(a.fontSize(12)).TextColor(t.Dim)
					})
					if row.Clicked() {
						a.newSpaceOn(name)
					}
				})
			})
			content = sideRowHeight + sideRowGap
		case connected:
			panel.Children(func() {
				ui.Box(c).Absolute().Top(sideRowGap).Bottom(sideRowGap).Left(sideTreeGuide).Width(1).Background(t.Border)
				ui.Column(c).FillWidth().Shrink(0).Padding(sideRowGap, 0, 0, sideTreeIndent).Gap(sideRowGap).Children(func() {
					ui.Row(c).Height(28).FillWidth().PaddingX(sideRowPadding).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.tr("Loading…")).FontSize(a.fontSize(12)).TextColor(t.Dim)
					})
				})
			})
			content = 28 + sideRowGap
		}
		if content == 0 {
			return
		}
		if progress < 1 {
			panel.Height(progress * content)
			panel.ClipY()
		}
		// The group takes the room the fold shows, so the groups below sit
		// where the panel ends and follow it without a second spring.
		group.height = sideRowHeight + progress*content
		group.folding = group.folding || (folded && progress > 0) || (!folded && progress < 1)
	})
	return group
}

// toggleAgents folds the agents list to its header, or unfolds it, and keeps
// the fold for the next launch.
func (a *App) toggleAgents() {
	a.agentsCollapsed = !a.agentsCollapsed
	a.settings.AgentsCollapsed = a.agentsCollapsed
}

// toggleMachine folds a machine's spaces under its header, or unfolds them,
// and keeps the fold for the next launch.
func (a *App) toggleMachine(name string) {
	if a.foldedMachines[name] {
		delete(a.foldedMachines, name)
	} else {
		a.foldedMachines[name] = true
	}
	a.settings.FoldedMachines = a.foldedMachines
}
