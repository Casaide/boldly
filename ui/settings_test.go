package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Settings is a station on every Boldly: this screen's look, text size and sound; the sources
// and whether they answer; clearing acks (admins only); and what this Boldly is.
func TestSettings(t *testing.T) {
	skin := t.TempDir()
	os.WriteFile(filepath.Join(skin, "skin.css"), []byte("/* a skin */"), 0o644)
	srv, _ := setup(t, true, Options{Skin: skin})
	_, home, _ := fetch(t, "GET", srv.URL+"/home", nil, false)
	mustContain(t, "station", between(home, `<nav id="stations"`, "</nav>"), `href="/settings"`, ">Settings<")

	code, _, h := fetch(t, "GET", srv.URL+"/settings", nil, false)
	if code != 302 || h.Get("Location") != "/settings/screen" {
		t.Fatalf("/settings = %d %q", code, h.Get("Location"))
	}
	_, screen, _ := fetch(t, "GET", srv.URL+"/settings/screen", nil, false)
	mustContain(t, "this screen", screen, ">This screen<", ">Sources<", ">Alerts<", ">About<",
		`hx-post="/screen" hx-trigger="change"`, `name="look"`, `value="auto"`, `value="light"`, `value="dark"`,
		`name="text"`, `value="large"`, `name="sound"`, "Saved on this screen")

	_, sources, _ := fetch(t, "GET", srv.URL+"/settings/sources", nil, false)
	mustContain(t, "sources", bayOf(t, sources), "Films", "Machine", "Notes")

	_, alerts, _ := fetch(t, "GET", srv.URL+"/settings/alerts", nil, false)
	mustContain(t, "alerts", bayOf(t, alerts), `hx-post="/act/alert.clear"`, "data-confirm", `name="back" value="/settings/alerts"`)
	code, body, _ := fetch(t, "POST", srv.URL+"/act/alert.clear", url.Values{"params": {"{}"}, "back": {"/settings/alerts"}, "label": {"Clear acks and silences"}}, true)
	if code != 200 || !strings.Contains(body, "Clear acks and silences") {
		t.Errorf("clear = %d", code)
	}

	_, about, _ := fetch(t, "GET", srv.URL+"/settings/about", nil, false)
	mustContain(t, "about", bayOf(t, about), "<dt>Boldly</dt>", "<dt>Go</dt>", "<dt>Routines</dt>", "<dt>Sources</dt>")

	if code, _, _ := fetch(t, "GET", srv.URL+"/settings/nope", nil, false); code != 404 {
		t.Errorf("/settings/nope = %d", code)
	}
}

// Without a skin there is no sound, so Settings doesn't offer it.
func TestSettingsNoSkinNoSound(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	_, screen, _ := fetch(t, "GET", srv.URL+"/settings/screen", nil, false)
	if strings.Contains(screen, `name="sound"`) {
		t.Error("sound offered with no skin to make it")
	}
}

// A member sees Settings without Alerts, and can't reach it by URL.
func TestSettingsMember(t *testing.T) {
	_, srv, _, _ := householdServer(t)
	_, body := as(t, srv, "kids@example.com", "GET", "/settings/screen", nil)
	if strings.Contains(body, ">Alerts<") {
		t.Error("a member is offered Alerts")
	}
	if code, _ := as(t, srv, "kids@example.com", "GET", "/settings/alerts", nil); code != 404 {
		t.Errorf("member /settings/alerts = %d", code)
	}
}
