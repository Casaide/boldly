package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A collection is made in one flow from Routines: its name, what it holds and where it is
// kept. Cards of what it holds then have it as a toggle and their lists narrow to it.
func TestNewCollection(t *testing.T) {
	dir := t.TempDir()
	srv, fx := setup(t, false, Options{Routines: []string{dir}})
	u := srv.URL
	_, page, _ := fetch(t, "GET", u+"/routines", nil, false)
	bay := get(t, u, follow(t, page, "New collection"))
	mustContain(t, "the form", bay, `hx-post="/routines/collection"`, `name="title"`, `name="on" value="media"`, `name="keep" value="list"`, "A list in Notes")
	// One place to keep it: already chosen.
	if !strings.Contains(bay, `value="list" checked`) {
		t.Error("the only place isn't chosen")
	}

	// Nothing chosen: it says what is missing and keeps what was typed.
	code, missing, _ := fetch(t, "POST", u+"/routines/collection", url.Values{"title": {"Films to see"}, "keep": {"list"}}, true)
	if code != 200 || !strings.Contains(missing, "Say what it holds") || !strings.Contains(missing, `value="Films to see"`) {
		t.Fatalf("missing kind: %d %s", code, bayOf(t, missing))
	}

	form := url.Values{"title": {"Films to see"}, "on": {"media"}, "keep": {"list"}}
	code, made, _ := fetch(t, "POST", u+"/routines/collection", form, true)
	if code != 200 || !strings.Contains(made, "Made: Films to see") {
		t.Fatalf("make: %d %s", code, bayOf(t, made))
	}
	src, err := os.ReadFile(filepath.Join(dir, "people", "owner", "films-to-see.cue"))
	if err != nil || !strings.Contains(string(src), `place: "collection"`) {
		t.Fatalf("kept %s %v", src, err)
	}
	// Made twice, it is refused rather than written over.
	if _, again, _ := fetch(t, "POST", u+"/routines/collection", form, true); !strings.Contains(again, "already a routine called films-to-see") {
		t.Error("made over itself")
	}

	card := "/films/films?item=" + "film-tide"
	mustContain(t, "the toggle", get(t, u, card), `hx-post="/run/films-to-see/add"`, "＋ Films to see")
	if code, _, _ := fetch(t, "POST", u+"/run/films-to-see/add", url.Values{"back": {card}}, true); code != 200 {
		t.Fatalf("add: %d", code)
	}
	if got := fx.Page("Owner/Films to see"); !strings.Contains(got, "The Long Tide [media: film-tide]") {
		t.Fatalf("kept in: %q", got)
	}
	if b := get(t, u, "/films/films?in=films-to-see"); !strings.Contains(b, "The Long Tide") || strings.Contains(b, "North of Nowhere") {
		t.Error("the list doesn't narrow to it")
	}
}

// A collection's own page shows what it holds the way their list does (films as film cards,
// each opening the film), not the rows of the note it is kept in.
func TestCollectionPageShowsItsItems(t *testing.T) {
	dir := t.TempDir()
	srv, _ := setup(t, false, Options{Routines: []string{dir}})
	u := srv.URL
	fetch(t, "POST", u+"/routines/collection", url.Values{"title": {"Films to see"}, "on": {"media"}, "keep": {"list"}}, true)
	fetch(t, "POST", u+"/run/films-to-see/add", url.Values{"back": {"/films/films?item=" + "film-tide"}}, true)
	bay := get(t, u, "/films-to-see")
	if strings.Contains(bay, "task.update") || !strings.Contains(bay, "item="+"film-tide") || strings.Contains(bay, "North of Nowhere") {
		t.Fatalf("collection page: %s", bay)
	}
	// The film opens from it, with the toggle to take it off.
	card := get(t, u, "/films-to-see/kept?item="+"film-tide")
	mustContain(t, "the film", card, "The Long Tide", `hx-post="/run/films-to-see/remove"`)
}
