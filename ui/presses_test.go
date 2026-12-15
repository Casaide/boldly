package ui

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

const addToWatchList = `
// Add to watch list: on every film, adds it to my own watch list.
name:  "add-to-watch-list"
title: "Add to watch list"
on:    "media"
item:  "film"
steps: [
	{call: "task.create", with: {list: "Owner/Watch list", title: "${film.title} (${film.year})", attrs: media: "$film.id"}},
]
`

// A routine on an entity is a press on each of its items' cards; pressing it runs the
// routine with the item, and the note says what it was pressed on.
func TestItemRoutinePress(t *testing.T) {
	srv, fx := setup(t, false, Options{}, "add-to-watch-list.cue", addToWatchList)
	place := "/films/films?item=" + "film-tide"
	_, body, _ := fetch(t, "GET", srv.URL+place, nil, false)
	mustContain(t, "film card", bayOf(t, body), `hx-post="/run/add-to-watch-list"`, ">Add to watch list<")
	_, series, _ := fetch(t, "GET", srv.URL+"/notes", nil, false)
	if strings.Contains(series, "/run/add-to-watch-list") {
		t.Error("offered where there is no film")
	}
	code, done, _ := fetch(t, "POST", srv.URL+"/run/add-to-watch-list", url.Values{"back": {place}}, true)
	if code != 200 || !strings.Contains(done, "Done: Add to watch list · The Long Tide") {
		t.Fatalf("press: %d %s", code, done)
	}
	if got := fx.Page("Owner/Watch list"); got != "- [ ] The Long Tide (2019) [media: film-tide]\n" {
		t.Fatalf("the list: %q", got)
	}
	if code, _, _ := fetch(t, "POST", srv.URL+"/run/add-to-watch-list", url.Values{"back": {"/films/films"}}, true); code != 400 {
		t.Errorf("pressed on no item: %d", code)
	}
}

const watchListFilter = `
// Watch list: narrows lists of media to what is on my watch list.
name:  "watch-list"
title: "Watch list"
place: "filter"
on:    "media"
steps: [{call: "task.list", with: lists: ["Owner/Watch list"], as: "list"}]
ids: "$list.tasks.*.attrs.media"
`

// A filter is a chip at the foot of every list of its entity that can be asked for some
// items by id; pressed, the list holds only what the filter keeps, and says so.
func TestFilterChip(t *testing.T) {
	srv, _ := setup(t, false, Options{}, "add-to-watch-list.cue", addToWatchList, "watch-list.cue", watchListFilter)
	_, films, _ := fetch(t, "GET", srv.URL+"/films/films", nil, false)
	mustContain(t, "films", bayOf(t, films), `href="/films/films?in=watch-list"`, `>Watch list<`)
	_, latest, _ := fetch(t, "GET", srv.URL+"/films/new", nil, false)
	if strings.Contains(latest, "in=watch-list") {
		t.Error("a chip on a list that can't be asked by id")
	}
	_, none, _ := fetch(t, "GET", srv.URL+"/films/films?in=watch-list", nil, false)
	mustContain(t, "empty watch list", bayOf(t, none), "Nothing in Watch list", `href="/films/films"`)
	for _, f := range []string{"film-tide", "film-lantern"} {
		fetch(t, "POST", srv.URL+"/run/add-to-watch-list", url.Values{"back": {"/films/films?item=" + f}}, true)
	}
	_, kept, _ := fetch(t, "GET", srv.URL+"/films/films?in=watch-list", nil, false)
	bay := bayOf(t, kept)
	mustContain(t, "watch list", bay, "The Long Tide", "Lantern Street", `aria-pressed="true"`, "in=watch-list&amp;item="+"film-tide")
	if strings.Contains(bay, "North of Nowhere") {
		t.Error("a film that isn't on the list")
	}
	_, both, _ := fetch(t, "GET", srv.URL+"/films/films?in=watch-list&q=tide", nil, false)
	if b := bayOf(t, both); !strings.Contains(b, "The Long Tide") || strings.Contains(b, ">Lantern Street<") {
		t.Error("the name filter and the chip don't narrow together")
	}
}

// A station's button may run a filter: it shows the items the filter keeps, in a list of
// what the filter is on, so a watch list has its own place beside Films.
func TestFilterButton(t *testing.T) {
	station := `name: "watching"
title: "Watching"
place: "station"
steps: [{run: "watch-list", title: "Watch list"}]
`
	srv, _ := setup(t, false, Options{}, "add-to-watch-list.cue", addToWatchList, "watch-list.cue", watchListFilter, "watching.cue", station)
	_, none, _ := fetch(t, "GET", srv.URL+"/watching", nil, false)
	mustContain(t, "empty", bayOf(t, none), "Nothing in Watch list")
	fetch(t, "POST", srv.URL+"/run/add-to-watch-list", url.Values{"back": {"/films/films?item=" + "film-tide"}}, true)
	_, kept, _ := fetch(t, "GET", srv.URL+"/watching", nil, false)
	bay := bayOf(t, kept)
	mustContain(t, "the watch list", bay, "The Long Tide")
	if strings.Contains(bay, "North of Nowhere") || strings.Contains(bay, "Owner/Watch list") {
		t.Errorf("not the films it keeps:\n%s", bay)
	}
}

// A press may be offered until its item is in a filter: then the card says so in its place.
func TestPressUntil(t *testing.T) {
	press := strings.Replace(addToWatchList, `item:  "film"`, `item:  "film"
until: "watch-list"`, 1)
	srv, _ := setup(t, false, Options{}, "add-to-watch-list.cue", press, "watch-list.cue", watchListFilter)
	card := "/films/films?item=" + "film-tide"
	_, before, _ := fetch(t, "GET", srv.URL+card, nil, false)
	mustContain(t, "offered", bayOf(t, before), `hx-post="/run/add-to-watch-list"`)
	fetch(t, "POST", srv.URL+"/run/add-to-watch-list", url.Values{"back": {card}}, true)
	_, after, _ := fetch(t, "GET", srv.URL+card, nil, false)
	bay := bayOf(t, after)
	if strings.Contains(bay, `hx-post="/run/add-to-watch-list"`) {
		t.Error("still offered once done")
	}
	mustContain(t, "says it is done", bay, "On Watch list")
	_, other, _ := fetch(t, "GET", srv.URL+"/films/films?item="+"film-lantern", nil, false)
	mustContain(t, "another film", bayOf(t, other), `hx-post="/run/add-to-watch-list"`)
}

const watchCollection = `
name:  "watch-list"
title: "Watch list"
place: "collection"
on:    "media"
item:  "film"
steps: [{call: "task.list", with: lists: ["Owner/Watch list"], as: "list"}]
ids:   "$list.tasks.*.attrs.media"
add: [{call: "task.create", with: {list: "Owner/Watch list", title: "${film.title}", attrs: media: "$film.id"}}]
remove: [{call: "task.complete", with: id: "$entry.id"}]
`

// One collection gives a card its toggle, lists their chip and a station its view.
func TestCollectionToggle(t *testing.T) {
	station := `name: "watching"
title: "Watching"
place: "station"
steps: [{run: "watch-list", title: "Watch list"}]
`
	srv, fx := setup(t, false, Options{}, "watch-list.cue", watchCollection, "watching.cue", station)
	card := "/films/films?item=" + "film-tide"
	_, before, _ := fetch(t, "GET", srv.URL+card, nil, false)
	mustContain(t, "add", bayOf(t, before), `hx-post="/run/watch-list/add"`, "＋ Watch list")
	code, added, _ := fetch(t, "POST", srv.URL+"/run/watch-list/add", url.Values{"back": {card}}, true)
	if code != 200 || !strings.Contains(added, "On Watch list · The Long Tide") {
		t.Fatalf("add: %d", code)
	}
	if got := fx.Page("Owner/Watch list"); !strings.Contains(got, "- [ ] The Long Tide [media: film-tide]") {
		t.Fatalf("the list: %q", got)
	}
	mustContain(t, "on it", bayOf(t, added), `hx-post="/run/watch-list/remove"`, "✓ Watch list")
	_, view, _ := fetch(t, "GET", srv.URL+"/watching", nil, false)
	if b := bayOf(t, view); !strings.Contains(b, "The Long Tide") || strings.Contains(b, "North of Nowhere") {
		t.Errorf("the view:\n%s", b)
	}
	_, chip, _ := fetch(t, "GET", srv.URL+"/films/films", nil, false)
	mustContain(t, "chip", bayOf(t, chip), `href="/films/films?in=watch-list"`)
	link := regexp.MustCompile(`href="(/watching[^"]*item=[^"]*)"`).FindStringSubmatch(bayOf(t, view))
	if link == nil {
		t.Fatalf("no card in the view:\n%s", bayOf(t, view))
	}
	_, inView, _ := fetch(t, "GET", srv.URL+html.UnescapeString(link[1]), nil, false)
	mustContain(t, "a card from the view", bayOf(t, inView), "✓ Watch list")
	code, removed, _ := fetch(t, "POST", srv.URL+"/run/watch-list/remove", url.Values{"back": {card}}, true)
	if code != 200 || !strings.Contains(removed, "Off Watch list · The Long Tide") || !strings.Contains(bayOf(t, removed), "＋ Watch list") {
		t.Fatalf("remove: %d", code)
	}
	if got := fx.Page("Owner/Watch list"); !strings.Contains(got, "- [x] The Long Tide") {
		t.Errorf("not ticked off: %q", got)
	}
}
