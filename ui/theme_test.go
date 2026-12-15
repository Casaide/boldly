package ui

import (
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// The theme is each person's own: chosen in Settings › This screen, it follows them to every
// screen, and nobody else's changes.
func TestThemeIsEachPersonsOwn(t *testing.T) {
	_, srv, _, _ := householdServer(t)
	const ana, kids = "ana@example.com", "kids@example.com"

	_, body := as(t, srv, ana, "GET", "/settings/screen", nil)
	mustContain(t, "choices", body, `name="theme" value="plain" checked`, `name="theme" value="phosphor"`, `name="theme" value="boldly"`, `name="theme" value="neon"`,
		`href="/skin/plain/skin.css?v=`, `src="/skin/plain/skin.js?v=`)

	code, _ := as(t, srv, ana, "POST", "/screen", url.Values{"theme": {"phosphor"}})
	if code != 204 {
		t.Fatalf("choosing a theme: %d", code)
	}
	_, body = as(t, srv, ana, "GET", "/home", nil)
	mustContain(t, "Ana's", body, `href="/skin/phosphor/skin.css?v=`, `data-theme="phosphor"`)
	_, body = as(t, srv, kids, "GET", "/home", nil)
	mustContain(t, "the kids'", body, `href="/skin/plain/skin.css?v=`)

	as(t, srv, ana, "POST", "/screen", url.Values{"theme": {"../../etc"}})
	_, body = as(t, srv, ana, "GET", "/settings/screen", nil)
	mustContain(t, "a theme Boldly doesn't have is ignored", body, `name="theme" value="phosphor" checked`)
}

// A choice is kept with Boldly's own data, so it outlives a restart.
func TestThemeIsKept(t *testing.T) {
	state := t.TempDir()
	srv, _ := setup(t, false, Options{State: state})
	fetch(t, "POST", srv.URL+"/screen", url.Values{"theme": {"neon"}}, true)
	srv2, _ := setup(t, false, Options{State: state})
	_, body, _ := fetch(t, "GET", srv2.URL+"/home", nil, false)
	mustContain(t, "after a restart", body, `href="/skin/neon/skin.css?v=`)
}

// Every theme's files are served under its name, and /skin/ is still the default theme's
// (an older page or the offline page asks for that).
func TestThemeFilesServed(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	for path, want := range map[string]string{
		"/skin/phosphor/skin.css": "@layer skin", "/skin/plain/skin.css": "Neutral skin",
		"/skin/skin.css": "Neutral skin", "/skin/boldly/skin.css": "forward cut", "/skin/neon/skin.css": "Neon", "/skin/neon/skin.js": "Neon", "/skin/boldly/fonts/OFL.txt": "Open Font License",
	} {
		code, body, _ := fetch(t, "GET", srv.URL+path, nil, false)
		if code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d, wants %q", path, code, want)
		}
	}
	if code, _, _ := fetch(t, "GET", srv.URL+"/skin/nope/skin.css", nil, false); code != 404 {
		t.Errorf("an unknown theme: %d", code)
	}
}

// -skin names the theme everyone starts on: a built-in one by its folder, or a folder of
// someone's own, which joins the list under its folder's name.
func TestSkinFlagIsTheDefaultTheme(t *testing.T) {
	srv, _ := setup(t, false, Options{Skin: "../skins/neon"})
	_, body, _ := fetch(t, "GET", srv.URL+"/settings/screen", nil, false)
	mustContain(t, "built in", body, `href="/skin/neon/skin.css?v=`, `name="theme" value="neon" checked`, `href="/skin/boldly/layout.css?v=`)

	mine := filepath.Join(t.TempDir(), "mine")
	os.MkdirAll(mine, 0o755)
	os.WriteFile(filepath.Join(mine, "skin.css"), []byte("/* mine */"), 0o644)
	srv, _ = setup(t, false, Options{Skin: mine})
	_, body, _ = fetch(t, "GET", srv.URL+"/settings/screen", nil, false)
	mustContain(t, "own", body, `href="/skin/mine/skin.css?v=`, `name="theme" value="mine" checked`, `name="theme" value="phosphor"`)
	if code, b, _ := fetch(t, "GET", srv.URL+"/skin/mine/skin.css", nil, false); code != 200 || b != "/* mine */" {
		t.Errorf("own theme served: %d %q", code, b)
	}
	if code, _, _ := fetch(t, "GET", srv.URL+"/skin/mine/skin.js", nil, false); code != 200 {
		t.Errorf("a theme without a script still has one, empty: %d", code)
	}
}

// Every theme on the banks gets their placement, layout.css, first: the stations, the bank,
// the header with back and ⤢, the Menu corner, the alerts and the status bar sit where they do
// in Boldly's own look. Each then draws its own look, and plays its own sounds.
func TestThemesShareTheBanks(t *testing.T) {
	_, srv, _, _ := householdServer(t)
	const ana = "ana@example.com"
	for _, theme := range []string{"boldly", "phosphor", "neon"} {
		as(t, srv, ana, "POST", "/screen", url.Values{"theme": {theme}})
		_, body := as(t, srv, ana, "GET", "/home", nil)
		layout, look := strings.Index(body, `href="/skin/boldly/layout.css?v=`), strings.Index(body, `href="/skin/`+theme+`/skin.css?v=`)
		if layout < 0 || look < 0 || layout > look {
			t.Errorf("%s: the placement at %d, the look at %d", theme, layout, look)
		}
		if strings.Count(body, `rel="stylesheet" href="/skin/`) != 2 {
			t.Errorf("%s: wants the placement and its own look, no other skin", theme)
		}
		mustContain(t, theme+"'s own sounds", body, `src="/skin/`+theme+`/skin.js?v=`)
	}
}

// layoutProp is a property that places or sizes something: the frame's, never a look's.
var layoutProp = regexp.MustCompile(`^(display|position|inset|top|right|bottom|left|z-index|grid(-[a-z-]+)?|flex(-[a-z]+)?|order|gap|row-gap|column-gap|width|height|min-width|min-height|max-width|max-height|margin(-[a-z-]+)?|overflow(-[a-z]+)?|overscroll-behavior(-[a-z]+)?|box-sizing|align-self|justify-self|place-self|align-content|place-content|scroll-snap-[a-z]+|scroll-padding(-[a-z]+)?|contain|visibility|aspect-ratio|content|white-space|float|clear|container(-[a-z]+)?|--vh|--row|--elbow-r|zoom|scrollbar-width)$`)

// cssProps calls fn with each rule's selector and each property it sets.
func cssProps(css string, fn func(sel, prop string)) {
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	for _, m := range regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		sel := strings.TrimSpace(m[1])
		if strings.HasPrefix(sel, "@font-face") || strings.Contains(sel, "@keyframes") {
			continue
		}
		for _, decl := range strings.Split(m[2], ";") {
			if prop, _, ok := strings.Cut(decl, ":"); ok && !strings.Contains(prop, "(") {
				fn(sel, strings.TrimSpace(prop))
			}
		}
	}
}

// The banks keep placement and look apart: layout.css places, and every theme on the banks
// only looks. (A look may put words in a ::before or ::after, and lay its
// tube over the screen, body.boldly::after: neither moves anything.)
func TestFrameSplit(t *testing.T) {
	for _, th := range builtinThemes() {
		if th.Frame == "" {
			continue
		}
		b, _ := fs.ReadFile(th.FS, "skin.css")
		cssProps(string(b), func(sel, prop string) {
			if !layoutProp.MatchString(prop) || prop == "content" || strings.Contains(sel, "body.boldly::after") {
				return
			}
			t.Errorf("%s: %s sets %s, which places or sizes; it belongs in boldly/layout.css", th.Name, sel, prop)
		})
	}
	banks, _ := fs.Sub(builtinThemes()[1].FS, ".")
	b, err := fs.ReadFile(banks, "layout.css")
	if err != nil {
		t.Fatal(err)
	}
	cssProps(string(b), func(sel, prop string) {
		if !layoutProp.MatchString(prop) {
			t.Errorf("layout.css: %s sets %s, which is look; it belongs in a skin.css", sel, prop)
		}
	})
}

// Every page wears the theme, including those drawn outside a routine (a new collection,
// the composer, linking an account, switching a screen).
func TestEveryPageWearsTheTheme(t *testing.T) {
	srv, _ := setup(t, false, Options{Skin: "../skins/phosphor"})
	for _, path := range []string{"/home", "/routines/collection", "/routines/compose", "/settings/screen"} {
		_, body, _ := fetch(t, "GET", srv.URL+path, nil, false)
		if !strings.Contains(body, `href="/skin/phosphor/skin.css?v=`) || !strings.Contains(body, `href="/skin/boldly/layout.css?v=`) {
			t.Errorf("%s: %s", path, regexp.MustCompile(`<link rel="stylesheet"[^>]*>`).FindAllString(body, -1))
		}
	}
}

// Themes carried in a binary of your own join the built-in ones, on the banks if they say so.
func TestMoreThemes(t *testing.T) {
	look := fstest.MapFS{"skin.css": {Data: []byte("/* tide */")}}
	srv, _ := setup(t, false, Options{Themes: []Theme{{Name: "tide", Label: "Tide", FS: look, Frame: Banks}}})
	_, body, _ := fetch(t, "GET", srv.URL+"/settings/screen", nil, false)
	mustContain(t, "offered", body, `name="theme" value="tide"`, `name="theme" value="boldly"`)
	fetch(t, "POST", srv.URL+"/screen", url.Values{"theme": {"tide"}}, true)
	_, body, _ = fetch(t, "GET", srv.URL+"/home", nil, false)
	mustContain(t, "worn", body, `href="/skin/boldly/layout.css?v=`, `href="/skin/tide/skin.css?v=`)
	if code, b, _ := fetch(t, "GET", srv.URL+"/skin/tide/skin.css", nil, false); code != 200 || b != "/* tide */" {
		t.Errorf("served: %d %q", code, b)
	}
}

// A theme's name will do where a folder would, so a binary on its own can start on any
// built-in or added theme.
func TestSkinByName(t *testing.T) {
	look := fstest.MapFS{"skin.css": {Data: []byte("/* tide */")}}
	for _, name := range []string{"boldly", "tide"} {
		srv, _ := setup(t, false, Options{Skin: name, Themes: []Theme{{Name: "tide", Label: "Tide", FS: look, Frame: Banks}}})
		_, body, _ := fetch(t, "GET", srv.URL+"/home", nil, false)
		mustContain(t, name, body, `href="/skin/`+name+`/skin.css?v=`)
	}
}
