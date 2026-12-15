package ui

import (
	"testing"

	"github.com/casaide/boldly/view"
)

// A chart's numbers read as numbers: never "6.11e+03".
func TestPlotNumbers(t *testing.T) {
	for in, want := range map[float64]string{6110: "6,110", 10234.5: "10,235", 1234567: "1,234,567", 87.3: "87.3", 5.423: "5.42", 0.5: "0.5", 44: "44", 0: "0"} {
		if got := readable(in); got != want {
			t.Errorf("readable(%v) = %q, want %q", in, got, want)
		}
	}
	p := plot(&view.Chart{Unit: "MiB", Lines: []view.Line{{Name: "used", Values: []float64{5000, 6110}}}})
	if p.Max != "6,110" || p.Lines[0].Last != "6,110" {
		t.Errorf("plot = %q %q", p.Max, p.Lines[0].Last)
	}
}

// A note's inline Markdown in a row's label reads as text, not as asterisks.
func TestInline(t *testing.T) {
	for in, want := range map[string]string{
		"**Ana:** fix the fan":          "<b>Ana:</b> fix the fan",
		"see [[House/Boiler]] & `make`": "see House/Boiler &amp; <code>make</code>",
		"a [link](http://x) <b>":        "a link &lt;b&gt;",
		"2 * 3 = 6":                     "2 * 3 = 6",
	} {
		if got := string(inline(in)); got != want {
			t.Errorf("inline(%q) = %q, want %q", in, got, want)
		}
	}
}
