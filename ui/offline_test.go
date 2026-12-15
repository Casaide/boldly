package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The service worker is told what to keep and what may wait: the frame's files under a
// version that changes with them, and the list changes that say what they change.
func TestServiceWorkerKnows(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	_, sw, _ := fetch(t, "GET", srv.URL+"/sw.js", nil, false)
	first, _, _ := strings.Cut(sw, "\n")
	var boot struct {
		Version string
		Assets  []string
		Waits   []string
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(first, "const BOLDLY = "), ";")), &boot); err != nil {
		t.Fatalf("sw.js starts %q: %v", first, err)
	}
	if len(boot.Version) != 12 {
		t.Errorf("version %q", boot.Version)
	}
	for _, want := range []string{"/static/boldly.css", "/static/boldly.js", "/skin/plain/skin.css", "/static/vendor/htmx-2.0.11.min.js"} {
		if !slices.Contains(boot.Assets, want) {
			t.Errorf("%s isn't kept: %v", want, boot.Assets)
		}
	}
	if slices.Contains(boot.Assets, "/static/sw.js") {
		t.Error("the worker keeps itself")
	}
	if !slices.Equal(boot.Waits, []string{"item.add", "item.delete", "item.move", "item.update"}) {
		t.Errorf("waits = %v", boot.Waits)
	}
	// A page asks for the frame's files of its own version, so an older worker's copy is
	// never what it wears.
	_, home, _ := fetch(t, "GET", srv.URL+"/home", nil, false)
	for _, f := range []string{"/static/boldly.css", "/skin/plain/skin.css", "/static/boldly.js"} {
		if !strings.Contains(home, `"`+f+"?v="+boot.Version+`"`) {
			t.Errorf("the page asks for %s without its version %s", f, boot.Version)
		}
	}
	// Each page says whose it is, the same for the same person.
	_, _, h1 := fetch(t, "GET", srv.URL+"/home", nil, false)
	_, _, h2 := fetch(t, "GET", srv.URL+"/notes", nil, false)
	if w := h1.Get(whoHeader); w == "" || w != h2.Get(whoHeader) {
		t.Errorf("whose: %q, %q", w, h2.Get(whoHeader))
	}
}
