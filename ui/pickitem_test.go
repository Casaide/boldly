package ui

import (
	"strings"
	"testing"
)

const watchIt = `name: "watch-it"
title: "Watch it later"
on: "media"
item: "film"
steps: [{call: "task.create", with: {title: "$film.title", list: "Watchlist"}}]
`

// A routine made for items, opened on its own from Routines, asks which item first: its
// bay is the list of what it is for, the one picked opens with the routine's press, and
// that runs on it. It never runs with its item left blank ("$film.title" as a task).
func TestOneOffRoutineAsksWhichItem(t *testing.T) {
	srv, fx := setup(t, false, Options{}, "watch-it.cue", watchIt)
	bay := get(t, srv.URL, "/watch-it")
	if strings.Contains(bay, "$film") || strings.Contains(bay, "/act/task.create") {
		t.Fatalf("runs with its item blank:\n%s", bay)
	}
	mustContain(t, "asks which", bay, "Which one?", "Lantern Street")
	open := follow(t, bay, "Lantern Street")
	if !strings.HasPrefix(open, "/watch-it/pick?item=") {
		t.Fatalf("the pick opens at %s", open)
	}
	item := get(t, srv.URL, open)
	form := formOf(t, item, `hx-post="/run/watch-it"`)
	if code, body, _ := fetch(t, "POST", srv.URL+"/run/watch-it", form, true); code != 200 {
		t.Fatalf("run: %d %s", code, body)
	}
	if p := fx.Page("Watchlist"); !strings.Contains(p, "Lantern Street") {
		t.Errorf("watch list: %q", p)
	}
}
