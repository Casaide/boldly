package ui

import (
	"net/url"
	"testing"
)

// A bank button that reads says what it would show, on a second line, as the sketch's
// ("1 warn", "3 of 3 up"); it arrives after the page, so the page never waits for it. A
// button that runs another routine says nothing.
func TestBankReading(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/machine", nil, false)
	bank := between(body, `<nav id="buttons"`, "</nav>")
	mustContain(t, "bank", bank, `Disks<small class="reading" hx-get="/reading/machine/disks" hx-trigger="load" hx-target="this" hx-swap="outerHTML" hx-push-url="false" hx-indicator="this"></small>`,
		`hx-get="/reading/machine/space"`)
	_, r, _ := fetch(t, "GET", srv.URL+"/reading/machine/disks", nil, false)
	if r != `<small class="reading warn">1 warn</small>` {
		t.Errorf("reading = %q", r)
	}
	// Said once: the reading doesn't repeat the button's name.
	play := url.Values{"params": {`{"id":"film-tide","device":"tv"}`}, "label": {"Living room TV"}, "back": {"/films/films?item=film-tide"}}
	fetch(t, "POST", srv.URL+"/act/media.play", play, true)
	_, r, _ = fetch(t, "GET", srv.URL+"/reading/home/playing", nil, false)
	if r != `<small class="reading playing">1</small>` {
		t.Errorf("reading under Playing = %q", r)
	}
	// Nothing in it: none, not "calm".
	if r := under(StationReadout{Text: "calm"}, "Watch list"); r.Text != "none" {
		t.Errorf("empty reading = %q", r.Text)
	}
	if code, _, _ := fetch(t, "GET", srv.URL+"/reading/machine/nope", nil, false); code != 404 {
		t.Errorf("no such button: %d", code)
	}
}
