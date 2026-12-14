package rex

import (
	"context"
	"math"
	"testing"
	"time"
)

// TestFindBorder checks the layout walk the divider drag depends on, without a
// server: the split that divides two blocks, which side each is on, and which
// way the border runs.
func TestFindBorder(t *testing.T) {
	// left | (top / bottom)
	layout := &Layout{
		Rect: [4]float64{0, 0, 1, 1},
		Split: &Split{
			Direction: "horizontal",
			Ratio:     0.5,
			Before:    &Layout{Block: "left"},
			After: &Layout{
				Rect: [4]float64{0.5, 0, 0.5, 1},
				Split: &Split{
					Direction: "vertical",
					Ratio:     0.5,
					Before:    &Layout{Block: "top"},
					After:     &Layout{Block: "bottom"},
				},
			},
		},
	}
	cases := []struct {
		name      string
		one, two  string
		direction string
		flip      bool
		ok        bool
	}{
		{"left beside top is a column border", "left", "top", "horizontal", false, true},
		{"the other way round flips", "top", "left", "horizontal", true, true},
		{"top over bottom is a row border", "top", "bottom", "vertical", false, true},
		{"bottom under top flips", "bottom", "top", "vertical", true, true},
		{"left beside bottom is a column border", "left", "bottom", "horizontal", false, true},
		{"two blocks with no border", "left", "left", "", false, false},
		{"one that is not there", "left", "missing", "", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, flip, ok := findBorder(layout, tc.one, tc.two)
			if ok != tc.ok {
				t.Fatalf("ok %v, want %v", ok, tc.ok)
			}
			if !ok {
				return
			}
			if d != tc.direction {
				t.Errorf("direction %q, want %q", d, tc.direction)
			}
			if flip != tc.flip {
				t.Errorf("flip %v, want %v", flip, tc.flip)
			}
		})
	}
}

// TestSetWeightsResizesTheServer is the end-to-end test of a divider drag: split
// a window, drag the border, and read the new ratio back from the server.
func TestSetWeightsResizesTheServer(t *testing.T) {
	c := live(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, block := ownSession(t, c)
	if _, err := c.Attach(ctx, session); err != nil {
		t.Fatal(err)
	}
	made, err := c.Split(ctx, session, block, "horizontal", "after", 0.5, BlockNode(FlavorShell))
	if err != nil {
		t.Fatal(err)
	}
	if len(made.BlockIDs) != 1 {
		t.Fatalf("split made %d blocks", len(made.BlockIDs))
	}
	view, err := c.View(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	before := firstRatio(t, view)
	if math.Abs(before-0.5) > 0.2 {
		t.Fatalf("the split started at %v, want about 0.5", before)
	}
	// Move the border a quarter of the way, which the view must show.
	want := 0.3
	err = c.CallInto(ctx, "session.resize_pane", map[string]any{
		"session_id":      session,
		"direction":       "horizontal",
		"before_block_id": made.AnchorID,
		"after_block_id":  made.BlockIDs[0],
		"ratio":           want,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	view, err = c.View(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	got := firstRatio(t, view)
	if math.Abs(got-want) > 0.02 {
		t.Fatalf("the ratio is %v after resizing to %v", got, want)
	}
	// The blocks the model reads must match where the layout puts them.
	if made.AnchorID != block {
		t.Errorf("anchor is %q, want the block it split, %q", made.AnchorID, block)
	}
}

// firstRatio is the ratio of a view's first split.
func firstRatio(t *testing.T, view *View) float64 {
	t.Helper()
	for _, w := range view.Windows {
		for _, layer := range w.Layers {
			if l := layer.Layout; l != nil && l.Split != nil {
				return l.Split.Ratio
			}
		}
	}
	t.Fatal("the view has no split")
	return 0
}
