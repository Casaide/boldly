package ui

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// This screen's own choices (look, text size, sound, quiet alerts) are kept in cookies and
// drawn by the server, so no script has to put them on the page before it shows.
func TestScreenChoices(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	get := func(path string, cookies ...*http.Cookie) (string, *http.Response) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var b strings.Builder
		buf := make([]byte, 1<<16)
		for {
			n, err := res.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return b.String(), res
	}
	post := func(form url.Values) *http.Response {
		req, _ := http.NewRequest("POST", srv.URL+"/screen", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	cookie := func(res *http.Response, name string) *http.Cookie {
		for _, c := range res.Cookies() {
			if c.Name == name {
				return c
			}
		}
		return nil
	}

	body, _ := get("/settings/screen")
	mustContain(t, "defaults", body, `<html lang="en" data-theme="plain" data-look="auto" data-text="normal">`,
		`value="auto" checked`, `value="normal" checked`, `hx-post="/screen"`, `aria-pressed="false"`)

	res := post(url.Values{"look": {"dark"}, "text": {"larger"}})
	if res.Header.Get("HX-Refresh") != "true" {
		t.Error("a new look or size redraws the page")
	}
	look, text := cookie(res, "screen.look"), cookie(res, "screen.text")
	if look == nil || look.Value != "dark" || text == nil || text.Value != "larger" {
		t.Fatalf("cookies: %v %v", look, text)
	}
	body, _ = get("/settings/screen", look, text)
	mustContain(t, "kept", body, `<html lang="en" data-theme="plain" data-look="dark" data-text="larger">`, `value="dark" checked`, `value="larger" checked`)

	if bad := post(url.Values{"look": {"purple"}}); cookie(bad, "screen.look") != nil {
		t.Error("a look Boldly doesn't have is kept")
	}

	// Quiet alerts: pressed, it holds back all but critical alerts on this screen for four
	// hours after the last press or page.
	res = post(url.Values{"quiet": {"on"}, "back": {"/home"}})
	q := cookie(res, "screen.quiet")
	if q == nil || q.MaxAge != 4*60*60 {
		t.Fatalf("quiet cookie: %v", q)
	}
	body, res = get("/home", q)
	mustContain(t, "quiet", body, `aria-pressed="true"`, `name="quiet" value="off"`)
	if c := cookie(res, "screen.quiet"); c == nil || c.MaxAge != 4*60*60 {
		t.Errorf("a page keeps it on four more hours: %v", c)
	}
	res = post(url.Values{"quiet": {"off"}, "back": {"/home"}})
	if c := cookie(res, "screen.quiet"); c == nil || c.MaxAge >= 0 {
		t.Errorf("pressed again it ends: %v", c)
	}
}
