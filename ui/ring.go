package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/casaide/subroutine/compose"
)

// Ring is a group of routines as a thick ring: its likeliest members on the inner
// band, more power on the outer, the group's name in the middle. A held key opens its
// group's ring over the keys; on a wide screen common groups sit docked open beside them.
type Ring struct {
	Cat     string // the group, as its key says it: Logic, Yours, System
	Hue     string
	Close   string // where tapping the middle goes: the composer without the ring
	Segs    []Seg
	Fanned  bool // drawn as the console: circles in a square, big presses in its corners
	Corners []Corner
}

// Seg is one segment of a ring: a press, drawn as an arc band with its label on it.
type Seg struct {
	ID                          string // the routine it presses: flow.each
	Label, Note, URL, Path, Hue string
	X, Y                        float64 // where its label sits
	Outer                       bool
}

const (
	innerMax = 6
	outerMax = 8
)

// ring lays out a group's keys: the first innerMax on the inner band, the next outerMax
// on the outer, each band split evenly with a small gap.
func ring(cat string, keys []compose.Key, url func(compose.Key) string, close string) *Ring {
	var members []compose.Key
	for _, k := range keys {
		if k.Group == cat {
			members = append(members, k)
		}
	}
	if len(members) == 0 {
		return nil
	}
	fns := map[string]int{}
	for _, k := range members {
		fns[k.Fn]++
	}
	r := &Ring{Cat: groupName(cat), Hue: hueOf(cmpHue(members[0])), Close: close}
	inner := members[:min(len(members), innerMax)]
	var outer []compose.Key
	if len(members) > innerMax {
		outer = members[innerMax:min(len(members), innerMax+outerMax)]
	}
	band := func(ks []compose.Key, r0, r1 float64, out bool) {
		n := float64(len(ks))
		for i, k := range ks {
			a0 := -90 + 360*float64(i)/n + 1.5
			a1 := -90 + 360*float64(i+1)/n - 1.5
			if len(ks) == 1 {
				a0, a1 = -90, 269.9
			}
			mid := (a0 + a1) / 2 * math.Pi / 180
			rm := (r0 + r1) / 2
			label := k.Fn
			if fns[k.Fn] > 1 {
				label = k.Cat + "." + k.Fn // disk.list, alert.list: list alone would say nothing
			}
			r.Segs = append(r.Segs, Seg{ID: k.ID, Label: label, Note: k.Note, URL: url(k), Path: arc(r0, r1, a0, a1), Hue: hueOf(cmpHue(k)),
				X: round1(rm * math.Cos(mid)), Y: round1(rm * math.Sin(mid)), Outer: out})
		}
	}
	band(inner, 36, 64, false)
	band(outer, 68, 98, true)
	return r
}

func cmpHue(k compose.Key) string {
	if k.Hue != "" {
		return k.Hue
	}
	return k.Cat
}

// arc is an SVG path for the band between radii r0 and r1 from angle a0 to a1 (degrees).
func arc(r0, r1, a0, a1 float64) string {
	p := func(r, a float64) string {
		rad := a * math.Pi / 180
		return fmt.Sprintf("%.1f %.1f", r*math.Cos(rad), r*math.Sin(rad))
	}
	large := 0
	if a1-a0 > 180 {
		large = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%s A%.0f %.0f 0 %d 1 %s L%s A%.0f %.0f 0 %d 0 %sZ", p(r1, a0), r1, r1, large, p(r1, a1), p(r0, a1), r0, r0, large, p(r0, a0))
	return b.String()
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// Console is the wide screen's standing ring: one group open, its outer band fanned out to
// the panel's edges, and a bank of every group (with how many fit) to open another.
type Console struct {
	Ring *Ring
	Bank []Pill
}

// Pill is one group on the console's bank.
type Pill struct {
	Label, Hue, URL string
	Count           int
	On              bool
}

// console opens the group the person chose, or Logic, with every group that has keys
// here on the bank, in the order their keys first come.
func console(s composeState, keys []compose.Key, press func(compose.Key) string) *Console {
	c := &Console{}
	count := map[string]int{}
	var order []string
	for _, k := range keys {
		if k.Group == "" {
			continue
		}
		if count[k.Group] == 0 {
			order = append(order, k.Group)
		}
		count[k.Group]++
	}
	if len(order) == 0 {
		return nil
	}
	open := s.dock
	if count[open] == 0 {
		open = "logic"
		if count[open] == 0 {
			open = order[0]
		}
	}
	for _, g := range order {
		hue := ""
		for _, k := range keys {
			if k.Group == g {
				hue = hueOf(cmpHue(k))
				break
			}
		}
		c.Bank = append(c.Bank, Pill{Label: groupName(g), Hue: hue, Count: count[g], On: g == open,
			URL: s.keep(func(n *composeState) { n.dock = g }).url()})
	}
	c.Ring = ring(open, keys, press, "")
	if c.Ring != nil {
		var members []compose.Key
		for _, k := range keys {
			if k.Group == open {
				members = append(members, k)
			}
		}
		c.Ring.circles(members, press)
	}
	return c
}

// circles redraws the group as concentric bands of equal weight, as many as its members
// need (6, then 8, then 12), inside the console's square, so the corners stay free for the
// big presses.
func (r *Ring) circles(members []compose.Key, url func(compose.Key) string) {
	members = members[:min(len(members), 30)]
	var bands [][]compose.Key
	for _, n := range bandSizes(len(members)) {
		bands = append(bands, members[:n])
		members = members[n:]
	}
	const in, out, gap = 36.0, 92.0, 3.0
	w := (out - in - gap*float64(len(bands)-1)) / float64(len(bands))
	fns := map[string]int{}
	for _, b := range bands {
		for _, k := range b {
			fns[k.Fn]++
		}
	}
	r.Segs = nil
	for bi, b := range bands {
		r0 := in + float64(bi)*(w+gap)
		r1 := r0 + w
		n := float64(len(b))
		for i, k := range b {
			a0 := -90 + 360*float64(i)/n + 1.2
			a1 := -90 + 360*float64(i+1)/n - 1.2
			if len(b) == 1 {
				a0, a1 = -90, 269.9
			}
			mid := (a0 + a1) / 2 * math.Pi / 180
			rm := (r0 + r1) / 2
			label := k.Fn
			if fns[k.Fn] > 1 {
				label = k.Cat + "." + k.Fn
			}
			r.Segs = append(r.Segs, Seg{ID: k.ID, Label: label, Note: k.Note, URL: url(k), Path: arc(r0, r1, a0, a1), Hue: hueOf(cmpHue(k)),
				X: round1(rm * math.Cos(mid)), Y: round1(rm * math.Sin(mid)), Outer: bi > 0})
		}
	}
	r.Fanned = true
}

// bandSizes splits n members into circles: one up to 8, then two, then three, the inner
// ones smaller (their circles are shorter), never an outer circle of one or two.
func bandSizes(n int) []int {
	switch {
	case n <= 8:
		return []int{n}
	case n <= 20:
		in := n * 2 / 5
		return []int{in, n - in}
	}
	in := n / 4
	mid := (n - in) * 2 / 5
	return []int{in, mid, n - in - mid}
}

// Corner is one of the console's big presses, in a corner of its square: only the
// primary acts (Run, Save) are drawn that big.
type Corner struct {
	Label, URL, Click, Kind, Path string
	X, Y                          float64
}

// corner is the big press filling the square's corner around angle a (degrees).
func corner(label, kind, url, click string, a float64) Corner {
	rad := a * math.Pi / 180
	rm := 116.0
	return Corner{Label: label, Kind: kind, URL: url, Click: click, Path: wedge(97, a-28, a+28),
		X: round1(rm * math.Cos(rad)), Y: round1(rm*math.Sin(rad)) - 4}
}

// edge is how far from the middle the square's side is at angle a (degrees).
func edge(a float64) float64 {
	rad := a * math.Pi / 180
	return 100 / math.Max(math.Abs(math.Cos(rad)), math.Abs(math.Sin(rad)))
}

// wedge is the path from radius r0 out to the square's edge between angles a0 and a1,
// turning the square's corners on the way.
func wedge(r0, a0, a1 float64) string {
	p := func(r, a float64) string {
		rad := a * math.Pi / 180
		return fmt.Sprintf("%.1f %.1f", r*math.Cos(rad), r*math.Sin(rad))
	}
	large := 0
	if a1-a0 > 180 {
		large = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%s A%.0f %.0f 0 %d 1 %s L%s", p(r0, a0), r0, r0, large, p(r0, a1), p(edge(a1), a1))
	for c := math.Floor((a1-45)/90)*90 + 45; c > a0; c -= 90 {
		if c < a1 {
			b.WriteString(" L" + p(edge(c), c))
		}
	}
	fmt.Fprintf(&b, " L%sZ", p(edge(a0), a0))
	return b.String()
}
