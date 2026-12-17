package ui

import (
	"fmt"
	"runtime"
	"testing"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// rebuildCostBackend answers the few model reads the sidebar rows make, for a
// rebuild check with no core process behind it.
type rebuildCostBackend struct {
	Backend
}

func (rebuildCostBackend) SpaceName(sp *herdr.Space) string { return sp.Name }
func (rebuildCostBackend) GitOf(*herdr.Space) herdr.GitStat { return herdr.GitStat{} }
func (rebuildCostBackend) Panes(string) []herdr.PaneInfo    { return nil }
func (rebuildCostBackend) MachineReady(string) bool         { return false }

// liveHeap returns the heap still held after collecting garbage. Keeping tt
// alive across the reads is what keeps the window's state, and anything it
// retained, from being collected as dead before it is measured.
func liveHeap(tt *myui.Tester) uint64 {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	runtime.KeepAlive(tt)
	return ms.HeapAlloc
}

// TestSidebarRebuildsDoNotRetainBindings guards against per-frame UI state
// that MyGo keeps until the window closes: binding a fresh ui.Handle to a row
// every build appends a reference to the engine, so rebuilds retain more and
// more objects. A working agent's spinner keeps frames coming while it runs,
// which turned that growth into steadily slower frames and an apparent hang.
func TestSidebarRebuildsDoNotRetainBindings(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.S = rebuildCostBackend{}
	places := make([]*herdr.Space, 120)
	for i := range places {
		places[i] = &herdr.Space{
			ID:   fmt.Sprintf("sp-%d", i),
			Name: fmt.Sprintf("space %d", i),
			Tabs: []*herdr.Tab{
				{ID: fmt.Sprintf("t-%d-a", i), Name: "alpha"},
				{ID: fmt.Sprintf("t-%d-b", i), Name: "beta"},
				{ID: fmt.Sprintf("t-%d-c", i), Name: "gamma"},
			},
		}
	}
	machines := []*herdr.Machine{{Name: "gpu", State: "connected"}}
	tt := myui.NewTester(func(c *myui.Context) {
		app.spaceItems(c, places, machines, nil)
	}, 300, 800)

	for i := 0; i < 100; i++ {
		tt.Frame()
	}
	before := liveHeap(tt)
	for i := 0; i < 400; i++ {
		tt.Frame()
	}
	after := liveHeap(tt)
	if growth := int64(after) - int64(before); growth > 4<<20 {
		t.Fatalf("repeated sidebar rebuilds retained %.1f MiB of heap", float64(growth)/(1<<20))
	}
}
