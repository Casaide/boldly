package ui

import (
	"net/url"
	"strings"
	"testing"
)

// A list leads, as the sketch's, with how they stand in one big word, then how many and how
// many need a look (a checklist: how many are still to do, the number big); and ends by saying where it came
// from and when.
func TestHeadline(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/machine/disks", nil, false)
	bay := bayOf(t, body)
	mustContain(t, "disks", bay, `<div class="headline warn">`, `<b class="big">Warn</b><span class="line">2 disks</span><span class="need">1 needs a look</span>`)
	// Who answered, in plain words; the verb is behind Why this?
	mustContain(t, "provenance", bay, `<p class="from">Machine · `)
	if strings.Contains(between(bay, `<p class="from">`, "</p>"), "disk.list") {
		t.Error("the source line names the verb")
	}
	// A checklist: how many are still to do.
	_, body, _ = fetch(t, "GET", srv.URL+"/notes/inbox", nil, false)
	mustContain(t, "inbox", bayOf(t, body), `<div class="headline">`, `<b class="big">2</b><span class="line">inbox to do</span>`)
	// The provenance closes the bay, after an empty line too.
	r := `name: "quiet", title: "Quiet", place: "station", steps: [{call: "task.list", title: "Nope", as: "nope", with: lists: ["No such list"]}]`
	srv2, _ := setup(t, false, Options{}, "quiet.cue", r)
	_, body, _ = fetch(t, "GET", srv2.URL+"/quiet/nope", nil, false)
	bay = bayOf(t, body)
	if e, f := strings.Index(bay, `class="empty"`), strings.Index(bay, `class="from"`); e < 0 || f < e {
		t.Errorf("empty at %d, from at %d", e, f)
	}
}

// Sessions are playing or paused, not OK or warning: the headline counts what its button
// names, the same number the button and the station say, and the rest by what they are.
func TestHeadlineCountsWhatItNames(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	play := url.Values{"params": {`{"id":"film-tide","device":"tv"}`}, "label": {"Living room TV"}, "back": {"/films/films?item=film-tide"}}
	if code, body, _ := fetch(t, "POST", srv.URL+"/act/media.play", play, true); code != 200 {
		t.Fatalf("play = %d %s", code, body)
	}
	_, body, _ := fetch(t, "GET", srv.URL+"/home/playing", nil, false)
	mustContain(t, "playing", bayOf(t, body), `<div class="headline playing">`, `<b class="big">1</b><span class="line">playing</span>`)
	_, r, _ := fetch(t, "GET", srv.URL+"/reading/home/playing", nil, false)
	mustContain(t, "reading", r, ">1<")
	pause := url.Values{"params": {`{"id":"s-tv"}`}, "label": {"Pause"}, "back": {"/home/playing"}}
	fetch(t, "POST", srv.URL+"/act/session.pause", pause, true)
	_, body, _ = fetch(t, "GET", srv.URL+"/home/playing", nil, false)
	mustContain(t, "paused", bayOf(t, body), `<span class="line">playing · 1 paused</span>`)
}
