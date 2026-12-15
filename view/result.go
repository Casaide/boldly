package view

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/casaide/subroutine/routine"
)

// Result maps a verb's result (decoded JSON) onto the verb's shape, using its entity's field
// map. It also returns the result's objects, in the order drawn, for item lookups.
func Result(res any, vb routine.Verb, ent routine.Entity, now time.Time) (View, []map[string]any) {
	at := res
	if vb.Items != "" {
		at, _ = Lookup(res, vb.Items)
	}
	switch vb.Shape {
	case "tasks":
		objs := objects(at)
		t := &Tasks{Items: []Task{}}
		for _, o := range objs {
			done, _ := Lookup(o, ent.Done)
			label, group := Field(ent.Label, o, now), Field(ent.Group, o, now)
			t.Items = append(t.Items, Task{ID: Field(ent.ID, o, now), Label: label, Sub: newSub(label, Field(ent.Sub, o, now), group),
				Done: set(done), Group: group})
		}
		groups := map[string]bool{}
		for _, it := range t.Items {
			groups[it.Group] = true
		}
		if len(groups) < 2 { // one group says nothing
			for i := range t.Items {
				t.Items[i].Group = ""
			}
		}
		return View{Kind: KindTasks, Tasks: t}, objs
	case "card", "document":
		o, _ := at.(map[string]any)
		if o == nil {
			o = map[string]any{}
		}
		kind := KindCard
		if vb.Shape == "document" {
			kind = KindDocument
		}
		return View{Kind: kind, Card: CardOf(o, ent, now)}, []map[string]any{o}
	case "chart":
		o, _ := at.(map[string]any)
		return View{Kind: KindChart, Chart: chartOf(o)}, nil
	case "video":
		o, _ := at.(map[string]any)
		return View{Kind: KindVideo, Video: &Video{Title: Field("title", o, now), Src: Field("src", o, now), Poster: Field("poster", o, now)}}, nil
	}
	objs := objects(at)
	l := &List{Items: []Item{}}
	for _, o := range objs {
		l.Items = append(l.Items, ItemOf(o, ent, now))
	}
	if t, ok := Lookup(res, "total"); ok {
		if n, ok := t.(float64); ok && int(n) > len(l.Items) {
			l.Total = int(n)
		}
	}
	return View{Kind: KindList, List: l}, objs
}

// ItemOf is one object as a list row.
func ItemOf(o map[string]any, ent routine.Entity, now time.Time) Item {
	label := Field(ent.Label, o, now)
	return Item{ID: Field(ent.ID, o, now), Label: label, Sub: newSub(label, Field(ent.Sub, o, now), ""),
		Value: Field(ent.Value, o, now), State: StateOf(Field(ent.State, o, now)), Dim: Field(ent.Dim, o, now) != "" && Field(ent.Dim, o, now) != "no",
		Image: Field(ent.Image, o, now), Fixed: ent.Fixed}
}

// CardOf is one object at a glance.
func CardOf(o map[string]any, ent routine.Entity, now time.Time) *Card {
	c := &Card{Title: Field(ent.Label, o, now), Sub: Field(ent.Sub, o, now), Value: Field(ent.Value, o, now),
		State: StateOf(Field(ent.State, o, now)), Image: Field(ent.Image, o, now), Text: Field(ent.Text, o, now)}
	for _, r := range ent.Rows {
		// Said once: a row repeating what the card already shows large ("2024" as the year
		// under a hero 2024) goes.
		if r.When != "" && Field(r.When, o, now) == "" {
			continue // not a row for this kind of thing
		}
		if v := Field(r.Field, o, now); v != "" && v != c.Value && v != c.Sub && v != c.Title {
			c.Rows = append(c.Rows, Row{Label: r.Label, Value: v})
		}
	}
	if ent.Pairs != "" {
		pairs, _ := Lookup(o, ent.Pairs)
		for _, p := range objects(pairs) {
			bad, _ := Lookup(p, "bad")
			c.Rows = append(c.Rows, Row{Label: Field("label", p, now), Value: Field("value", p, now), Normal: Field("normal", p, now), Bad: set(bad)})
		}
	}
	return c
}

func objects(v any) []map[string]any {
	l, _ := v.([]any)
	out := make([]map[string]any, 0, len(l))
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// maxLines is how many lines a chart draws and names.
const maxLines = 4

// chartOf reads a chart: {unit, times, dimensions: [{name, values}], stacked}. Lines that
// never move are dropped, the biggest come first (by mean), at most maxLines; a stacked
// chart leads with the total.
func chartOf(o map[string]any) *Chart {
	c := &Chart{Unit: Field("unit", o, time.Time{})}
	times, _ := o["times"].([]any)
	for _, t := range times {
		if n, ok := num(t); ok {
			c.Times = append(c.Times, int64(n))
		}
	}
	dims, _ := o["dimensions"].([]any)
	var lines []Line
	for _, d := range objects(dims) {
		var vals []float64
		raw, _ := d["values"].([]any)
		for _, x := range raw {
			n, _ := num(x)
			vals = append(vals, n)
		}
		lines = append(lines, Line{Name: Field("name", d, time.Time{}), Values: vals})
	}
	if stacked, _ := o["stacked"].(bool); stacked && len(lines) > 1 {
		total := Line{Name: "total", Values: make([]float64, len(c.Times))}
		for _, l := range lines {
			for i := range min(len(l.Values), len(total.Values)) {
				total.Values[i] += l.Values[i]
			}
		}
		defer func() { c.Lines = append([]Line{total}, c.Lines...)[:min(len(c.Lines)+1, maxLines)] }()
	}
	lines = slices.DeleteFunc(lines, func(l Line) bool { return mean(l.Values) == 0 })
	slices.SortStableFunc(lines, func(a, b Line) int { return cmp.Compare(mean(b.Values), mean(a.Values)) })
	c.Lines = lines[:min(len(lines), maxLines)]
	return c
}

func mean(vs []float64) float64 {
	sum := 0.0
	for _, v := range vs {
		sum += math.Abs(v)
	}
	if len(vs) == 0 {
		return 0
	}
	return sum / float64(len(vs))
}

// Bytes is a byte count for people: "172 GB".
func Bytes(n int64) string {
	f := float64(n)
	for _, u := range []string{"B", "KB", "MB", "GB", "TB"} {
		if f < 1000 || u == "TB" {
			if f >= 100 || u == "B" {
				return strings.TrimSpace(fmtF("%.0f", f)) + " " + u
			}
			return fmtF("%.3g", f) + " " + u
		}
		f /= 1000
	}
	return ""
}

// newSub is a row's second line less what the row already says: its label, at the end of a
// path ("Lists/Christmas" under "Christmas" is "Lists"), or the heading it sits under.
func newSub(label, sub, group string) string {
	switch {
	case sub == label || sub == group:
		return ""
	case strings.HasSuffix(sub, "/"+label):
		return strings.TrimSuffix(sub, "/"+label)
	}
	return sub
}
