package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"

	"github.com/casaide/boldly/view"

	"github.com/casaide/subroutine/routine"
)

// maxAlertRows is how many rows the bar shows; the rest are "+N more", which opens the list.
const maxAlertRows = 2

// AlertBar is the alert strip: the first button of the routine placed as the bar.
type AlertBar struct {
	Rows    []view.Item
	More    int
	MoreURL string // the bar routine's list, where every row is
	Total   int    // how many rows there are, shown and not
	Error   string
	Detail  string // the raw error, shown as the Error's tooltip

	// In Focus only critical alerts show; the rest are held, and counted.
	FocusRows  []view.Item
	FocusMore  int
	FocusTotal int
	Held       int
}

// Readout is one live number in the header: the first button of a routine placed as a readout.
type Readout struct {
	Label string
	Value string
	State view.State
}

// Readouts is the header's live numbers, led by how many sources answer and the time.
type Readouts struct {
	Sources   string // "5/5": how many sources answer, of all
	At        string // "09:41"
	SourcesOK bool
	Items     []Readout
}

// liveEvery is how often the bar and readouts are read again for the event stream.
const liveEvery = 5 * time.Second

// placed is the first button of each routine with that place.
func (u *UI) placed(ctx context.Context, place string) []struct {
	r *routine.Routine
	b routine.Button
} {
	set, err := u.routines(ctx)
	if err != nil {
		return nil
	}
	var out []struct {
		r *routine.Routine
		b routine.Button
	}
	for _, r := range set.Placed(place) {
		for _, b := range r.Buttons() {
			if b.Call != "" && u.host.Allowed(ctx, b.Call) {
				out = append(out, struct {
					r *routine.Routine
					b routine.Button
				}{r, b})
				break
			}
		}
	}
	return out
}

// read runs a button and maps its result, for the bar and readouts.
func (u *UI) read(ctx context.Context, b routine.Button) (view.View, error) {
	if ctx.Value(quickKey{}) != nil {
		if v, ok := u.glance(ctx, b); ok {
			return v, nil
		}
	}
	cat := u.host.Catalog()
	vb, _ := cat.Verb(b.Call)
	res, err := u.host.Call(ctx, b.Call, clone(b.With))
	var un *adapter.Unavailable
	if errors.As(err, &un) && un.Last != nil {
		res, err = un.Last, nil // its source is away: what it said last will do for a glance
	}
	if err != nil {
		return view.View{}, err
	}
	ent, _ := cat.Entity(vb.Result)
	v, _ := view.Result(res, vb, ent, u.opts.Now())
	return v, nil
}

type quickKey struct{}

// quickWait is how long the frame waits, all told, on sources that never said anything yet.
const quickWait = 1500 * time.Millisecond

// quick marks ctx for drawing the frame without waiting: reads under it answer with what their
// source last said, and only those never read are asked, for quickWait in all; the source
// count is the last known.
func quick(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithValue(ctx, quickKey{}, true), quickWait)
}

// glance is what b's source last said, as a view, without asking it; false when it never said.
func (u *UI) glance(ctx context.Context, b routine.Button) (view.View, bool) {
	res, _, ok := u.host.Kept(ctx, b.Call, clone(b.With))
	if !ok {
		return view.View{}, false
	}
	cat := u.host.Catalog()
	vb, _ := cat.Verb(b.Call)
	ent, _ := cat.Entity(vb.Result)
	v, _ := view.Result(res, vb, ent, u.opts.Now())
	return v, true
}

func (u *UI) alertBar(ctx context.Context) AlertBar {
	bars := u.placed(ctx, "bar")
	if len(bars) == 0 {
		return AlertBar{}
	}
	// Every bar routine feeds the one bar: raised alerts, what routines told, ...
	var rows []view.Item
	var bar AlertBar
	for _, p := range bars {
		more := Location{Routine: p.r.Name, Button: p.b.ID}.URL()
		v, err := u.read(ctx, p.b)
		if err != nil {
			if bar.Error == "" {
				bar.Error, bar.Detail = p.r.Title+" can't be read right now.", err.Error()
				if bar.MoreURL == "" {
					bar.MoreURL = more
				}
			}
			continue
		}
		if v.Kind == view.KindList && len(v.List.Items) > 0 {
			if len(rows) == 0 {
				bar.MoreURL = more
			}
			rows = append(rows, v.List.Items...)
		}
	}
	if bar.MoreURL == "" {
		bar.MoreURL = Location{Routine: bars[0].r.Name, Button: bars[0].b.ID}.URL()
	}
	if len(rows) > 0 {
		bar.Error, bar.Detail = "", ""
	}
	bar.Total = len(rows)
	focusBar(&bar, rows)
	if len(rows) > maxAlertRows {
		bar.More, rows = len(rows)-maxAlertRows, rows[:maxAlertRows]
	}
	bar.Rows = rows
	return bar
}

func (u *UI) readouts(ctx context.Context) Readouts {
	var out Readouts
	var ok, all int
	if ctx.Value(quickKey{}) != nil {
		ok, all = u.host.SourcesKnown(ctx)
	} else {
		ok, all = u.host.Sources(ctx)
	}
	out.Sources, out.At = fmt.Sprintf("%d/%d", ok, all), u.opts.Now().Format("15:04")
	out.SourcesOK = ok == all
	for _, p := range u.placed(ctx, "readout") {
		ro := Readout{Label: p.b.Title, Value: "–"}
		if v, err := u.read(ctx, p.b); err == nil && v.Card != nil {
			ro.Value, ro.State = v.Card.Value, v.Card.State
		}
		out.Items = append(out.Items, ro)
	}
	return out
}

// events streams the alert bar and the readouts as htmx SSE fragments: event "alerts"
// carries the alert bar's inner HTML, event "readouts" the readouts'. Each is sent when it
// changes.
func (u *UI) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher.Flush()
	ctx := r.Context()
	tick := time.NewTicker(liveEvery)
	defer tick.Stop()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	last := map[string]string{}
	push := func() {
		rctx, cancel := context.WithTimeout(ctx, liveEvery)
		defer cancel()
		u.sendChanged(w, last, "alerts", "alertbar-rows", u.alertBar(rctx))
		u.sendChanged(w, last, "readouts", "readout-items", u.readouts(rctx))
		if set, err := u.routines(rctx); err == nil {
			u.sendChanged(w, last, "stations", "station-readouts", u.stationReadouts(rctx, set))
		}
		flusher.Flush()
	}
	push()
	for {
		select {
		case <-tick.C:
			push()
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-ctx.Done():
			return
		}
	}
}

// sendChanged writes one SSE event whose data is a rendered template, one data: line per
// HTML line, unless it is what was sent last.
func (u *UI) sendChanged(w http.ResponseWriter, last map[string]string, event, tpl string, data any) {
	var buf bytes.Buffer
	if err := u.tpl.ExecuteTemplate(&buf, tpl, data); err != nil {
		log.Printf("ui events: %s: %v", tpl, err)
		return
	}
	if last[event] == buf.String() {
		return
	}
	last[event] = buf.String()
	fmt.Fprintf(w, "event: %s\n", event)
	for _, line := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
		fmt.Fprintf(w, "data: %s\n", line)
	}
	fmt.Fprint(w, "\n")
}

// act runs an act verb and answers with the place it was pressed from, re-rendered.
//
// Form fields: params (the button's JSON params), ask.<param> (what a person filled in),
// label (for the result line) and back (the place to re-render). Only htmx requests are
// accepted: the HX-Request header cannot be set by a cross-site form, so another page cannot
// press buttons here.
func (u *UI) act(w http.ResponseWriter, r *http.Request, verb string) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "actions need an htmx request", http.StatusForbidden)
		return
	}
	if !u.host.Allowed(r.Context(), verb) {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	back, err := url.Parse(r.PostForm.Get("back"))
	if err != nil || !strings.HasPrefix(back.Path, "/") {
		http.Error(w, "bad back location", http.StatusBadRequest)
		return
	}
	loc, ok := parseLocation(strings.Trim(strings.TrimPrefix(back.Path, "/"), "/"), back.Query())
	if !ok {
		http.Error(w, "bad back location", http.StatusBadRequest)
		return
	}
	label := r.PostForm.Get("label")
	flash, res, err := u.invokeResult(r.Context(), verb, label, r.PostForm)
	var undo []view.Button
	if err == nil && label == "Undo" {
		flash = "Undone." // and nothing to undo the undo with
	} else if err == nil {
		if b, ok := u.undo(verb, res); ok {
			undo = append(undo, b)
		}
		if pick := r.PostForm.Get("pick"); pick == verb && label != "" {
			http.SetCookie(w, &http.Cookie{Name: pickCookie + verb, Value: url.QueryEscape(label), Path: "/",
				MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode, HttpOnly: true})
			loc.Picks = picks(r)
			loc.Picks[verb] = label
		}
		if made, ok := u.made(r.Context(), loc, verb, res); ok {
			w.Header().Set("HX-Push-Url", made.URL())
			loc = made
		}
	}
	var problem *Problem
	if errors.Is(err, errNothingEntered) {
		flash, err = "Nothing was entered.", nil
	}
	if errors.Is(err, plugin.ErrChanged) {
		w.Header().Set(changedHeader, "changed") // for a press sent late: see sw.js
	}
	if err != nil {
		pr := u.actProblem(verb, label, err)
		if pr.Link != nil && pr.Link.URL == "" {
			pr.Link.URL = loc.URL()
		}
		flash, problem = "", &pr
	}
	u.location(w, r, loc, flash, problem, undo...)
}

// undo is the button that takes back a press of verb, from what the press returned.
func (u *UI) undo(verb string, res any) (view.Button, bool) {
	cat := u.host.Catalog()
	vb, _ := cat.Verb(verb)
	obj, ok := res.(map[string]any)
	if vb.Undo == nil || !ok || !u.host.Allowed(context.Background(), vb.Undo.Verb) {
		return view.Button{}, false
	}
	if kind, _ := obj["kind"].(string); kind != "" {
		if inner, ok := obj[kind].(map[string]any); ok { // {"kind": "version", "version": {...}}
			obj = inner
		}
	} else if len(obj) == 1 {
		for _, v := range obj {
			if inner, ok := v.(map[string]any); ok { // {"version": {...}}
				obj = inner
			}
		}
	}
	params := map[string]any{}
	for k, tpl := range vb.Undo.Fill {
		if v := view.Field(tpl, obj, u.opts.Now()); v != "" {
			params[k] = v
		}
	}
	return view.Button{Label: "Undo", Verb: vb.Undo.Verb, Params: encode(params)}, true
}

var errNothingEntered = errors.New("nothing was entered")

// made is where to show what an act just made: the item it returns, opened on the first
// button of the same routine that lists that kind of thing ("New list" opens the new list
// under Lists).
func (u *UI) made(ctx context.Context, back Location, verb string, res any) (Location, bool) {
	cat := u.host.Catalog()
	vb, _ := cat.Verb(verb)
	obj, ok := res.(map[string]any)
	ent, known := cat.Entity(vb.Result)
	if vb.Result == "" || !ok || !known {
		return Location{}, false
	}
	if inner, ok := obj[vb.Result].(map[string]any); ok { // {"kind": "note", "note": {...}}
		obj = inner
	}
	id := view.Field(ent.ID, obj, u.opts.Now())
	set, err := u.routines(ctx)
	if id == "" || err != nil || set.Get(back.Routine) == nil {
		return Location{}, false
	}
	for _, b := range u.buttons(ctx, set.Get(back.Routine)) {
		if lv, _ := cat.Verb(b.Call); lv.Tier == "read" && lv.Result == vb.Result && lv.Shape == "list" {
			return Location{Routine: back.Routine, Button: b.ID, Item: id, Audio: -1, Sub: -1}, true
		}
	}
	return Location{}, false
}

func (u *UI) invoke(ctx context.Context, verb, label string, form url.Values) (string, error) {
	flash, _, err := u.invokeResult(ctx, verb, label, form)
	return flash, err
}

// invokeResult presses an act verb and returns its result too.
func (u *UI) invokeResult(ctx context.Context, verb, label string, form url.Values) (string, any, error) {
	vb, ok := u.host.Catalog().Verb(verb)
	if !ok || vb.Tier != "act" {
		return "", nil, fmt.Errorf("%s is not something to press", verb)
	}
	params := map[string]any{}
	if s := form.Get("params"); s != "" {
		if err := json.Unmarshal([]byte(s), &params); err != nil {
			return "", nil, fmt.Errorf("params: %w", err)
		}
	}
	for k, vs := range form {
		name, ok := strings.CutPrefix(k, "ask.")
		if !ok {
			continue
		}
		answer := strings.TrimSpace(vs[0])
		if answer == "" {
			return "", nil, errNothingEntered
		}
		if sl, err := u.host.Catalog().Slot(verb, name); err == nil && sl.Kind == "string" {
			params[name] = answer // "3" stays the text "3"
		} else {
			params[name] = typed(answer)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := u.host.Call(ctx, verb, params)
	if err != nil {
		return "", nil, err
	}
	if label == "" {
		label = vb.Title
	}
	if answers := asked(form); len(answers) == 1 && !strings.Contains(label, "·") {
		label += " · " + answers[0] // "Add · Candles": the note says what was entered
	}
	return "Done: " + label, res, nil
}

// asked are the answers typed into a press, in no particular order.
func asked(form url.Values) []string {
	var out []string
	for k, vs := range form {
		if strings.HasPrefix(k, "ask.") && len(vs) > 0 && strings.TrimSpace(vs[0]) != "" {
			out = append(out, strings.TrimSpace(vs[0]))
		}
	}
	return out
}

// typed reads an answer as a number when it is one, so an int param takes "8".
func typed(s string) any {
	var n json.Number
	if err := json.Unmarshal([]byte(s), &n); err == nil {
		if i, err := n.Int64(); err == nil {
			return i
		}
		if f, err := n.Float64(); err == nil {
			return f
		}
	}
	return s
}
