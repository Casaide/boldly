package ui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/view"
)

// itemRoutines are the presses a person made for items of an entity: each routine of theirs
// that is on it, run with the item it is pressed on.
func (u *UI) itemRoutines(ctx context.Context, entity, title, id string) []view.Button {
	set, err := u.routines(ctx)
	if err != nil || entity == "" {
		return nil
	}
	var out []view.Button
	for _, r := range set.All() {
		if r.On != entity || r.Item == "" || !sees(ctx, r) {
			continue
		}
		if r.Place == "collection" { // a toggle: on it, or not
			ids, err := r.Ids(ctx, nil, u.host)
			out = append(out, collectionPress(r.Name, r.Title, r.CanRemove(), ids, err, id, title))
			continue
		}
		if f := set.Get(r.Until); f != nil && f.Place == "filter" && f.On == entity && sees(ctx, f) {
			if ids, err := f.Ids(ctx, nil, u.host); err == nil && slices.Contains(ids, id) {
				out = append(out, view.Button{Label: "On " + f.Title, Run: r.Name, Disabled: true, Why: "done"})
				continue
			}
		}
		out = append(out, view.Button{Label: r.Title, Run: r.Name, Done: r.Title + " · " + title})
	}
	return out
}

// pressedButton is the button of a place, as the person asking sees it.
func (u *UI) pressedButton(ctx context.Context, loc Location) (routine.Button, bool) {
	set, err := u.routines(ctx)
	if err != nil {
		return routine.Button{}, false
	}
	rt := set.Get(loc.Routine)
	if rt == nil {
		return routine.Button{}, false
	}
	for _, b := range u.buttons(ctx, rt) {
		if b, _ := u.asList(ctx, b); b.ID == loc.Button && b.Call != "" {
			return b, true
		}
	}
	return routine.Button{}, false
}

// runPress runs a routine pressed on the item open at back, then shows that place again
// with a note of what was done.
func (u *UI) runPress(w http.ResponseWriter, r *http.Request, name string) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "presses need an htmx request", http.StatusForbidden)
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
	loc, ok := parseLocation(strings.Trim(back.Path, "/"), back.Query())
	if !ok || loc.Item == "" {
		http.Error(w, "a press on an item needs the item", http.StatusBadRequest)
		return
	}
	name, op, _ := strings.Cut(name, "/")
	set, err := u.routines(r.Context())
	var rt *routine.Routine
	if err == nil {
		rt = set.Get(name)
	}
	if rt == nil || rt.Item == "" || !sees(r.Context(), rt) || (rt.Place == "collection") != (op == "add" || op == "remove") || (op != "" && rt.Place != "collection") {
		http.Error(w, "no such press", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	b, ok := u.pressedButton(ctx, loc)
	if !ok {
		http.Error(w, "bad back location", http.StatusBadRequest)
		return
	}
	cat := u.host.Catalog()
	vb, _ := cat.Verb(b.Call)
	if vb.Result != rt.On {
		http.Error(w, fmt.Sprintf("%s is pressed on %s, not %s", rt.Title, rt.On, vb.Result), http.StatusBadRequest)
		return
	}
	obj, err := u.itemObject(ctx, b, loc)
	if err != nil {
		u.location(w, r, loc, "", &Problem{Summary: "That item is gone.", Detail: err.Error()})
		return
	}
	ent, _ := cat.Entity(vb.Result)
	label := view.Field(ent.Label, obj, u.opts.Now())
	flash := "Done: " + rt.Title + " · " + label
	run := func() error { return rt.Run(ctx, map[string]any{rt.Item: obj}, u.host) }
	switch op {
	case "add":
		flash, run = "On "+rt.Title+" · "+label, func() error { return rt.Add(ctx, obj, u.host) }
	case "remove":
		flash, run = "Off "+rt.Title+" · "+label, func() error { return rt.Remove(ctx, obj, u.host) }
	}
	var problem *Problem
	if err := run(); err != nil {
		flash, problem = "", &Problem{Summary: rt.Title + " didn't finish.", Detail: err.Error()}
	}
	u.location(w, r, loc, flash, problem)
}

// filterChips are the person's filter routines for the items a list verb gives, when it can
// be asked for some items by id: one chip each, which narrows the list or, on, lets it go.
func (u *UI) filterChips(ctx context.Context, vb routine.Verb, loc Location) []Chip {
	if !takesIDs(u.host.Catalog(), vb.ID) {
		return nil
	}
	set, err := u.routines(ctx)
	if err != nil {
		return nil
	}
	var out []Chip
	for _, r := range append(set.Placed("filter"), set.Placed("collection")...) {
		if r.On != vb.Result || !sees(ctx, r) {
			continue
		}
		to := Location{Routine: loc.Routine, Button: loc.Button, Q: loc.Q, In: r.Name}
		if loc.In == r.Name {
			to.In = ""
		}
		out = append(out, Chip{Label: r.Title, URL: to.URL(), On: loc.In == r.Name})
	}
	return out
}

// asList is a button that runs a filter or a collection as the list it narrows, and that
// routine's name; any other button is itself, and "".
func (u *UI) asList(ctx context.Context, b routine.Button) (routine.Button, string) {
	sub := u.inlineRun(ctx, b)
	if sub == nil || (sub.Place != "filter" && sub.Place != "collection") {
		return b, ""
	}
	verb := u.listOf(ctx, sub.On)
	if verb == "" {
		return b, ""
	}
	return routine.Button{ID: b.ID, Call: verb, Title: b.Title}, sub.Name
}

// listOf is the list verb a filter on entity narrows: one the person may call that lists
// it by ids and needs nothing else, a browsable one first.
func (u *UI) listOf(ctx context.Context, entity string) string {
	cat := u.host.Catalog()
	found := ""
	for _, id := range cat.Verbs() {
		vb, _ := cat.Verb(id)
		if vb.Result != entity || vb.Tier != "read" || vb.Shape != "list" || !takesIDs(cat, id) || required(cat, id) > 0 || !u.host.Allowed(ctx, id) {
			continue
		}
		if vb.Browse {
			return id
		}
		if found == "" {
			found = id
		}
	}
	return found
}

// kept are the ids the location's filter routine keeps, and its title; nil when there is none.
func (u *UI) kept(ctx context.Context, vb routine.Verb, loc Location) ([]string, string, error) {
	if loc.In == "" {
		return nil, "", nil
	}
	set, err := u.routines(ctx)
	if err != nil {
		return nil, "", nil
	}
	r := set.Get(loc.In)
	if r == nil || (r.Place != "filter" && r.Place != "collection") || r.On != vb.Result || !sees(ctx, r) {
		return nil, "", nil
	}
	ids, err := r.Ids(ctx, nil, u.host)
	return ids, r.Title, err
}

func takesIDs(cat *routine.Catalog, verb string) bool {
	return slices.ContainsFunc(cat.Params(verb), func(p routine.Param) bool { return p.Name == "ids" })
}

// collectionPress is the toggle of collection name on an item: take it off, on it already,
// or put it on. When its keep didn't answer, the press is held, saying why, not dropped.
func collectionPress(name, collTitle string, canRemove bool, ids []string, err error, id, title string) view.Button {
	switch {
	case err != nil:
		why := collTitle + " couldn't be read"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			why = collTitle + " didn't answer in time"
		}
		return view.Button{Label: "＋ " + collTitle, Run: name + "/add", Disabled: true, Why: why}
	case slices.Contains(ids, id) && canRemove:
		return view.Button{Label: "✓ " + collTitle, Run: name + "/remove", On: true, Done: "Off " + collTitle + " · " + title}
	case slices.Contains(ids, id):
		return view.Button{Label: "On " + collTitle, Run: name, Disabled: true, Why: "done"}
	}
	return view.Button{Label: "＋ " + collTitle, Run: name + "/add", Done: "On " + collTitle + " · " + title}
}
