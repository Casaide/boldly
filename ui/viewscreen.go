package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/diag"
	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/view"
)

// Viewscreen is the composer's viewscreen: what the picked step (or the last one) gives, drawn by
// what it is, with the next steps exploring it suggests; or, while a value is being given,
// the input for it. It takes the middle of the composer, as the draft's output is its point.
type Viewscreen struct {
	Head   string // the step it shows: list.sort
	Sub    string // what it is: 7 bluetooth
	Tabs   []Tab
	Kind   string // the view drawn: failed, plot, bars, meters, board, table, trace, readout, fields, raw, step, input
	Plot   *Scan
	Bars   []Bar
	Scale  []Tick // meters' scale under the bars
	Board  []Tile
	Table  *Table
	Trace  *Trace
	Number string
	Unit   string
	Fields []Pair
	Raw    string
	Why    string   // why the step failed, or what stops it running
	Notes  []string // what is known that helps fix it
	Tray   []Offer
	Picked *Picked
	Step   *ComposeInfo // the step tab: what it is and does
	Input  *Input
}

// Tab is one view of the screen, or one blank of a step being filled.
type Tab struct {
	Label, URL string
	On         bool
}

// Scan is a plot of signals: the centre is here, further out is weaker.
type Scan struct {
	Rings []ScanRing
	Cut   float64 // the radius of a list.where on this field, or 0
	Marks []ScanMark
}

type ScanRing struct {
	R          float64
	Label      string
	LX, LY     float64
	Fill, Dash bool
}

type ScanMark struct {
	X, Y, R float64
	Label   string
	On      bool // kept by the cut, or no cut
	Picked  bool
	URL     string
}

// Bar is one row of bars or meters.
type Bar struct {
	Label, Text, Level, URL string
	Pct                     float64
	Picked                  bool
}

// Tick is a mark on a meter scale.
type Tick struct {
	Pct   float64
	Label string
	Warn  bool
}

// Tile is one item on a status board.
type Tile struct {
	Label, Reading, State, URL string
	Picked                     bool
}

type Table struct {
	Head []string
	Rows []TableRow
}

type TableRow struct {
	Cells  []string
	URL    string
	Picked bool
}

// Trace is a series as a line in a 600x160 box.
type Trace struct {
	Points   string
	Min, Max string
}

// Offer is a next step the screen suggests.
type Offer struct{ Label, Key, URL, Hue string }

// Picked is an item picked on the screen.
type Picked struct {
	Label string
	Lines []Pair
}

// Input fills a step's blanks from the keys: each blank in turn, a number pad for numbers,
// what is in scope and a verb's choices beside it.
type Input struct {
	Field   string // the blank being filled
	Typing  string // what has been typed so far
	Pad     []Pick // digits, sign, point
	Set     string // takes what was typed
	Erase   string // takes the last character back
	Choices []Pick
	Now     string // its value now, shown until something is typed
}

// screen lays out the viewscreen for the composer's state.
func (u *UI) screen(ctx context.Context, s composeState, seen map[string]routine.Seen, order []string, info *ComposeInfo, problems diag.List) *Viewscreen {
	cat := u.host.Catalog()
	path := s.sel
	if path == "" || path == "start" {
		path = ""
		for i := len(order) - 1; i >= 0; i-- {
			if !strings.Contains(order[i], ".") { // the last top-level step: what it gave, or why it failed
				path = order[i]
				break
			}
		}
		if path == "" && len(order) > 0 {
			path = order[len(order)-1]
		}
		if path == "" && len(s.d.Steps) > 0 { // nothing has run: the last step, as it is
			path = strconv.Itoa(len(s.d.Steps) - 1)
		}
	}
	sc := &Viewscreen{Head: say(s.d, path), Step: info}
	if s.field != "" {
		// The screen keeps showing what the draft gives; the blank's pad, when it takes a
		// number, sits small in a corner over it, and its blanks are the tabs.
		under := s
		under.sel, under.field, under.view, under.typing = "", "", "", ""
		sc = u.screen(ctx, under, seen, order, info, nil) // filling a blank is no problem yet
		sc.Head, sc.Tabs, sc.Tray = say(s.d, s.sel), blanks(s, s.d.Tokens(cat, s.cur)), nil
		if in := u.input(ctx, s, seen); len(in.Pad) > 0 {
			sc.Input = in
		}
		return sc
	}
	if len(s.d.Steps) == 0 || s.view == "examples" {
		sc.Kind, sc.Head = "examples", "examples"
		sc.Board = u.examples(ctx, s)
		sc.Sub = fmt.Sprintf("%d to start from", len(sc.Board))
		if len(s.d.Steps) > 0 {
			sc.Tabs = []Tab{{Label: "back to it", URL: s.keep(func(n *composeState) { n.view = "" }).url()}, {Label: "examples", On: true}}
		}
		return sc
	}
	// What stops it running, as Subroutine says it: the first problem at this step or, with
	// none, in the draft; each fix a press.
	var here diag.List
	for _, p := range problems {
		if p.Step == path || strings.HasPrefix(p.Step, path+".") {
			here = append(here, p)
		}
	}
	if len(here) == 0 && s.sel == "" {
		here = problems
	}
	if len(here) > 0 && s.view != "step" && s.view != "examples" {
		p := here[0]
		sc.Kind, sc.Head, sc.Why, sc.Notes = "problem", say(s.d, p.Step), p.Message, p.Notes
		for _, f := range p.Fixes {
			if f.Field == "" {
				sc.Notes = append(sc.Notes, f.Say)
				continue
			}
			j, _ := json.Marshal(f.Value)
			fix := s.with(func(n *composeState) { n.sel, n.field = f.Step, f.Field })
			sc.Tray = append(sc.Tray, Offer{Label: f.Say, URL: fix.op("op", "set", "j", string(j)), Hue: "hue-value"})
		}
		if len(here) > 1 {
			sc.Sub = fmt.Sprintf("1 of %d problems", len(here))
		}
		for _, v := range []string{"problem", "step", "examples"} {
			sc.Tabs = append(sc.Tabs, Tab{Label: v, On: v == "problem", URL: s.keep(func(n *composeState) { n.view = v }).url()})
		}
		return sc
	}
	x, ran := seen[path]
	if ran && x.Err != nil { // a failure says why, where its picture would be
		sc.Kind, sc.Why = "failed", plainErr(x.Err)
		for _, v := range []string{"failed", "step", "examples"} {
			sc.Tabs = append(sc.Tabs, Tab{Label: v, On: v == cmp.Or(s.view, "failed"), URL: s.keep(func(n *composeState) { n.view = v }).url()})
		}
		if s.view == "step" || s.view == "examples" {
			sc.Kind = s.view
			if s.view == "examples" {
				sc.Board = u.examples(ctx, s)
			}
		}
		return sc
	}
	var pic compose.Picture
	if ran && x.Err == nil && path != "" {
		ent, items := entityAt(cat, s.d, path)
		pic = compose.PictureOf(x.Value, items, ent)
	}
	view := s.view
	if view == "" || view != "step" && !slices.Contains(pic.Views, view) {
		view = cmp.Or(pic.Kind, "step")
	}
	for _, v := range append(slices.Clone(pic.Views), "step", "examples") {
		sc.Tabs = append(sc.Tabs, Tab{Label: v, On: v == view, URL: s.keep(func(n *composeState) { n.view = v }).url()})
	}
	sc.Kind = view
	if view == "step" {
		return sc
	}
	pic = pic.As(view)
	sc.Unit = cmp.Or(pic.Unit, pic.Field)
	pick := func(i int) string { return s.keep(func(n *composeState) { n.item = i + 1 }).url() }
	picked := s.item - 1
	sc.Sub = sub(pic, path, s.d)
	switch pic.Kind {
	case "plot":
		sc.Plot = scan(pic, cutOf(s.d, path, pic.Field), picked, pick)
		sc.Bars, _ = bars(pic.As("bars"), picked, pick) // beside the plot, where there is room
	case "bars", "meters":
		sc.Bars, sc.Scale = bars(pic, picked, pick)
	case "board":
		ent, _ := entityAt(cat, s.d, path)
		for i, m := range pic.Marks {
			sc.Board = append(sc.Board, Tile{Label: m.Label, Reading: view_(ent.Value, m.Item, u), State: level(m.State, pic.Good), URL: pick(i), Picked: i == picked})
		}
	case "table":
		sc.Table = table(pic, picked, pick)
	case "trace":
		sc.Trace = trace(pic.Series)
	case "readout":
		sc.Number = compose.Say(*pic.Number)
	case "fields":
		for _, f := range pic.Fields {
			sc.Fields = append(sc.Fields, Pair{f[0], f[1]})
		}
	case "raw":
		sc.Raw = pic.Raw
	}
	if picked >= 0 && picked < len(pic.Marks) {
		m := pic.Marks[picked]
		p := &Picked{Label: m.Label}
		keys := mapKeys(m.Item)
		slices.Sort(keys)
		for _, k := range keys {
			if v := m.Item[k]; k != "" && fmt.Sprint(v) != m.Label {
				p.Lines = append(p.Lines, Pair{k, short(v)})
			}
		}
		sc.Picked = p
	}
	at := nextGap(path)
	for _, o := range s.d.Offers(cat, path, pic, picked) {
		j, _ := json.Marshal(o.Step)
		c, f, _ := strings.Cut(o.Key, ".")
		sc.Tray = append(sc.Tray, Offer{Label: o.Label, Key: c + "." + f, Hue: hueOf(c),
			URL: s.with(func(n *composeState) { n.cur = at }).op("op", "put", "j", string(j))})
	}
	return sc
}

// view_ is an entity template filled from an item, as a row says it.
func view_(tpl string, item map[string]any, u *UI) string {
	if tpl == "" {
		return ""
	}
	return view.Field(tpl, item, u.opts.Now())
}

// entityAt is what the step at path gives items of, and the field holding them.
func entityAt(cat *routine.Catalog, d compose.Draft, path string) (routine.Entity, string) {
	st := d.Step(path)
	as, _ := st["as"].(string)
	for _, n := range d.Scope(cat, nextGap(path)) {
		if n.Name == as && as != "" {
			ent, _ := cat.Entity(n.Entity)
			return ent, n.Items
		}
	}
	return routine.Entity{}, ""
}

// sub says what the screen shows: 7 bluetooth, of 14 before the cut.
func sub(p compose.Picture, path string, d compose.Draft) string {
	if len(p.Marks) == 0 {
		return ""
	}
	return strconv.Itoa(len(p.Marks)) + " " + map[bool]string{true: "item", false: "items"}[len(p.Marks) == 1]
}

// cutOf is the threshold of a list.where on field right after the step at path, if there is one.
func cutOf(d compose.Draft, path, field string) *float64 {
	st := d.Step(nextGap(path))
	if st["call"] != "list.where" {
		return nil
	}
	w, _ := st["with"].(map[string]any)
	if w["field"] != field {
		return nil
	}
	if v, ok := w["value"].(float64); ok {
		return &v
	}
	return nil
}

const plotR = 140.0

// signalR is how far out a signal sits: -35 dBm at the centre, -100 at the edge.
func signalR(v float64) float64 {
	return plotR * (math.Min(-35, math.Max(-100, v)) + 35) / -65
}

func scan(p compose.Picture, cut *float64, picked int, pick func(int) string) *Scan {
	pl := &Scan{}
	for i, d := range []float64{-100, -90, -70, -50} {
		r := signalR(d)
		pl.Rings = append(pl.Rings, ScanRing{R: r, Fill: i == 0, Dash: i > 0, Label: fmt.Sprintf("%g %s", d, p.Unit), LX: -6, LY: -r - 5})
	}
	if cut != nil {
		pl.Cut = signalR(*cut)
	}
	for i, m := range p.Marks {
		h := fnv.New32a()
		h.Write([]byte(m.Label + fmt.Sprint(m.Item["address"], m.Item["bssid"], m.Item["id"])))
		a := float64(h.Sum32()%360) * math.Pi / 180
		r := signalR(m.Value)
		on := cut == nil || m.Value > *cut
		size := 4.0
		if on {
			size = 7
		}
		pl.Marks = append(pl.Marks, ScanMark{X: round1(r * math.Cos(a)), Y: round1(r * math.Sin(a)), R: size, Label: clip(m.Label, 14), On: on, Picked: i == picked, URL: pick(i)})
	}
	return pl
}

func bars(p compose.Picture, picked int, pick func(int) string) ([]Bar, []Tick) {
	var out []Bar
	var scale []Tick
	for i, m := range p.Marks {
		b := Bar{Label: m.Label, URL: pick(i), Picked: i == picked, Text: reading(m.Value) + cmp.Or(p.Unit, "%")}
		switch p.Kind {
		case "meters":
			b.Pct = math.Max(0, math.Min(100, m.Value))
			b.Level = map[bool]string{true: "crit", false: map[bool]string{true: "warn", false: "ok"}[m.Value >= 80]}[m.Value >= 90]
		default: // a signal as a strength
			b.Pct = 100 * (math.Min(-35, math.Max(-100, m.Value)) + 100) / 65
			b.Level = "ok"
			b.Text = reading(m.Value)
		}
		out = append(out, b)
	}
	if p.Kind == "meters" {
		scale = []Tick{{0, "0", false}, {25, "25", false}, {50, "50", false}, {75, "75", false}, {80, "", true}, {90, "", true}, {100, "100", false}}
	} else {
		scale = []Tick{{0, "-100", false}, {100 * 30 / 65, "-70", false}, {100 * 50 / 65, "-50", false}, {100, "-35", false}}
	}
	return out, scale
}

// level is a state as the board colours it: ok, warn or crit.
func level(state, good string) string {
	switch {
	case state == cmp.Or(good, "ok"):
		return "ok"
	case view.StateOf(state) != "":
		return string(view.StateOf(state))
	case strings.Contains(state, "warn"):
		return "warn"
	}
	return "crit"
}

func table(p compose.Picture, picked int, pick func(int) string) *Table {
	cols := map[string]int{}
	for _, m := range p.Marks {
		for k, v := range m.Item {
			switch v.(type) {
			case string, float64, bool:
				cols[k]++
			}
		}
	}
	names := slices.Collect(func(yield func(string) bool) {
		for k := range cols {
			if !yield(k) {
				return
			}
		}
	})
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(cols[b]-cols[a], strings.Compare(a, b)) })
	names = names[:min(len(names), 4)]
	t := &Table{Head: append([]string{""}, names...)}
	for i, m := range p.Marks {
		row := TableRow{Cells: []string{m.Label}, URL: pick(i), Picked: i == picked}
		for _, n := range names {
			row.Cells = append(row.Cells, short(m.Item[n]))
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func trace(vs []float64) *Trace {
	lo, hi := slices.Min(vs), slices.Max(vs)
	span := hi - lo
	if span == 0 {
		span = 1
	}
	var pts []string
	for i, v := range vs {
		x := 600.0 * float64(i) / math.Max(1, float64(len(vs)-1))
		y := 150 - 140*(v-lo)/span
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y))
	}
	return &Trace{Points: strings.Join(pts, " "), Min: compose.Say(lo), Max: compose.Say(hi)}
}

// blanks are the fields of the step being filled, as tabs: each opens that one.
func blanks(s composeState, toks []compose.Tok) []Tab {
	var out []Tab
	for _, f := range fieldsOf(toks, s.sel) {
		label := f[strings.LastIndex(f, ".")+1:]
		out = append(out, Tab{Label: label, On: f == s.field, URL: s.with(func(n *composeState) { n.sel, n.field = s.sel, f }).url()})
	}
	return out
}

// fieldsOf is the fields of the step at path that take a value, in the order they read;
// holes says only those still empty.
func fieldsOf(toks []compose.Tok, path string, holes ...bool) []string {
	var out []string
	for _, t := range toks {
		if t.Step == path && t.Field != "" && (t.Kind == "hole" || len(holes) == 0) && !slices.Contains(out, t.Field) {
			out = append(out, t.Field)
		}
	}
	return out
}

// input is the keys' side of filling a blank: a pad when a number fits, and what can go there.
func (u *UI) input(ctx context.Context, s composeState, seen map[string]routine.Seen) *Input {
	in := &Input{Field: strings.TrimPrefix(s.field, "with."), Typing: s.typing}
	if e := u.composeEdit(ctx, s, seen); e != nil {
		in.Choices, in.Now = e.Choices, e.Typed
	}
	if !u.takesNumber(s) {
		return in // a name, a word, a choice: the keys and the box fill it
	}
	key := func(k string) Pick {
		return Pick{Label: k, URL: s.keep(func(n *composeState) { n.typing += k }).url()}
	}
	for _, k := range []string{"7", "8", "9", "4", "5", "6", "1", "2", "3", "-", "0", "."} {
		in.Pad = append(in.Pad, key(k))
	}
	if s.typing != "" {
		in.Erase = s.keep(func(n *composeState) { n.typing = n.typing[:len(n.typing)-1] }).url()
		in.Set = s.keep(func(n *composeState) { n.typing = "" }).op("op", "set", "v", s.typing)
	}
	return in
}

func mapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// reading is a number as a reading: whole when big, one place when small.
func reading(v float64) string {
	if math.Abs(v) >= 100 || v == math.Trunc(v) {
		return strconv.FormatFloat(math.Round(v), 'f', -1, 64)
	}
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

// takesNumber is whether the open blank takes only numbers, as its verb declares.
func (u *UI) takesNumber(s composeState) bool {
	verb, _ := s.d.Step(s.sel)["call"].(string)
	name, ok := strings.CutPrefix(s.field, "with.")
	if verb == "" || !ok {
		return false
	}
	for _, p := range u.host.Catalog().Params(verb) {
		if p.Name == name {
			return p.Numeric // only numbers, or a number among other things: a threshold
		}
	}
	return false
}

// examples are the examples whose verbs are all here, each a press that opens it as the draft.
func (u *UI) examples(ctx context.Context, s composeState) []Tile {
	cat := u.host.Catalog()
	var out []Tile
	for _, e := range compose.Examples() {
		if _, bad := cat.LoadEach(map[string][]byte{e.Name + ".cue": e.Source}); len(bad) > 0 {
			continue // it needs a source this Boldly hasn't got
		}
		d, err := compose.FromSource(e.Source)
		if err != nil {
			continue
		}
		out = append(out, Tile{Label: e.Title, Reading: e.About, State: "example",
			URL: s.with(func(n *composeState) {
				n.d, n.cur, n.sel, n.field, n.name = d, strconv.Itoa(len(d.Steps)), "", "", false
			}).url()})
	}
	return out
}
