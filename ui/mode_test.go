package ui

import (
	"strings"
	"testing"
)

// One press away in the corner on every page: whose screen it is, Quiet (this screen holds back
// all but critical alerts) and the routines; "Why this?", which says what made the page, is on
// the bay's source line.
func TestModeRow(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/notes", nil, false)
	row := between(body, `<div id="moderow"`, "</div>\n")
	mustContain(t, "mode row", row, `hx-post="/screen"`, `name="quiet" value="on"`, `name="back" value="/notes/lists"`, `aria-pressed="false"`, `>Quiet<span class="word">&nbsp;alerts</span><`, `href="/routines"`)
	mustContain(t, "corner", body, `<button id="deeper" class="deeper corner-bottom" type="button" popovertarget="more"`, `<div id="more" class="more-card" popover><div id="moderow"`)
	mustContain(t, "source line", bayOf(t, body), `<p class="from">`, `<button type="button" class="why-open" popovertarget="why">Why this?</button>`)
	if strings.Contains(between(body, `<div id="chainrow"`, "</div>"), "Quiet") {
		t.Error("Quiet is still in the header")
	}
	why := between(body, `<div id="why"`, "</div>")
	mustContain(t, "why", why, "popover", "“Lists” on the Notes screen shows", "Routine notes · note.list", `href="/routines"`, "critical")

	// The alert bar carries both: every alert, and in Focus the critical ones with the rest held.
	bar := between(body, `<div id="alertbar"`, "</header>")
	focus := between(hooks(bar), `<div class="alert-rows focus"`, "</div>")
	mustContain(t, "focus rows", focus, `class="alert crit"`)
	if strings.Contains(focus, `class="alert warn"`) {
		t.Errorf("focus rows hold a warning: %s", focus)
	}
	mustContain(t, "held count", bar, `class="alert-count focus`, " hidden")
	mustContain(t, "all rows", bar, `<div class="alert-rows all"`, `class="alert warn"`)

	// A press redraws the row out of band, for the place it is now on.
	_, frag, _ := fetch(t, "GET", srv.URL+"/films", nil, true)
	mustContain(t, "press", frag, `<div id="moderow" hx-swap-oob="true"`, `name="back" value="/films/`)

	// Pages Boldly makes itself say so.
	_, body, _ = fetch(t, "GET", srv.URL+"/settings/screen", nil, false)
	mustContain(t, "settings why", between(body, `<div id="why"`, "</div>"), "part of Boldly")
}
