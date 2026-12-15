// Package ui is the htmx renderer. Everything it shows is a routine running: a station is a
// routine, each of its top-level steps a button, and the bay shows the result of the last
// press in the shape its verb declares. It knows no domain: verbs, entities and shapes come
// from the adapters' manifests (the catalog), stations from routine files.
//
// Every press is a plain link or form, so the page also works as a static page in any
// browser or webview, and every place has its own URL, so reload and back keep you there.
//
//	/{routine}[/{button}][?item=id&bucket=d-f&q=text]   a place: full page, or fragments
//	POST /act/{verb}                                    run a verb, answer with the place
//	/events                                             server-sent alert bar and readouts
//	/static/..., /skin/...                           vendored htmx, base layout, skin
package ui

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly/person"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/adapter"
	hfetch "github.com/casaide/boldly/fetch"
	"github.com/casaide/boldly/shelf"
	"github.com/casaide/boldly/system"
	"github.com/casaide/boldly/view"
)

//go:embed templates static skin
var embedded embed.FS

// Options configures the renderer.
type Options struct {
	// Skin is the theme everyone starts on: a theme's name ("boldly"), or a folder with
	// skin.css. A built-in theme's folder (skins/boldly) takes that theme's place; any other
	// joins the list under its name.
	Skin string
	// Themes are more looks to offer beside the built-in ones, such as a skin of your own
	// carried in your binary.
	Themes []Theme
	// Routines are the folders whose .cue files are the routines: stations, the alert bar,
	// readouts and the rest. Later folders may not reuse a name.
	Routines []string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Switches hand shared devices to someone for a while; nil turns switching off.
	Switches *person.Switches
	// People looks up a household member by id, to name them.
	People func(id string) (person.Person, bool)
	// Links keeps the accounts people link themselves; nil turns linking off.
	Links *person.Links
	// State is the folder Boldly keeps its own data in (what routines that run by themselves
	// remember); "" keeps it only while Boldly runs.
	State string
	// Systems adds and removes systems from Settings › Sources; nil when this Boldly keeps
	// no data of its own to keep them in.
	Systems Systems
	// Shelf keeps copies of what plays here on this device, and places reported while its
	// source couldn't hear; nil offers no downloads.
	Shelf *shelf.Shelf
}

// Systems are the systems added in Boldly. Adding or removing one builds Boldly again with it.
type Systems interface {
	Kinds() []system.Kind
	Added() ([]system.System, error)
	Add(system.System) error
	Remove(kind string) error
	// Export is this Boldly's setup (systems and routines, no secrets) as CUE.
	Export() ([]byte, error)
	// Import takes a setup: from a file, or (Pull) from the Boldly at an address.
	Import(setup []byte, from string) (system.Imported, error)
	Pull(ctx context.Context, addr string) (system.Imported, error)
}

// UI serves the htmx renderer.
type UI struct {
	opts   Options
	host   *adapter.Host
	store  *store
	tpl    *template.Template
	static http.Handler
	files  map[string]fs.FS // "static": what the service worker keeps, with every theme's files

	themes   []Theme       // the looks people may choose, in Settings › This screen
	defTheme string        // the theme of whoever hasn't chosen one
	chosen   *themeChoices // each person's choice

	readoutsMu   sync.Mutex
	bankCache    map[string]bankReading               // by person id and button path
	stationCache map[string]map[string]StationReadout // by person id

	sched schedule
	reads reads // the composer's recent answers from sources
}

// New returns the renderer's handler; mount it at /.
func New(host *adapter.Host, opts Options) (*UI, error) {
	var u *UI
	// file is a frame file's address with the version of all of them: a page asks for the
	// files of its own Boldly, never a copy an older service worker kept.
	file := func(p string) string { _, v := u.assets(); return p + "?v=" + v }
	tpl, err := template.New("").Funcs(funcs).Funcs(template.FuncMap{"file": file}).ParseFS(embedded, "templates/*.html")
	if err != nil {
		return nil, err
	}
	static, _ := fs.Sub(embedded, "static")
	themes, def, err := themesWith(opts.Skin, opts.Themes...)
	if err != nil {
		return nil, fmt.Errorf("skin: %w", err)
	}
	chosen := &themeChoices{}
	if opts.State != "" {
		chosen.dir = filepath.Join(opts.State, "theme")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	u = &UI{
		opts: opts, host: host, store: &store{dirs: opts.Routines}, tpl: tpl,
		static: http.StripPrefix("/static/", noCache(http.FileServerFS(static))), // asked again each time: a new Boldly is seen at once
		files:  map[string]fs.FS{"static": static},
		themes: themes, defTheme: def, chosen: chosen,
	}
	if _, err := u.store.load(host.Catalog(), ""); err != nil {
		log.Printf("ui: routines: %v", err) // shown in the bay until fixed; the files are read again
	}
	return u, nil
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// ServeHTTP routes by hand: /{routine}/{button} would clash with /static/{file} in a ServeMux.
func (u *UI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if old, ok := strings.CutPrefix(r.URL.Path, "/ui"); ok && (old == "" || old[0] == '/') {
		// Boldly moved from /ui to the root: old links, bookmarks and presses land in the same place.
		to := "/" + strings.TrimPrefix(old, "/")
		if r.URL.RawQuery != "" {
			to += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, to, http.StatusPermanentRedirect)
		return
	}
	rest := strings.Trim(r.URL.Path, "/")
	first, _, _ := strings.Cut(rest, "/")
	r = r.WithContext(context.WithValue(r.Context(), originKey{}, origin(r)))
	whose(w, r)
	switch {
	case first == "static" && r.Method == http.MethodGet:
		u.static.ServeHTTP(w, r)
	case first == "skin" && r.Method == http.MethodGet:
		u.serveSkin(w, r)
	case rest == "sw.js" && r.Method == http.MethodGet:
		u.serviceWorker(w)
	case rest == "events" && r.Method == http.MethodGet:
		u.events(w, r)
	case first == readingID && r.Method == http.MethodGet:
		u.reading(w, r, strings.TrimPrefix(rest, readingID+"/"))
	case first == accountsID && r.Method == http.MethodPost:
		u.link(w, r, strings.TrimPrefix(strings.TrimPrefix(rest, accountsID), "/"))
	case rest == settingsID+"/setup.cue" && r.Method == http.MethodGet:
		u.exportSetup(w, r)
	case rest == settingsID+"/sources" && r.Method == http.MethodPost:
		u.addSystem(w, r)
	case rest == settingsID && r.Method == http.MethodGet:
		http.Redirect(w, r, "/settings/screen", http.StatusFound)
	case first == switchID:
		u.switchPlace(w, r, strings.TrimPrefix(strings.TrimPrefix(rest, switchID), "/"))
	case first == deeperID && !maker(r.Context()):
		http.NotFound(w, r) // making routines is for admins
	case rest == collectionPath && r.Method == http.MethodGet:
		u.newCollection(w, r, collectionForm{}, "", nil)
	case rest == collectionPath && r.Method == http.MethodPost:
		u.makeCollection(w, r)
	case rest == composePath && r.Method == http.MethodGet:
		u.composePage(w, r)
	case rest == deeperID+"/bench":
		http.Redirect(w, r, "/"+composePath, http.StatusMovedPermanently)
	case rest == deeperID+"/remove" && r.Method == http.MethodPost:
		u.removeRoutine(w, r)
	case rest == composePath && r.Method == http.MethodPost:
		u.composePost(w, r)
	case first == "run" && r.Method == http.MethodPost:
		u.runPress(w, r, strings.TrimPrefix(rest, "run/"))
	case rest == "screen" && r.Method == http.MethodPost:
		u.screenPost(w, r)
	case rest == playedPath && r.Method == http.MethodPost:
		u.played(w, r)
	case first == "act" && r.Method == http.MethodPost:
		u.act(w, r, strings.TrimPrefix(rest, "act/"))
	case rest == "" && r.Method == http.MethodGet:
		set, err := u.routines(r.Context())
		var st []*routine.Routine
		if err == nil {
			st = u.stations(r.Context(), set)
		}
		if len(st) == 0 {
			to := "/" + deeperID
			if !maker(r.Context()) {
				to = "/" + settingsID
			}
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		http.Redirect(w, r, "/"+st[0].Name, http.StatusFound)
	case r.Method == http.MethodGet:
		loc, ok := parseLocation(rest, r.URL.Query())
		if !ok {
			http.NotFound(w, r)
			return
		}
		u.location(w, r, loc, "", nil)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// routines is the routine set for the current catalog.
// routines is the routine set the person asking sees.
func (u *UI) routines(ctx context.Context) (*routine.Set, error) {
	return u.store.load(u.host.Catalog(), whoID(ctx))
}

// whoID is the person asking, by id: the owner on a Boldly for one.
func whoID(ctx context.Context) string {
	if p, ok := person.From(ctx); ok {
		return p.ID
	}
	return person.Owner.ID
}

// Location is where the user is: a routine, one of its buttons, and optionally one item of
// what that button shows. Bucket and Q narrow a browsable list. Play plays the item here with
// the Audio and Sub tracks (-1: default, off).
type Location struct {
	Routine string
	Button  string
	Bucket  string
	Q       string
	In      string // a filter routine the list is narrowed by: ?in=watch-list
	Item    string
	Play    bool
	At      int // second to start playing here at; -1: where the person left off
	Audio   int
	Sub     int
	Page    int // a later page of a long list, asked for as its end comes into view; not part of the address
	// Export asks for the whole list as plain text to copy out (?as=text); not part of the address.
	Export bool
	// Picks are where this screen last sent each target verb (a device to play on), by verb;
	// kept in cookies, not part of the address. None: this screen.
	Picks map[string]string
	// Screen is what this screen chose for itself (cookies, not in the URL).
	Screen Screen
}

func validName(s string) bool {
	return s != "" && len(s) <= 64 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

func validButton(s string) bool {
	return s != "" && len(s) <= 64 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") == ""
}

func parseLocation(rest string, q url.Values) (Location, bool) {
	parts := strings.Split(rest, "/")
	if len(parts) > 2 || !validName(parts[0]) || len(parts) == 2 && !validButton(parts[1]) {
		return Location{}, false
	}
	loc := Location{Routine: parts[0], Item: q.Get("item"), At: -1, Audio: -1, Sub: -1, Q: cleanQuery(q.Get("q"))}
	if len(parts) == 2 {
		loc.Button = parts[1]
	}
	if b := q.Get("bucket"); validBucket(b) {
		loc.Bucket = b
	}
	if in := q.Get("in"); validName(in) {
		loc.In = in
	}
	if n, err := strconv.Atoi(q.Get("page")); err == nil && n > 1 && n < 1000 {
		loc.Page = n
	}
	loc.Export = q.Get("as") == "text"
	if loc.Item != "" {
		loc.Play = q.Get("play") == "here"
		if n, err := strconv.Atoi(q.Get("at")); err == nil && n >= 0 && loc.Play {
			loc.At = n
		}
		if n, err := strconv.Atoi(q.Get("audio")); err == nil && n >= 0 {
			loc.Audio = n
		}
		if n, err := strconv.Atoi(q.Get("sub")); err == nil && n >= 0 {
			loc.Sub = n
		}
	}
	return loc, true
}

// URL is the location's address.
func (l Location) URL() string {
	s := "/" + l.Routine
	if l.Button != "" {
		s += "/" + l.Button
	}
	q := url.Values{}
	if l.Bucket != "" {
		q.Set("bucket", l.Bucket)
	}
	if l.Q != "" {
		q.Set("q", l.Q)
	}
	if l.In != "" {
		q.Set("in", l.In)
	}
	if l.Item != "" {
		q.Set("item", l.Item)
		if l.Play {
			q.Set("play", "here")
			if l.At >= 0 {
				q.Set("at", strconv.Itoa(l.At))
			}
			if l.Audio >= 0 {
				q.Set("audio", strconv.Itoa(l.Audio))
			}
			if l.Sub >= 0 {
				q.Set("sub", strconv.Itoa(l.Sub))
			}
		}
	}
	if len(q) == 0 {
		return s
	}
	return s + "?" + q.Encode()
}

// Crumb is one step of the press chain.
type Crumb struct {
	Label string
	URL   string
}

// Page is everything the frame template draws for one location.
type Page struct {
	Loc      Location
	Title    string
	Home     string
	Stations []StationLink
	Buttons  []Crumb           // the routine's buttons: the bank
	Tools    []Tool            // presses on the bank before the buttons: what the bay is working on
	Readings map[string]string // bank button URL -> where its short reading comes from, for those that read
	Current  string            // URL of the pressed button
	Here     string            // the button as browsed: its bucket or filter, which items go back to
	Chain    []Crumb
	Bay      Bay
	Alerts   AlertBar
	Readouts Readouts
	Flash    string
	Undo     *view.Button // takes back the press the flash is about
	Who      string       // the person asking, when Boldly serves a household
	WhoURL   string       // where Who leads: their accounts, or on a shared screen the switch
	Maker    bool         // the person may make routines: Routines is offered
	Borrowed *Borrowed    // a shared screen switched to someone for now
	Notice   *Problem     // routines left out
	Why      *Why         // what made the page, for "Why this?"; nil: Boldly itself
}

// StationLink is a station bank entry, with its short readout.
type StationLink struct {
	ID, Label, URL string
	Current        bool
	Readout        StationReadout
}

// Bay is the working area: what the pressed button shows, or the one item picked.
type Bay struct {
	Title      string
	Views      []view.View
	Form       *view.Button // an act button that asks first
	Empty      string
	EmptyNext  *Crumb // the step an empty result offers instead
	Headline   *Headline
	From       string // who answered, and when: "Netdata · 14:11"
	Problems   []Problem
	Item       *ItemBay // set when an item is picked
	Deeper     *Deeper  // set on the Routines place
	Accounts   *AccountsBay
	Switch     *SwitchBay
	Settings   *SettingsBay
	Library    *Library       // set on a browsable list: letters and filter
	Composer   *Composer      // the composer in Routines: a routine put together with presses
	Collection *CollectionBay // New collection in Routines
	// CopyOut is where the bay's list is all plain text, to copy or share; Export is that text.
	CopyOut string
	Export  *ExportBay
}

func (u *UI) location(w http.ResponseWriter, r *http.Request, loc Location, flash string, problem *Problem, undo ...view.Button) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if loc.Play { // playing here: this screen is where it plays next time too
		for _, c := range r.Cookies() {
			if strings.HasPrefix(c.Name, pickCookie) {
				http.SetCookie(w, &http.Cookie{Name: c.Name, Path: "/", MaxAge: -1})
			}
		}
		loc.Picks = map[string]string{}
	}
	if loc.Picks == nil {
		loc.Picks = picks(r)
	}
	if loc.Screen == (Screen{}) {
		loc.Screen = screenOf(w, r)
	}
	p, status := u.page(ctx, loc)
	if flash != "" {
		p.Flash = flash
	}
	if len(undo) > 0 {
		p.Undo = &undo[0]
	}
	if problem != nil {
		p.Bay.Problems = append([]Problem{*problem}, p.Bay.Problems...)
	}
	u.render(w, r.WithContext(ctx), p, status)
}

// render writes a page, whole or as the fragments of a press.
func (u *UI) render(w http.ResponseWriter, r *http.Request, p Page, status int) {
	ctx := r.Context()
	th := u.theme(ctx) // every page wears the person's theme, however it was drawn
	p.Loc.Screen.Theme, p.Loc.Screen.Frame = th.Name, th.Frame
	fragment := r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true"
	name := "page"
	if fragment {
		name = "fragments"
	} else {
		qctx, cancel := quick(ctx) // the frame is drawn with what is known: the event stream brings news
		defer cancel()
		p.Alerts, p.Readouts = u.alertBar(qctx), u.readouts(qctx)
	}
	if set, err := u.routines(ctx); err == nil {
		ro := u.cachedReadouts(ctx, set)
		for i := range p.Stations {
			p.Stations[i].Readout = ro[p.Stations[i].ID]
		}
	}
	p.Chain = collapse(p.Chain)
	said := saidOnce(&p)
	var data any = p
	if fragment && p.Loc.Page > 1 && len(p.Bay.Views) == 1 && p.Bay.Views[0].List != nil {
		// A later page of a long list: its rows alone, appended where the list ends.
		name, data = "rows", map[string]any{"L": p.Bay.Views[0].List, "Back": p.Loc.URL(), "Here": p.Here}
	}
	var buf bytes.Buffer
	if err := u.tpl.ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("ui: %s: %v", name, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Vary", "HX-Request")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	w.Write(bayTitle.ReplaceAllFunc(buf.Bytes(), func(h []byte) []byte {
		t := bayTitle.FindSubmatch(h)[1]
		if !said[strings.ToLower(html.UnescapeString(string(t)))] {
			return h
		}
		return append(append([]byte(`<h1 class="bay-title echo">`), t...), "</h1>"...)
	}))
}

var bayTitle = regexp.MustCompile(`<h1 class="bay-title">([^<]*)</h1>`)

// saidOnce decides what is said once, before the page is drawn, so nothing shows and then goes:
// a bay heading goes when the header (the chain's last step) or the bank's lit button says it.
// The header itself always says where you are. It returns the headings to keep for screen
// readers only, lower case.
func saidOnce(p *Page) map[string]bool {
	said := map[string]bool{}
	n := len(p.Chain)
	if n == 0 {
		return said
	}
	last := strings.ToLower(p.Chain[n-1].Label)
	lit, others := "", false // a bank of only the page you're on isn't drawn, so says nothing
	for _, b := range p.Buttons {
		if b.URL == p.Current {
			lit = strings.ToLower(b.Label)
		} else {
			others = true
		}
	}
	if !others {
		lit = ""
	}
	for _, w := range []string{last, lit} {
		if w != "" {
			said[w] = true
		}
	}
	return said
}

// collapse folds a crumb into the one before it when they say the same thing (a station
// and its button both called Routines): the chain never repeats itself. The deeper place wins.
func collapse(chain []Crumb) []Crumb {
	out := chain[:0:0]
	for _, c := range chain {
		if n := len(out); n > 0 && strings.EqualFold(out[n-1].Label, c.Label) {
			out[n-1] = c
			continue
		}
		out = append(out, c)
	}
	return out
}

// Tool is a press on the bank for the bay's work: a link, or a form posted with Post.
type Tool struct {
	Label, URL string
	Key        string // its access key, for a keyboard
	Post       []Hidden
}

// frame is a page with the station column, home and chain start for routine r.
func (u *UI) frame(ctx context.Context, set *routine.Set, loc Location, title string) Page {
	p := Page{Loc: loc, Title: title, Home: "/", Maker: maker(ctx)}
	p.Notice = u.store.notice(u.host.Catalog(), whoID(ctx))
	if a := u.store.absent(u.host.Catalog(), whoID(ctx)); a != nil && loc.Routine == deeperID {
		if p.Notice == nil {
			p.Notice = a
		} else {
			p.Notice = &Problem{Summary: p.Notice.Summary + " " + a.Summary, Detail: p.Notice.Detail + "\n" + a.Detail, Calm: true}
		}
	}
	if who, ok := person.From(ctx); ok && who.ID != person.Owner.ID {
		p.Who, p.WhoURL = who.Name, "/"+accountsID
		if d, ok := person.DeviceFrom(ctx); ok && d.Shared && u.opts.Switches != nil {
			p.WhoURL = "/" + switchID
		}
		p.Borrowed = u.borrowed(ctx)
	}
	if set != nil {
		for _, s := range u.stations(ctx, set) {
			p.Stations = append(p.Stations, StationLink{ID: s.Name, Label: s.Title, URL: "/" + s.Name, Current: s.Name == loc.Routine})
		}
	}
	if set != nil || loc.Routine == settingsID {
		p.Stations = append(p.Stations, StationLink{ID: settingsID, Label: "Settings", URL: "/" + settingsID, Current: loc.Routine == settingsID})
	}
	p.Chain = []Crumb{{title, "/" + loc.Routine}}
	return p
}

// sees reports whether the person asking may see the routine at all: its role is theirs.
func sees(ctx context.Context, rt *routine.Routine) bool {
	return person.Allowed(ctx, person.Role(rt.Role))
}

// maker reports whether the person asking may make routines: Routines and the composer.
func maker(ctx context.Context) bool { return person.Allowed(ctx, person.Admin) }

// pickID is the button of a routine made for items, opened on its own: which item.
const pickID = "pick"

// buttons are the routine's buttons the person asking may press.
func (u *UI) buttons(ctx context.Context, rt *routine.Routine) []routine.Button {
	if !sees(ctx, rt) {
		return nil
	}
	// A collection or filter shows what it holds as their own list (films as film cards),
	// narrowed to it, not the rows it is kept in.
	if (rt.Place == "collection" || rt.Place == "filter") && rt.On != "" && u.listOf(ctx, rt.On) != "" {
		id := "kept"
		if bs := rt.Buttons(); len(bs) > 0 {
			id = bs[0].ID
		}
		return []routine.Button{{ID: id, Run: rt.Name, Title: rt.Title}}
	}
	// A routine made for items, opened on its own, asks which item first: its one button
	// lists what it is for, and the item picked there offers the routine as its press.
	if rt.Item != "" && rt.On != "" && rt.Place == "" {
		if list := u.listOf(ctx, rt.On); list != "" {
			return []routine.Button{{ID: pickID, Title: "Which one?", Call: list}}
		}
		return nil
	}
	var out []routine.Button
	for _, b := range rt.Buttons() {
		switch {
		case b.Call != "" && !u.host.Allowed(ctx, b.Call):
		case b.Run != "" && u.inlineRun(ctx, b) != nil && len(u.buttons(ctx, u.inlineRun(ctx, b))) == 0:
		default:
			out = append(out, b)
		}
	}
	return out
}

// inlineRun is the routine a button runs in place: a run of a routine that is not a station
// shows everything that routine reads, together ("This server": CPU, RAM, load). A run of a
// station goes there instead, and gives nil.
func (u *UI) inlineRun(ctx context.Context, b routine.Button) *routine.Routine {
	if b.Run == "" {
		return nil
	}
	set, err := u.routines(ctx)
	if err != nil {
		return nil
	}
	if sub := set.Get(b.Run); sub != nil && sub.Place != "station" {
		return sub
	}
	return nil
}

// stations are the stations the person asking has a button on.
func (u *UI) stations(ctx context.Context, set *routine.Set) []*routine.Routine {
	var out []*routine.Routine
	for _, s := range set.Stations() {
		if len(u.buttons(ctx, s)) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// page runs the pressed button of the routine and lays out the bay.
func (u *UI) page(ctx context.Context, loc Location) (Page, int) {
	set, err := u.routines(ctx)
	if loc.Routine == deeperID {
		return u.deeper(ctx, set, err, loc), http.StatusOK
	}
	if loc.Routine == settingsID {
		return u.settings(ctx, set, loc)
	}
	if loc.Routine == accountsID {
		return u.accounts(ctx, set, loc, nil, "")
	}
	if err != nil {
		p := u.frame(ctx, nil, loc, "Routines")
		p.Bay.Problems = []Problem{{Summary: "The routines can't be loaded.", Detail: err.Error()}}
		return p, http.StatusOK
	}
	rt := set.Get(loc.Routine)
	if rt != nil && len(u.buttons(ctx, rt)) == 0 {
		rt = nil // nothing in it this person may press
	}
	if rt == nil {
		p := u.frame(ctx, set, loc, "Not found")
		p.Bay.Problems = []Problem{{Summary: fmt.Sprintf("There is no routine %q.", loc.Routine)}}
		return p, http.StatusNotFound
	}
	p := u.frame(ctx, set, loc, rt.Title)
	buttons := u.buttons(ctx, rt)
	var pressed *routine.Button
	for i, b := range buttons {
		target := Location{Routine: rt.Name, Button: b.ID}.URL()
		inline := u.inlineRun(ctx, b) != nil
		if b.Run != "" && !inline {
			target = "/" + b.Run
		}
		p.Buttons = append(p.Buttons, Crumb{b.Title, target})
		if vb, ok := u.host.Catalog().Verb(b.Call); ok && vb.Tier == "read" {
			if p.Readings == nil {
				p.Readings = map[string]string{}
			}
			p.Readings[target] = "/" + readingID + "/" + rt.Name + "/" + b.ID
		}
		if b.ID == loc.Button || loc.Button == "" && i == 0 && (b.Run == "" || inline) {
			pressed = &buttons[i]
		}
	}
	if pressed == nil {
		if loc.Button != "" {
			p.Bay.Problems = []Problem{{Summary: fmt.Sprintf("%s has no button %q.", rt.Title, loc.Button)}}
			return p, http.StatusNotFound
		}
		p.Bay.Empty = "Pick a button."
		return p, http.StatusOK
	}
	loc.Button = pressed.ID
	p.Loc = loc
	p.Current = Location{Routine: rt.Name, Button: pressed.ID}.URL()
	here := Location{Routine: rt.Name, Button: pressed.ID, Bucket: loc.Bucket, Q: loc.Q, In: loc.In}
	p.Here = here.URL()
	p.Chain = append(p.Chain, Crumb{pressed.Title, p.Current})
	p.Title = pressed.Title
	p.Bay = u.press(ctx, *pressed, loc, here)
	// A picked range or filter is where you are, a step of its own: back goes to the letters.
	if l := p.Bay.Library; l != nil && l.Narrow != "" {
		p.Chain = append(p.Chain, Crumb{l.Narrow, here.URL()})
	}
	p.Why = u.whyOf(rt, *pressed)
	if p.Bay.Empty != "" {
		// Nothing in it: the routine's own words, and the next step it offers.
		if pressed.Empty != "" {
			p.Bay.Empty = pressed.Empty
		}
		if l := p.Bay.Library; l != nil && l.In != "" && loc.Q == "" {
			// A filter routine that keeps nothing says so, and clears.
			p.Bay.Empty = "Nothing in " + l.In
			all := here
			all.In = ""
			p.Bay.EmptyNext = &Crumb{"Show all", all.URL()}
		}
		if loc.Q != "" {
			// A filter that matched nothing says so, and clears.
			p.Bay.Empty = fmt.Sprintf("Nothing matches “%s”", loc.Q)
			all := here
			all.Q = ""
			p.Bay.EmptyNext = &Crumb{"Show all", all.URL()}
		}
		for _, b := range buttons {
			if b.ID == pressed.EmptyGo && pressed.EmptyGo != "" && loc.Q == "" {
				p.Bay.EmptyNext = &Crumb{b.Title, Location{Routine: rt.Name, Button: b.ID}.URL()}
			}
		}
	}
	if loc.Item != "" {
		at, _ := u.asList(ctx, *pressed)
		item, title, err := u.item(ctx, at, loc, here)
		var un *adapter.Unavailable
		switch {
		case errors.As(err, &un):
			p.Bay.Problems = append(p.Bay.Problems, u.awayProblem(un))
		case err != nil:
			p.Flash = itemTrouble(err, u.host.Availability(u.host.Source(at.Call)).Source)
		default:
			if a := u.host.Availability(u.host.Source(at.Call)); !a.Up {
				p.Bay.Problems = append(p.Bay.Problems, u.awayProblem(&adapter.Unavailable{Availability: a, Last: true, LastAt: a.Since}))
			}
			p.Bay.Item, p.Title = item, title
			p.Chain = append(p.Chain, Crumb{title, Location{Routine: rt.Name, Button: pressed.ID, Bucket: loc.Bucket, Q: loc.Q, In: loc.In, Item: loc.Item, Audio: -1, Sub: -1}.URL()})
		}
	}
	p.Bay.Problems = onceEach(p.Bay.Problems)
	return p, http.StatusOK
}

// pageSize is how many rows a long list draws at once; the next page loads as its end comes into view.
const pageSize = 60

// pageURL is the address of page n of the list at here.
func pageURL(here Location, n int) string {
	u := here.URL()
	if strings.Contains(u, "?") {
		return u + "&page=" + strconv.Itoa(n)
	}
	return u + "?page=" + strconv.Itoa(n)
}

// press runs a button: a read shows its result, an act that asks shows its form.
func (u *UI) press(ctx context.Context, b routine.Button, loc, here Location) Bay {
	if l, in := u.asList(ctx, b); in != "" {
		// A button that runs a filter shows what it keeps: a list of what it is on.
		loc.In = in
		return u.press(ctx, l, loc, here)
	}
	if sub := u.inlineRun(ctx, b); sub != nil {
		bay := Bay{Title: b.Title}
		for _, sb := range u.buttons(ctx, sub) {
			if vb, _ := u.host.Catalog().Verb(sb.Call); sb.Call == "" || vb.Tier != "read" {
				continue
			}
			one := u.press(ctx, sb, Location{}, here)
			for i := range one.Views {
				one.Views[i].Heading = sb.Title
			}
			bay.Views = append(bay.Views, one.Views...)
			bay.Problems = append(bay.Problems, one.Problems...)
		}
		return bay
	}
	cat := u.host.Catalog()
	vb, _ := cat.Verb(b.Call)
	bay := Bay{Title: b.Title}
	if vb.Tier == "act" {
		btn := u.actButton(cat, vb, b.Title, b.With, b.Ask)
		bay.Form = &btn
		return bay
	}
	params := map[string]any{}
	for k, v := range b.With {
		params[k] = v
	}
	if vb.Browse {
		bay.Library = browse(params, loc)
	}
	if chips := u.filterChips(ctx, vb, loc); len(chips) > 0 {
		if bay.Library == nil {
			bay.Library = &Library{URL: Location{Routine: loc.Routine, Button: loc.Button}.URL(), NoSearch: true}
		}
		bay.Library.Filters = chips
		if keep, title, err := u.kept(ctx, vb, loc); err != nil {
			bay.Problems = append(bay.Problems, Problem{Summary: title + " couldn't be read, so the whole list is here.", Detail: err.Error()})
		} else if keep != nil {
			bay.Library.In, bay.Library.URL = title, Location{Routine: loc.Routine, Button: loc.Button, In: loc.In}.URL()
			if bay.Library.Narrow == "" {
				bay.Library.Narrow = title
			} else {
				bay.Library.Narrow += " in " + title // “bra” in Watch list
			}
			if len(keep) == 0 {
				bay.Empty = "Nothing here."
				return bay
			}
			params["ids"] = keep
		}
	}
	page := max(loc.Page, 1)
	if vb.Pages && loc.Export {
		params["limit"], params["start"] = exportMax, 0
	} else if vb.Pages {
		params["limit"], params["start"] = pageSize, (page-1)*pageSize
	}
	res, err := u.host.Call(ctx, b.Call, params)
	var stale *adapter.Unavailable
	if errors.As(err, &stale) && stale.Last != nil {
		// Its source is away: what it said last, said so.
		res, err = stale.Last, nil
		bay.Problems = append(bay.Problems, u.awayProblem(stale))
	}
	if err != nil {
		if !hfetch.IsNotFound(err) {
			bay.Problems = append(bay.Problems, u.readProblem(b.Call, err))
		} else {
			bay.Empty = "Nothing here yet."
		}
		return bay
	}
	ent, _ := cat.Entity(vb.Result)
	v, objs := view.Result(res, vb, ent, u.opts.Now())
	u.inline(ctx, &v, objs, cat, vb.Result)
	bay.Headline = headline(v) // of the whole list, before it is cut into pages
	switch {
	case v.Kind != view.KindList, loc.Export:
	case vb.Pages:
		// The source gave this page: there is more while it counts past it.
		if (page-1)*pageSize+len(v.List.Items) < v.List.Total {
			v.List.More = pageURL(here, page+1)
		}
	case len(v.List.Items) > pageSize:
		items := v.List.Items[min((page-1)*pageSize, len(v.List.Items)):]
		if len(items) > pageSize {
			items = items[:pageSize]
			v.List.More = pageURL(here, page+1)
		}
		list := *v.List
		list.Items = items
		v.List = &list
	}
	bay.Views = []view.View{v}
	if text, ok := exportText(v); ok {
		if loc.Export {
			bay.Export = &ExportBay{Title: b.Title, Text: text, Back: here.URL()}
		} else {
			bay.CopyOut = exportURL(here)
		}
	}
	if bay.Headline != nil {
		bay.Headline.Noun = strings.ToLower(b.Title)
		if bay.Library != nil && bay.Library.Narrow != "" && bay.Headline.Word == "" {
			bay.Headline.Word = "in " + bay.Library.Narrow // 98 films in A–C, where the button says all 818
		}
	}
	bay.From = u.host.Source(b.Call) + " · " + u.opts.Now().Format("15:04") // the verb itself is behind Why this?
	if stale != nil {
		bay.From = u.host.Source(b.Call) + " · as of " + u.clock(stale.LastAt)
	}
	if v.Empty() {
		bay.Empty = "Nothing here."
	}
	return bay
}

// pickCookie prefixes the cookie that keeps where this screen last sent a target verb.
const pickCookie = "pick."

// picks reads where this screen last sent each target verb, from its cookies.
func picks(r *http.Request) map[string]string {
	out := map[string]string{}
	for _, c := range r.Cookies() {
		if verb, ok := strings.CutPrefix(c.Name, pickCookie); ok {
			if v, err := url.QueryUnescape(c.Value); err == nil {
				out[verb] = v
			}
		}
	}
	return out
}
