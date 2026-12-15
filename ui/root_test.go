package ui

import (
	"net/http"
	"strings"
	"testing"

	"github.com/casaide/subroutine/routine"
)

// Boldly lives at the root; old /ui links and bookmarks land on the same place, a press too.
func TestRoot(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(srv.URL + "/")
	if err != nil || res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/home" {
		t.Fatalf("/ = %v %v", res.StatusCode, res.Header.Get("Location"))
	}
	for from, to := range map[string]string{
		"/ui":                       "/",
		"/ui/":                      "/",
		"/ui/notes/lists?item=Xmas": "/notes/lists?item=Xmas",
		"/ui/static/boldly.js":      "/static/boldly.js",
	} {
		res, err := client.Get(srv.URL + from)
		if err != nil || res.StatusCode != http.StatusPermanentRedirect || res.Header.Get("Location") != to {
			t.Errorf("%s = %d %q, want 308 %q", from, res.StatusCode, res.Header.Get("Location"), to)
		}
	}
	req, _ := http.NewRequest("POST", srv.URL+"/ui/act/task.complete", strings.NewReader(""))
	res, err = client.Do(req)
	if err != nil || res.StatusCode != http.StatusPermanentRedirect || res.Header.Get("Location") != "/act/task.complete" {
		t.Errorf("POST /ui/act = %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	code, body, _ := fetch(t, "GET", srv.URL+"/notes", nil, false)
	if code != 200 || strings.Contains(body, `"/ui/`) || strings.Contains(body, `"/ui"`) {
		t.Errorf("a page still links into /ui (%d)", code)
	}
	mustContain(t, "root links", body, `href="/static/boldly.css?v=`, `sse-connect="/events"`, `hx-get="/notes/`, `href="/static/app.webmanifest"`)
	_, mf, _ := fetch(t, "GET", srv.URL+"/static/app.webmanifest", nil, false)
	mustContain(t, "manifest", mf, `"start_url": "/"`, `"scope": "/"`)
	for _, name := range []string{"api", "stream", "debug", "static", "skin", "events", "act", "ui", "switch"} {
		if !routine.Reserved(name) {
			t.Errorf("a routine may be called %q, which Boldly's own paths use", name)
		}
	}
}
