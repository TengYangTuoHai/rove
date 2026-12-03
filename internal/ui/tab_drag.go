package ui

import "github.com/egoist/mygo/ui"

// tabDrag is a tab pill being dragged: its tab, for the drop, and the place
// it shows in now.
type tabDrag struct {
	ID    string
	Index int
}

// tabSlot is where a tab pill was drawn: its middle, in the tab list's own
// coordinates, where a release reports itself.
type tabSlot struct {
	ID     string
	Index  int
	Middle float32
}

// tabSlots reads the pills' boxes as the tab list builds them, then turns a
// release over the list into the tab's new place, counting the pills whose
// middle the pointer passed, as the sidebar's reorder does.
type tabSlots struct {
	origin float32
	slots  []tabSlot
}

func (t *tabSlots) add(id string, index int, box ui.Rect) {
	t.slots = append(t.slots, tabSlot{ID: id, Index: index, Middle: box.X + box.W/2 - t.origin})
}

// update commits a dropped pill's new place: the tab's index in the list,
// counting from one as Session.MoveTab takes it.
func (t tabSlots) update(c *ui.Context, list ui.Element, move func(id string, index int)) {
	release := ui.Local(list, "tab-release", func() float32 { return 0 })
	list.ObserveInput(func(ev ui.InputEvent) {
		// A drop exposes the value, not where it was let go: keep the last
		// release in the list before the drop asks for it.
		if ev.Kind == ui.InputPointerUp && ev.Button == 0 && !ev.Canceled {
			*release = ev.X
		}
	})
	d, dropped := ui.Drop[tabDrag](list)
	if !dropped || len(t.slots) == 0 {
		return
	}
	to := 0
	for _, slot := range t.slots {
		if slot.ID != d.ID && *release > slot.Middle {
			to++
		}
	}
	// Every pill before the pointer keeps its place; the dragged tab takes
	// the next one.
	if index := to + 1; index != d.Index {
		move(d.ID, index)
	}
}
