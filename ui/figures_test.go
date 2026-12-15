package ui

import "testing"

// A chart's readout is its last value in three figures, and never in e-notation: 15200 MiB
// of RAM reads 15200, not 1.52e+04.
func TestFigures(t *testing.T) {
	for in, want := range map[float64]string{48.137: "48.1", 0.5: "0.5", 15203.7: "15204", 999.4: "999", 7: "7"} {
		if got := figures(in); got != want {
			t.Errorf("figures(%v) = %q, want %q", in, got, want)
		}
	}
}
