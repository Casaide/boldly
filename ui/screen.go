package ui

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Screen is what this screen chose for itself in Settings › This screen, and whether its
// alerts are quiet: kept in its cookies, so a shared screen and a phone each keep their own,
// and drawn by the server, so no script puts them on the page.
type Screen struct {
	Look  string // auto, light or dark
	Text  string // normal, large or larger
	Sound string // on, or off: vibrate instead (the skin's)
	Quiet bool   // only critical alerts show
	Theme string // the theme of the person here: theirs, not this screen's, so it follows them
	Frame string // the theme that lays the page out under it, if not itself
}

const (
	screenCookie = "screen."
	quietFor     = 4 * 60 * 60 // seconds after the last press or page that quiet ends
	keepFor      = 10 * 365 * 24 * 60 * 60
)

var screenChoices = map[string][]string{
	"look":  {"auto", "light", "dark"},
	"text":  {"normal", "large", "larger"},
	"sound": {"on", "off"},
}

// screenOf reads this screen's choices from its cookies, and keeps quiet on four more hours.
func screenOf(w http.ResponseWriter, r *http.Request) Screen {
	pick := func(name string) string {
		if c, err := r.Cookie(screenCookie + name); err == nil && slices.Contains(screenChoices[name], c.Value) {
			return c.Value
		}
		return screenChoices[name][0]
	}
	s := Screen{Look: pick("look"), Text: pick("text"), Sound: pick("sound")}
	if c, err := r.Cookie(screenCookie + "quiet"); err == nil && c.Value == "on" {
		s.Quiet = true
		setScreen(w, "quiet", "on", quietFor)
	}
	return s
}

func setScreen(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: screenCookie + name, Value: value, Path: "/", MaxAge: maxAge, SameSite: http.SameSiteLaxMode})
}

// screenPost keeps a choice made on this screen. A new look, text size or sound redraws the
// whole page; quiet alerts redraws the place it was pressed on (back).
func (u *UI) screenPost(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "choices need an htmx request", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if q := r.PostForm.Get("quiet"); q != "" {
		back, err := url.Parse(r.PostForm.Get("back"))
		if err != nil || !strings.HasPrefix(back.Path, "/") {
			http.Error(w, "bad back location", http.StatusBadRequest)
			return
		}
		loc, ok := parseLocation(strings.Trim(back.Path, "/"), back.Query())
		if !ok {
			http.Error(w, "bad back location", http.StatusBadRequest)
			return
		}
		loc.Screen = screenOf(w, r)
		loc.Screen.Quiet = q == "on"
		if loc.Screen.Quiet {
			setScreen(w, "quiet", "on", quietFor)
		} else {
			setScreen(w, "quiet", "", -1)
		}
		u.location(w, r, loc, "", nil)
		return
	}
	if v := r.PostForm.Get("theme"); v != "" {
		if _, ok := u.themeNamed(v); ok {
			if err := u.chosen.set(whoID(r.Context()), v); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
	}
	for name, ok := range screenChoices {
		if v := r.PostForm.Get(name); slices.Contains(ok, v) {
			setScreen(w, name, v, keepFor)
		}
	}
	w.Header().Set("HX-Refresh", "true")
	w.WriteHeader(http.StatusNoContent)
}
