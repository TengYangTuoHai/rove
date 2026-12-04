package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// tabGap is the tab list's gap between pills, as tabList sets it: the animated
// targets pack the previewed order by it.
const tabGap float32 = 3

var tabMotion = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond}}

// tabTransition brings a new pill in and takes a closed one out: it collapses
// along the row as the other pills spring aside, on the same spring. Height is
// the only layout change it animates, which the pills keep; positions are the
// drag's own spring, and a pill's width follows the layout at once so that the
// close button coming or going never squeezes its label on the way.
var tabTransition = ui.ElementTransition{
	Height:    true,
	Animation: &tabMotion,
	Enter:     &ui.Motion{Collapse: true, Opacity: 0},
	Exit:      &ui.Motion{Collapse: true, Opacity: 0},
}

// tabDrag is a tab pill being dragged: its tab, for the drop, and the place
// it shows in now.
type tabDrag struct {
	ID    string
	Index int
}

// tabSlot is where a tab pill was drawn: its box in the tab list's own
// coordinates, where a release reports itself. Transforms never change these
// slots, so letting a pill move out from under the pointer cannot change the
// insertion position again.
type tabSlot struct {
	// Handles, not build values: these pills outlive the pass that made them.
	element ui.Handle
	ID      string
	x       float32
	width   float32
	middle  float32
}

// tabSlots reads the pills' boxes as the tab list builds them, then turns a
// release over the list into the tab's new place, counting the pills whose
// middle the pointer passed, as the sidebar's reorder does.
type tabSlots struct {
	origin float32
	slots  []tabSlot
}

func (t *tabSlots) add(element ui.Handle, id string, box ui.Rect) {
	x := box.X - t.origin
	t.slots = append(t.slots, tabSlot{
		element: element,
		ID:      id,
		x:       x,
		width:   box.W,
		middle:  x + box.W/2,
	})
}

// destination counts the pills whose original midpoints the pointer crossed,
// excluding the source: the place the dragged tab takes among the others.
func (t tabSlots) destination(d tabDrag, x float32) (int, bool) {
	found := false
	to := 0
	for _, slot := range t.slots {
		if slot.ID == d.ID {
			found = true
			continue
		}
		if x > slot.middle {
			to++
		}
	}
	return to, found
}

// animate springs the pills to their slots: the dragged tab's insertion place
// while a drop is live, the canonical order otherwise. A pill's target is its
// position in the list's scroll content, so scrolling moves the row under the
// animation rather than retargeting it.
func (t tabSlots) animate(c *ui.Context, scroll float32, d tabDrag, to int, preview bool) {
	order := t.slots
	if preview {
		order = slices.Clone(t.slots)
		from := slices.IndexFunc(order, func(slot tabSlot) bool { return slot.ID == d.ID })
		if from < 0 {
			return
		}
		slot := order[from]
		order = slices.Delete(order, from, from+1)
		order = slices.Insert(order, to, slot)
	}
	x := float32(0)
	if len(t.slots) > 0 {
		x = t.slots[0].x + scroll
	}
	for _, slot := range order {
		// Animate absolute content coordinates. When a drop changes the real
		// order, the new layout baseline is subtracted immediately while the
		// keyed animation retains its current position and velocity. A pill
		// without a measured width yet, on the first pass or unfolding in,
		// starts at its layout place and leaves the others' slots untouched.
		if slot.width > 0 {
			element := c.Resolve(slot.element)
			shown := element.AnimateTo("tab-x", x, tabMotion)
			element.Translate(shown-(slot.x+scroll), 0)
		}
		x += slot.width + tabGap
	}
}

// tabRelease is where a press let go in the list: capture it when it happens,
// since a drop exposes the value, not where it was released.
type tabRelease struct {
	x     float32
	valid bool
}

// update commits a dropped pill's new place: the tab's index in the list,
// counting from one as Session.MoveTab takes it.
func (t tabSlots) update(c *ui.Context, list ui.Element, scroll *ui.ScrollState, move func(id string, index int)) {
	release := ui.Local(list, "tab-release", func() tabRelease { return tabRelease{} })
	list.ObserveInput(func(ev ui.InputEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.InputPointerDown:
			release.valid = false
		case ui.InputPointerUp:
			// Keep the last release in the list before the drop asks for it.
			release.x, release.valid = ev.X, !ev.Canceled
		}
	})
	x, _, _ := list.PointerPosition()
	d, over := ui.DragOver[tabDrag](list)
	dropped, drop := ui.Drop[tabDrag](list)
	if drop {
		d, x, over = dropped, release.x, release.valid
		release.valid = false
	}

	to, valid := 0, false
	if over {
		to, valid = t.destination(d, x)
	}
	t.animate(c, scroll.X, d, to, valid)
	// Every pill before the pointer keeps its place; the dragged tab takes
	// the next one.
	if drop && valid {
		if index := to + 1; index != d.Index {
			move(d.ID, index)
		}
	}
}
