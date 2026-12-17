package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// rebuildCostBackend answers the few model reads the sidebar rows make, for a
// frame-cost check with no core process behind it.
type rebuildCostBackend struct {
	Backend
}

func (rebuildCostBackend) SpaceName(sp *herdr.Space) string { return sp.Name }
func (rebuildCostBackend) GitOf(*herdr.Space) herdr.GitStat { return herdr.GitStat{} }
func (rebuildCostBackend) Panes(string) []herdr.PaneInfo    { return nil }
func (rebuildCostBackend) MachineReady(string) bool         { return false }

// TestSidebarRebuildsKeepFrameCostFlat guards against per-frame UI state that
// MyGo keeps until the window closes: binding a fresh ui.Handle to a row every
// build appends a reference to the engine, so each rebuild scans all earlier
// ones. A working agent's spinner keeps frames coming while it runs, which
// turned that growth into steadily slower frames and an apparent hang.
func TestSidebarRebuildsKeepFrameCostFlat(t *testing.T) {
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

	const warmup, frames, window = 20, 400, 50
	for i := 0; i < warmup; i++ {
		tt.Frame()
	}
	durations := make([]time.Duration, frames)
	for i := range durations {
		start := time.Now()
		tt.Frame()
		durations[i] = time.Since(start)
	}
	median := func(ds []time.Duration) time.Duration {
		sorted := append([]time.Duration(nil), ds...)
		slices.Sort(sorted)
		return sorted[len(sorted)/2]
	}
	first := median(durations[:window])
	last := median(durations[frames-window:])
	ratio := float64(last) / float64(first)
	if ratio > 1.5 {
		t.Fatalf("sidebar frames slowed as they rebuilt: first median %v, last median %v (%.2fx)", first, last, ratio)
	}
}
