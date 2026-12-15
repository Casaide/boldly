package main

import (
	"testing"
	"time"

	"github.com/casaide/boldly/examples/interfaces/boldly"
	"github.com/casaide/boldly/examples/interfaces/internal/served"
)

// The panel is black and white, the dry basil is inverted, and it is only redrawn when
// what it shows changes.
func TestPanel(t *testing.T) {
	c := boldly.Client{URL: served.Start(t, "../../..")}
	v, err := c.Look("plant.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	img := Draw(v, time.Date(2026, 12, 15, 19, 58, 0, 0, time.UTC))
	if b := img.Bounds(); b.Dx() != 296 || b.Dy() != 128 || len(img.Palette) != 2 {
		t.Fatalf("not a 296x128 1-bit panel: %v, %d colours", b, len(img.Palette))
	}
	// Basil's row (y 34-52) is black behind its letters; Fern's (54-72) is white.
	if img.ColorIndexAt(2, 40) != 1 || img.ColorIndexAt(2, 60) != 0 {
		t.Fatal("the dry basil isn't the one inverted")
	}
	before := key(v)
	again, _ := c.Look("plant.list", nil)
	if key(again) != before {
		t.Fatal("nothing changed, but it would redraw")
	}
	if err := c.Run("plant.water", map[string]any{"id": "basil"}); err != nil {
		t.Fatal(err)
	}
	after, _ := c.Look("plant.list", nil)
	if key(after) == before {
		t.Fatal("basil was watered, but it wouldn't redraw")
	}
}
