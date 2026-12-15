package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/demo"
	"github.com/casaide/boldly/notice"
	"github.com/casaide/boldly/plugin"

	"github.com/casaide/subroutine/std"
)

// setup serves the renderer over the demo world: Boldly's own made-up film library, notes
// and machine, the standard plugins and a notice board. extra routine files are added to
// the folder by name.
func setup(t *testing.T, alert bool, opts Options, extra ...string) (*httptest.Server, *demo.Demo) {
	t.Helper()
	d := demo.New()
	d.SetAlert(alert)
	runner := &plugin.Runner{Funcs: d.Plugins()}
	for name, fn := range std.Plugins() {
		runner.Funcs[name] = fn
	}
	for name, fn := range std.Effects(std.Real()) {
		runner.Funcs[name] = fn
	}
	runner.Funcs[notice.Name] = (&notice.Board{Dir: t.TempDir()}).Plugin()
	host, err := adapter.New(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if opts.Routines == nil {
		dir := t.TempDir()
		for i := 0; i+1 < len(extra); i += 2 {
			os.WriteFile(filepath.Join(dir, extra[i]), []byte(extra[i+1]), 0o644)
		}
		opts.Routines = []string{dir}
	}
	return serve(t, host, opts), d
}

func serve(t *testing.T, host *adapter.Host, opts Options) *httptest.Server {
	t.Helper()
	u, err := New(host, opts)
	if err != nil {
		t.Fatal(err)
	}
	lastUI = u
	mux := http.NewServeMux()
	mux.Handle("/", u)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// lastUI is the renderer the last serve made.
var lastUI *UI

func fetch(t *testing.T, method, url string, form url.Values, htmx bool) (int, string, http.Header) {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, _ := http.NewRequest(method, url, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

func mustContain(t *testing.T, what, body string, wants ...string) {
	t.Helper()
	body = hooks(body)
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("%s: missing %q", what, w)
		}
	}
}

// utility matches a Tailwind utility class: the default look, which tests don't pin. What
// they check is the markup and its hook classes (the names skins and tests hold on to).
var utility = regexp.MustCompile(`^(flex|grid|contents|block|hidden|sr-only|inline-flex|inline-block|list-none|no-underline|w-full|h-auto|self-center|fixed|absolute|relative|sticky|truncate|tabular-nums|normal-case|underline|(inset|top|right|bottom|left|z|bg|rounded|opacity|cursor|overflow|border|leading|tracking|decoration|underline|ms|me|content|justify-items)(-.+)?|items-\w+|justify-\w+|(min|max)-[wh]-.+|[wh]-.+|size-.+|[pm][xytblr]?-.+|gap(-[xy])?-.+|text-.+|font-.+|whitespace-.+|wrap-.+|object-.+|row-(span|start|end)-.+|col-(span|start|end)-.+|flex-.+|auto-rows-.+|.*[:\[(].*)$`)

var classAttr = regexp.MustCompile(` class="([^"]*)"`)

// hooks is body with the utilities taken out of every class attribute, and a class attribute
// left with none gone.
func hooks(body string) string {
	return classAttr.ReplaceAllStringFunc(body, func(a string) string {
		var keep []string
		for _, c := range strings.Fields(a[len(` class="`) : len(a)-1]) {
			if !utility.MatchString(c) {
				keep = append(keep, c)
			}
		}
		if len(keep) == 0 {
			return ""
		}
		return ` class="` + strings.Join(keep, " ") + `"`
	})
}

// bayOf is the bay's markup: the <main id="bay"> of a full page, or what a press swaps into it
// (everything before the first out-of-band fragment).
func bayOf(t *testing.T, body string) string {
	t.Helper()
	body = hooks(body)
	if i := strings.Index(body, `<main id="bay"`); i >= 0 {
		rest := body[i:]
		return rest[:strings.Index(rest, "</main>")]
	}
	if i := strings.Index(body, "hx-swap-oob"); i >= 0 {
		return body[:i]
	}
	return body
}

// bankOf is the button bank's markup.
func bankOf(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, `<nav id="buttons"`)
	if i < 0 {
		t.Fatal("no button bank")
	}
	rest := body[i:]
	return rest[:strings.Index(rest, "</nav>")]
}

func TestFullPage(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	code, _, h := fetch(t, "GET", srv.URL+"/", nil, false)
	if code != http.StatusFound || h.Get("Location") != "/home" {
		t.Errorf("GET /ui = %d → %q", code, h.Get("Location"))
	}
	code, body, _ := fetch(t, "GET", srv.URL+"/notes/inbox", nil, false)
	if code != 200 {
		t.Fatalf("GET /notes/inbox = %d %s", code, body)
	}
	mustContain(t, "page", body,
		"<!doctype html>", `src="/static/vendor/htmx-2.0.11.min.js?v=`, `sse-connect="/events"`,
		`id="stations"`, `id="chain"`, `id="buttons"`, `id="bay"`,
		"Book the boiler service", `aria-current="page"><span class="name">Notes</span>`, `hx-post="/act/task.update"`)
	if strings.Contains(body, "Renew the car insurance") {
		t.Error("done task shown in the open inbox")
	}
	// The station column is the routines placed as stations, in order, then Settings.
	col := body[strings.Index(body, `<nav id="stations"`):]
	col = col[:strings.Index(col, "</nav>")]
	var names []string
	for _, m := range regexp.MustCompile(`<span class="name">([A-Za-z]+)</span>`).FindAllStringSubmatch(col, -1) {
		names = append(names, m[1])
	}
	if got := strings.Join(names, " "); got != "Home Films Notes Machine Settings" {
		t.Errorf("stations = %s", got)
	}
}

// The frame: sources and the time in the status line, text not selectable except a
// document's body, and an app manifest so the page installs as an app.
func TestFrameChrome(t *testing.T) {
	at := time.Date(2026, 12, 11, 9, 41, 0, 0, time.Local)
	srv, _ := setup(t, false, Options{Now: func() time.Time { return at }})
	_, body, _ := fetch(t, "GET", srv.URL+"/notes", nil, false)
	// The word "sources" may give way on a narrow screen; the count and the time never do.
	mustContain(t, "page", body, `<span class="sources ok" title="Sources answering">`, `<span class="word">&nbsp;sources</span>&nbsp;ok · 09:41</span>`,
		`<link rel="manifest" href="/static/app.webmanifest">`, `<meta name="mobile-web-app-capable" content="yes">`,
		`<meta name="apple-mobile-web-app-capable" content="yes">`, `<meta name="theme-color"`)
	if m := regexp.MustCompile(`(\d+)/(\d+)<span class="word">&nbsp;sources</span>&nbsp;ok`).FindStringSubmatch(body); m == nil || m[1] != m[2] {
		t.Errorf("sources: %v", m)
	}
	code, man, _ := fetch(t, "GET", srv.URL+"/static/app.webmanifest", nil, false)
	mustContain(t, "manifest", man, `"start_url": "/"`, `"display": "standalone"`)
	if code != 200 {
		t.Errorf("manifest = %d", code)
	}
	css := strings.Join(strings.Fields(fetchCSS(t, srv)), " ") // as Tailwind laid it out, on one line
	mustContain(t, "css", css, "-webkit-user-select: none; user-select: none;", ".document .text { -webkit-user-select: text; user-select: text; }",
		"height: 100dvh")
	// The frame shrinks above an on-screen keyboard by the viewport's own setting, no script.
	mustContain(t, "viewport", body, `interactive-widget=resizes-content`)
	_, body, _ = fetch(t, "GET", srv.URL+"/notes/ideas", nil, true)
	mustContain(t, "document", bayOf(t, body), `<article class="card document`)
}

func TestPressReturnsFragments(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	code, body, h := fetch(t, "GET", srv.URL+"/notes/pages", nil, true)
	if code != 200 || strings.Contains(body, "<html") {
		t.Fatalf("press = %d, full page: %v", code, strings.Contains(body, "<html"))
	}
	mustContain(t, "fragments", body,
		`<title>Pages · Boldly</title>`,
		`id="stations" aria-label="Stations" hx-swap-oob="true"`,
		`id="chain" aria-label="Where you are" hx-swap-oob="true"`,
		`id="buttons" aria-label="Panels" hx-swap-oob="true"`,
		`class="press current" href="/notes/pages"`)
	if h.Get("Vary") != "HX-Request" {
		t.Errorf("Vary = %q", h.Get("Vary"))
	}
	// A history restore wants the whole page back.
	req, _ := http.NewRequest("GET", srv.URL+"/notes/pages", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-History-Restore-Request", "true")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	mustContain(t, "history restore", string(b), "<!doctype html>")

	for _, path := range []string{"/nowhere", "/house/a/b", "/house/no-such-button"} {
		if code, _, _ := fetch(t, "GET", srv.URL+path, nil, false); code != 404 {
			t.Errorf("GET %s = %d", path, code)
		}
	}
}

func TestAlertsAndItem(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	code, body, _ := fetch(t, "GET", srv.URL+"/home", nil, false)
	if code != 200 {
		t.Fatal(code)
	}
	mustContain(t, "alert bar", body, `class="alert warn"`, "Disk space media", "The media disk is 94% full",
		`href="/alerts/alerts?item=disk-media-full"`)
	code, body, _ = fetch(t, "GET", srv.URL+"/alerts/alerts?item=disk-media-full", nil, false)
	if code != 200 {
		t.Fatal(code)
	}
	mustContain(t, "item", body, `<h1 class="bay-title echo">Disk space media</h1>`, "94",
		`title="Disk space media">Disk space media</a>`, ">Ack<", ">Silence 1h<", ">Silence 8h<", ">Silence 24h<")
}

// A verb marked row is offered on each row of a list too: alerts keep Ack and Silence on
// the row, while films, whose verbs aren't, stay plain rows.
func TestRowVerbs(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/alerts", nil, true)
	bay := bayOf(t, body)
	row := bay[strings.Index(bay, "Disk space media"):]
	row = row[:strings.Index(row, "</li>")]
	mustContain(t, "alert row", row, `class="item-actions"`, `hx-post="/act/alert.update"`, ">Ack<",
		`<select name="ask.silenceHours"`, `>Silence 8h</option>`, ">Silence<")
	_, body, _ = fetch(t, "GET", srv.URL+"/films/new", nil, true)
	if strings.Contains(bayOf(t, body), "item-actions") {
		t.Error("film rows carry buttons")
	}
}

func TestAlertBarCaps(t *testing.T) {
	bar := `name: "many", title: "Many", place: "bar", steps: [{call: "note.list", title: "All"}]`
	alerts := `name: "alerts", title: "Alerts", steps: [{call: "alert.list"}]`
	srv, _ := setup(t, false, Options{}, "alerts.cue", alerts, "many.cue", bar)
	_, page, _ := fetch(t, "GET", srv.URL+"/home", nil, false)
	body := between(hooks(page), `<div class="alert-rows all"`, "</div>")
	rows := strings.Count(body, `<a class="alert`) - strings.Count(body, `<a class="alert more"`)
	if rows != maxAlertRows || !strings.Contains(body, `class="alert more" href="/many/step-1"`) {
		t.Errorf("bar rows = %d:\n%s", rows, body)
	}
}

func TestActions(t *testing.T) {
	srv, fx := setup(t, false, Options{}, "house.cue", houseRoutine)
	line := "House:" + lineOf(fx.Page("House"), "Bleed the radiators")
	form := url.Values{"params": {`{"id":"` + line + `","done":true}`}, "label": {"Done"}, "back": {"/house/jobs"}}
	if code, _, _ := fetch(t, "POST", srv.URL+"/act/task.update", form, false); code != http.StatusForbidden {
		t.Errorf("action without HX-Request = %d", code)
	}
	code, body, _ := fetch(t, "POST", srv.URL+"/act/task.update", form, true)
	if code != 200 {
		t.Fatalf("tick = %d %s", code, body)
	}
	mustContain(t, "tick", body, "Done: Done", `hx-swap-oob="true"`)
	if !strings.Contains(fx.Page("House"), "- [x] Bleed the radiators") {
		t.Errorf("House page after tick:\n%s", fx.Page("House"))
	}

	// A step that asks is a form: its fixed params, and a field per asked param.
	_, body, _ = fetch(t, "GET", srv.URL+"/house/add", nil, true)
	mustContain(t, "ask form", bayOf(t, body), `hx-post="/act/task.create"`, `value="{&#34;list&#34;:&#34;House&#34;}"`, `name="ask.title"`)
	add := url.Values{"params": {`{"list":"House"}`}, "ask.title": {"Clear the gutters"}, "label": {"Add job"}, "back": {"/house/jobs"}}
	code, body, _ = fetch(t, "POST", srv.URL+"/act/task.create", add, true)
	mustContain(t, "add", body, "Done: Add job", "Clear the gutters")
	if code != 200 {
		t.Errorf("add = %d", code)
	}

	empty := url.Values{"params": {`{"list":"House"}`}, "ask.title": {"  "}, "back": {"/house"}}
	_, body, _ = fetch(t, "POST", srv.URL+"/act/task.create", empty, true)
	mustContain(t, "empty answer", body, "Nothing was entered.")

	bad := url.Values{"params": {`{}`}, "back": {"https://example.com/"}}
	if code, _, _ := fetch(t, "POST", srv.URL+"/act/task.update", bad, true); code != 400 {
		t.Errorf("foreign back = %d", code)
	}
	// Only act verbs can be pressed, and their params are checked against the catalog.
	_, body, _ = fetch(t, "POST", srv.URL+"/act/task.list", url.Values{"params": {`{}`}, "back": {"/house"}}, true)
	mustContain(t, "read verb pressed", body, `class="problem"`)
	_, body, _ = fetch(t, "POST", srv.URL+"/act/alert.update", url.Values{"params": {`{"id":"x","silenceHours":5}`}, "back": {"/house"}}, true)
	mustContain(t, "param outside the catalog", body, `class="problem"`)
}

func lineOf(page, text string) string {
	for i, l := range strings.Split(page, "\n") {
		if strings.Contains(l, text) {
			return strconv.Itoa(i + 1)
		}
	}
	return "0"
}

func TestEvents(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Get(srv.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	seen := map[string]bool{}
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() && !(seen["alerts"] && seen["readouts"]) {
		line := sc.Text()
		if ev, ok := strings.CutPrefix(line, "event: "); ok {
			seen[ev] = true
		}
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, "<html") {
			t.Errorf("event carries a whole page: %s", line)
		}
	}
	if !seen["alerts"] || !seen["readouts"] {
		t.Errorf("events seen = %v", seen)
	}
}

func TestStaticAndSkin(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	for _, path := range []string{"/static/vendor/htmx-2.0.11.min.js", "/static/vendor/htmx-ext-sse-2.2.4.js", "/static/boldly.css", "/skin/skin.css"} {
		if code, _, _ := fetch(t, "GET", srv.URL+path, nil, false); code != 200 {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "skin.css"), []byte("/* own skin */"), 0o644)
	own, _ := setup(t, false, Options{Skin: dir})
	_, body, _ := fetch(t, "GET", own.URL+"/skin/skin.css", nil, false)
	if body != "/* own skin */" {
		t.Errorf("external skin = %q", body)
	}
	host, _ := adapter.New(context.Background(), nil)
	if _, err := New(host, Options{Skin: t.TempDir()}); err == nil {
		t.Error("skin dir without skin.css accepted")
	}
}

// Notes' inbox: its open tasks as checkboxes, in page order, and ticked in place.
func TestNotesStation(t *testing.T) {
	srv, fx := setup(t, false, Options{})
	code, body, _ := fetch(t, "GET", srv.URL+"/notes/inbox", nil, false)
	if code != 200 {
		t.Fatalf("notes = %d", code)
	}
	mustContain(t, "station column", body, `class="station station-notes current"`)
	mustContain(t, "bank", bankOf(t, body), ">Inbox<", ">Open tasks<", ">Pages<")
	bay := bayOf(t, body)
	mustContain(t, "inbox", bay, `class="tasks"`, "Book the boiler service", "Return the library books", `hx-post="/act/task.update"`)
	if i, j := strings.Index(bay, "Book the boiler service"), strings.Index(bay, "Return the library books"); i > j {
		t.Error("tasks out of page order")
	}
	if strings.Contains(bay, "Renew the car insurance") {
		t.Error("done task shown")
	}
	_, body, _ = fetch(t, "GET", srv.URL+"/notes/openTasks", nil, true)
	mustContain(t, "open tasks", bayOf(t, body), `<h2 class="group">Inbox</h2>`, `<h2 class="group">House</h2>`, "Bleed the radiators")

	line := "Inbox:" + lineOf(fx.Page("Inbox"), "Return the library books")
	form := url.Values{"params": {`{"id":"` + line + `","done":true}`}, "label": {"Done"}, "back": {"/notes"}}
	if code, _, _ := fetch(t, "POST", srv.URL+"/act/task.update", form, true); code != 200 {
		t.Fatalf("tick = %d", code)
	}
	if !strings.Contains(fx.Page("Inbox"), "- [x] Return the library books") {
		t.Errorf("not ticked:\n%s", fx.Page("Inbox"))
	}
}

// Actions belong to the station whose routine has them: only Notes writes notes.
func TestNotePostOnlyInNotes(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	for _, st := range []string{"home", "films", "machine"} {
		_, body, _ := fetch(t, "GET", srv.URL+"/"+st, nil, false)
		urls := []string{"/" + st}
		for _, b := range strings.Split(bankOf(t, body), `href="`)[1:] {
			urls = append(urls, b[:strings.Index(b, `"`)])
		}
		for _, u := range urls {
			_, body, _ := fetch(t, "GET", srv.URL+u, nil, true)
			if strings.Contains(bayOf(t, body), "/act/note.update") {
				t.Errorf("%s offers to write a note", u)
			}
		}
	}
	_, body, _ := fetch(t, "GET", srv.URL+"/notes/addIdea", nil, true)
	mustContain(t, "notes › write", bayOf(t, body), `hx-post="/act/note.update"`, `name="ask.append"`)
}

// With alerts raised, stations still open on their own buttons: alerts stay in the alert bar.
func TestAlertsStayInTheBar(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	for _, path := range []string{"/home", "/films", "/notes"} {
		for _, htmx := range []bool{false, true} {
			code, body, _ := fetch(t, "GET", srv.URL+path, nil, htmx)
			if code != 200 {
				t.Fatalf("GET %s = %d", path, code)
			}
			if bay := bayOf(t, body); strings.Contains(bay, "The media disk is 94% full") {
				t.Errorf("GET %s (htmx %v): alerts in the bay:\n%s", path, htmx, bay)
			}
			if !htmx {
				mustContain(t, path+" alert bar", body, `class="alert warn`)
			}
		}
	}
	_, body, _ := fetch(t, "GET", srv.URL+"/alerts", nil, false)
	mustContain(t, "all alerts", bayOf(t, body), "The media disk is 94% full")
}

// The bottom-left button leads to routines and adapters, from every page, one press away.
func TestRoutinesButtonEverywhere(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	for _, path := range []string{"/home", "/notes", "/films/films", "/machine", "/alerts/alerts?item=disk-media-full", "/routines"} {
		code, body, _ := fetch(t, "GET", srv.URL+path, nil, false)
		if code != 200 {
			t.Fatalf("GET %s = %d", path, code)
		}
		mustContain(t, path, body, `<button id="deeper" class="deeper`, `href="/routines"`)
	}
	_, body, _ := fetch(t, "GET", srv.URL+"/notes", nil, true)
	if strings.Contains(body, `id="deeper"`) {
		t.Error("press fragments redraw the routines button")
	}
}

func TestRoutinesStation(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	code, body, _ := fetch(t, "GET", srv.URL+"/routines", nil, false)
	if code != http.StatusOK {
		t.Fatalf("routines = %d", code)
	}
	mustContain(t, "bank", bankOf(t, body), ">Each routine<", ">Adapters<")
	mustContain(t, "routines", bayOf(t, body), "Films", `href="/films"`, "Notes", "Machine", "Alerts", "bar")
	if strings.Contains(body, "station-routines") {
		t.Error("routines in the station column")
	}
	_, body, _ = fetch(t, "GET", srv.URL+"/routines/adapters", nil, false)
	mustContain(t, "adapters", bayOf(t, body), "films", "media.play", "notes", "machine", "alert.list", "Add new")
}

// A broken routine file says so calmly; the rest of the frame still works.
func TestBadRoutine(t *testing.T) {
	srv, _ := setup(t, false, Options{}, "bad.cue", `name: "bad", title: "Bad", steps: [{call: "media.list", with: {colour: "red"}}]`,
		"nas.cue", `name: "nas", title: "NAS", steps: [{call: "no.such"}]`)
	code, body, _ := fetch(t, "GET", srv.URL+"/home", nil, false)
	if code != 200 {
		t.Fatalf("home = %d", code)
	}
	// Home still works; the bad one is left out, said once and calmly.
	mustContain(t, "bad routine", bayOf(t, body), `class="notice"`, "1 routine couldn&#39;t be loaded", "bad.cue", "colour", "Why this?")
	if strings.Contains(body, "The routines can&#39;t be loaded.") {
		t.Error("one bad routine still blanks Boldly")
	}
	// One over an adapter this Boldly doesn't have isn't broken: only Routines says it's left out.
	if strings.Contains(body, "nas.cue") {
		t.Error("an absent adapter is called a broken routine")
	}
	_, body, _ = fetch(t, "GET", srv.URL+"/routines", nil, false)
	mustContain(t, "absent adapter", body, "an adapter that isn&#39;t installed here", "no.such")
}

func fetchCSS(t *testing.T, srv *httptest.Server) string {
	_, css, _ := fetch(t, "GET", srv.URL+"/static/boldly.css", nil, false)
	return css
}

// The app installs on a phone: the manifest names an id, a scope and icons that exist at
// the sizes they claim, one of them maskable, and the page links a touch icon.
func TestInstallable(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/house", nil, false)
	mustContain(t, "page", body, `<link rel="icon" href="/static/icon.svg" type="image/svg+xml">`, `<link rel="apple-touch-icon" href="/static/icon-180.png">`)
	_, raw, _ := fetch(t, "GET", srv.URL+"/static/app.webmanifest", nil, false)
	var m struct {
		ID, Name, StartURL, Scope, Display string
		Icons                              []struct{ Src, Sizes, Type, Purpose string }
	}
	if err := json.Unmarshal([]byte(strings.ReplaceAll(raw, "start_url", "starturl")), &m); err != nil {
		t.Fatal(err)
	}
	if m.ID == "" || m.Name != "Boldly" || m.Scope != "/" || m.Display != "standalone" {
		t.Errorf("manifest = %+v", m)
	}
	sizes := map[string]bool{}
	maskable := false
	for _, ic := range m.Icons {
		res, err := http.Get(srv.URL + ic.Src)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.DecodeConfig(res.Body)
		res.Body.Close()
		if err != nil || ic.Type != "image/png" || fmt.Sprintf("%dx%d", img.Width, img.Height) != ic.Sizes {
			t.Errorf("icon %s: %v %dx%d", ic.Src, err, img.Width, img.Height)
		}
		sizes[ic.Sizes] = true
		maskable = maskable || ic.Purpose == "maskable"
	}
	if !sizes["192x192"] || !sizes["512x512"] || !maskable {
		t.Errorf("icons: %v maskable %v", sizes, maskable)
	}
	// Opens without the browser's bars, full screen where the device allows it.
	mustContain(t, "manifest", raw, `"display_override": ["fullscreen", "standalone"]`)
	// A service worker at the root, so Chrome offers to install, and Boldly works away from home
	// (offline_test.go).
	mustContain(t, "page", body, `navigator.serviceWorker.register("/sw.js", { updateViaCache: "none" })`)
	code, sw, h := fetch(t, "GET", srv.URL+"/sw.js", nil, false)
	if code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/javascript") || !strings.Contains(sw, `addEventListener("fetch"`) {
		t.Errorf("sw.js = %d %s:\n%s", code, h.Get("Content-Type"), sw)
	}
}

// The base leaves the page's colours to the skin: it paints no background or text colour on
// the body, which would cover a skin's own (a grey page behind the console's black).
func TestBaseLeavesColourToTheSkin(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	css := fetchCSS(t, srv)
	for _, rule := range regexp.MustCompile(`(?m)^[^{}]*body\.boldly[^{}]*\{[^}]*\}`).FindAllString(css, -1) {
		if regexp.MustCompile(`(^|[;{\s])(background|color)\s*:`).MatchString(rule[strings.Index(rule, "{"):]) {
			t.Errorf("boldly.css colours the body: %s", rule)
		}
	}
}

// A picked letter range or filter is a step of its own in the chain: the header says where you
// are ("A–C") when the bank's lit button already says Films, and back goes to the letters.
func TestChainNamesTheRange(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/films/films?bucket=a-c", nil, false)
	chain := between(body, `<ol id="chain"`, `</ol>`)
	mustContain(t, "range", chain,
		`<li class="up"><a href="/films/films" hx-get="/films/films" hx-target="#bay" hx-push-url="true" title="Back to Films" aria-label="Back to Films">Films</a></li>`,
		`<li class="here" aria-current="location"><a href="/films/films?bucket=a-c"`, `>A–C</a></li>`)
	_, body, _ = fetch(t, "GET", srv.URL+"/films/films?q=tide", nil, false)
	mustContain(t, "filter", between(body, `<ol id="chain"`, `</ol>`), `title="Back to Films"`, `>“tide”</a></li>`)
	// An item opened from a range goes back to that range.
	_, body, _ = fetch(t, "GET", srv.URL+"/films/films?bucket=j-l&item=film-tide", nil, false)
	mustContain(t, "item", between(body, `<ol id="chain"`, `</ol>`), `<li class="up"><a href="/films/films?bucket=j-l"`, `aria-label="Back to J–L">J–L</a></li>`)
}

// Said once, decided on the server: a bay heading the header already says is drawn for screen
// readers only from the first paint, so nothing shows and then goes on load. The header always
// says where you are, even when the bank's lit button says it too.
func TestSaidOnceOnTheServer(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/films/films", nil, false)
	mustContain(t, "films", body, `<li class="here" aria-current="location"><a href="/films/films"`, `<h1 class="bay-title echo">Films</h1>`)
	_, body, _ = fetch(t, "GET", srv.URL+"/films/films?item=film-tide", nil, false)
	mustContain(t, "item", body, `<li class="here" aria-current="location">`, `<h1 class="bay-title echo">The Long Tide</h1>`)
	// A press's fragments say it the same way.
	_, body, _ = fetch(t, "GET", srv.URL+"/films/films", nil, true)
	mustContain(t, "fragments", body, `<li class="here" aria-current`, `<h1 class="bay-title echo">Films</h1>`)
	if strings.Contains(body, `class="here echo"`) {
		t.Error("the header hides where you are")
	}
	// A chain of one (a station that is its only step) keeps it.
	_, body, _ = fetch(t, "GET", srv.URL+"/films/films?bucket=a-c", nil, false)
	mustContain(t, "range", body, `<li class="here" aria-current="location">`)
}

// Every bar routine feeds the one alert bar: what routines told you sits beside raised alerts.
func TestAlertBarMergesBars(t *testing.T) {
	told := `name: "told", title: "Told", place: "bar", order: 1, steps: [{call: "note.list", title: "Told"}]`
	srv, _ := setup(t, true, Options{}, "told.cue", told)
	_, page, _ := fetch(t, "GET", srv.URL+"/home", nil, false)
	body := between(hooks(page), `<div class="alert-rows all"`, "</div>")
	// two alerts fill the rows; the told notes count in the bar's more
	mustContain(t, "merged bar", body, "Disk space media", "Backup failed", `+5 more`)
}

// houseRoutine is a station made in the tests: jobs around the house, from the demo's House
// page, and a press to add one.
const houseRoutine = `name: "house"
title: "House"
place: "station"
order: 2
steps: [
	{call: "task.list", title: "House jobs", as: "jobs", with: {lists: ["House"], tags: ["house"]}},
	{call: "task.create", title: "Add job", as: "add", with: list: "House", ask: ["title"]},
]
`
