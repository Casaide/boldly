package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/routine"
)

// composePath is the composer: Routines' first page, where a routine is put together with
// presses, read as pseudo-code, and seen running as it is built.
const composePath = deeperID + "/compose"

// keysPerPage is how many keys a page of what fits holds, before More.
const keysPerPage = 17

// Hidden is one hidden form field.
type Hidden struct{ Name, Value string }

// Composer is the composer's bay: the draft as one run of parts with a cursor, what the
// picked part is and does (or what the draft does now), the keys that fit at the cursor,
// and the soft keys. Everything is in the address: back, reload and a bookmark keep it.
type Composer struct {
	Name    string // my.<name> as it would be kept
	Kept    bool   // a routine of theirs has this name
	Parts   []Part
	Info    *ComposeInfo
	Screen  *Viewscreen // what the step gives, drawn; or the input for a blank
	Edit    *ComposeEdit
	Keys    []ComposeKey
	Fits    string // "fits after volume.list · inside each"
	Page    string // "1/3"
	More    string // the next page of keys, or ""
	Back    string
	Save    string // where Save goes: the naming form
	Saving  string // its label: "Save", or "Save my.movie-night" once it has a name
	Naming  *ComposeName
	Ring    *Ring    // a held key's group, open over the keys
	Console *Console // on a wide screen: one group open as a ring console, the rest a bank
	State   []Hidden
	Warn    []string // what is likely a mistake, said on its step
	Erase   string   // ⌫: takes away the step before the cursor
	Said    string   // what the last press did (Run, Save), in the panel: nothing moves
	SaidNo  bool     // it failed
}

// Part is one part of the draft as it reads.
type Part struct {
	compose.Tok
	URL    string // a tap: put the cursor here, pick the step, or open the value
	Live   string // the value the step gives now, small beside it
	Bad    string // why it can't run, or a warning
	Picked bool
}

// ComposeInfo is what is said under the draft: the picked step, or what the draft does now.
type ComposeInfo struct {
	Head   string
	Lines  []Pair
	Remove string // takes the picked step away
	After  string // puts the cursor after it
	Inside string // for a routine it runs: opens its steps in place, or closes them
	Opened bool   // they are open
}

// Pair is one line of the info: a word and what it says.
type Pair struct{ K, V string }

// ComposeEdit is one value opened: what it can be, or typed.
type ComposeEdit struct {
	Field   string
	Title   string
	Choices []Pick
	Typed   string // its value as text, for the box
	Form    []Hidden
	Clear   string // takes the value away
	Padded  bool   // the viewscreen's pad types it: no box
}

// Pick is one press that sets a value.
type Pick struct{ Label, Sub, URL string }

// ComposeKey is one key: a routine that fits at the cursor.
type ComposeKey struct {
	Cat, Fn, Note, Hue, URL string
	Hold                    string // a long press, or Shift+Enter: its group's ring
}

// ComposeName is naming the draft to keep it.
type ComposeName struct {
	Title string
	Form  []Hidden
}

type composeState struct {
	d      compose.Draft
	cur    string
	sel    string
	field  string
	page   int
	name   bool     // the naming form is open
	ring   string   // the group whose ring is open
	group  string   // the group whose keys fill the grid, or "" for the likeliest and the groups
	view   string   // how the screen draws the step: plot, table, raw, step...
	item   int      // an item picked on the screen, from 1; 0 for none
	typing string   // what has been typed on the pad for the open value
	dock   string   // the group open on the console, on a wide screen
	open   []string // the routines run by it shown opened in place: their step paths
}

func readCompose(q url.Values) composeState {
	s := composeState{d: compose.Read(q.Get("d")), cur: q.Get("c"), sel: q.Get("sel"), field: q.Get("f"), name: q.Get("name") != ""}
	if !pathRE.MatchString(s.cur) {
		s.cur = strconv.Itoa(len(s.d.Steps))
	}
	if s.sel != "start" && !pathRE.MatchString(s.sel) {
		s.sel = ""
	}
	if !fieldRE.MatchString(s.field) {
		s.field = ""
	}
	s.page, _ = strconv.Atoi(q.Get("pg"))
	if r := q.Get("r"); catRE.MatchString(r) {
		s.ring = r
	}
	if g := q.Get("g"); catRE.MatchString(g) {
		s.group = g
	}
	if v := q.Get("vw"); catRE.MatchString(v) {
		s.view = v
	}
	if g := q.Get("dk"); catRE.MatchString(g) {
		s.dock = g
	}
	for _, p := range strings.Split(q.Get("in"), ",") {
		if insideRE.MatchString(p) && !slices.Contains(s.open, p) {
			s.open = append(s.open, p)
		}
	}
	s.item, _ = strconv.Atoi(q.Get("it"))
	if t := q.Get("tv"); typingRE.MatchString(t) {
		s.typing = t
	}
	return s
}

var (
	pathRE   = regexp.MustCompile(`^[0-9]+(\.(then|else|do|repeat|try|catch)\.[0-9]+)*$`)
	fieldRE  = regexp.MustCompile(`^[a-z]+(\.[a-zA-Z0-9_-]+)?$`)
	catRE    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	typingRE = regexp.MustCompile(`^-?[0-9]*\.?[0-9]*$`)
	insideRE = regexp.MustCompile(`^[0-9]+(\.(then|else|do|repeat|try|catch)\.[0-9]+)*(/[0-9]+(\.(then|else|do|repeat|try|catch)\.[0-9]+)*){0,5}$`)
)

func (s composeState) values() url.Values {
	q := url.Values{}
	if len(s.d.Steps) > 0 || s.d.Title != "" || s.d.Every != "" {
		q.Set("d", s.d.String())
	}
	if s.cur != strconv.Itoa(len(s.d.Steps)) {
		q.Set("c", s.cur)
	}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	set("sel", s.sel)
	set("f", s.field)
	if s.page > 0 {
		q.Set("pg", strconv.Itoa(s.page))
	}
	if s.name {
		q.Set("name", "1")
	}
	set("r", s.ring)
	set("g", s.group)
	set("vw", s.view)
	set("dk", s.dock)
	if s.item > 0 {
		q.Set("it", strconv.Itoa(s.item))
	}
	set("tv", s.typing)
	set("in", strings.Join(s.open, ","))
	return q
}

func (s composeState) url() string {
	if q := s.values(); len(q) > 0 {
		return "/" + composePath + "?" + q.Encode()
	}
	return "/" + composePath
}

// with is the state with one change; it starts on the first page of keys.
func (s composeState) with(f func(*composeState)) composeState {
	n := s
	n.page, n.ring, n.group, n.view, n.item, n.typing = 0, "", "", "", 0, ""
	f(&n)
	return n
}

// put puts st in at the cursor and, when it has blanks, opens the first: the keys become
// its input until it is filled.
func (s composeState) put(cat *routine.Catalog, st compose.Step) composeState {
	d, cur := s.d.Insert(s.cur, st)
	at := ""
	for _, t := range d.Tokens(cat, cur) {
		if t.Kind == "hole" && t.Field != "" && (cur == nextGap(t.Step) || strings.HasPrefix(cur, t.Step+".")) {
			at = t.Step
			break
		}
	}
	return s.with(func(n *composeState) {
		n.d, n.cur, n.sel, n.field = d, cur, "", ""
		if at != "" {
			n.sel, n.field = at, fieldsOf(d.Tokens(cat, cur), at, true)[0]
		}
	})
}

// keep is the state with one change to the screen alone: the keys stay as they are.
func (s composeState) keep(f func(*composeState)) composeState {
	n := s
	n.ring = ""
	f(&n)
	return n
}

// op is a press on the composer as an address: the state, and what to do to it.
func (s composeState) op(kv ...string) string {
	s.ring = ""
	q := s.values()
	for i := 0; i+1 < len(kv); i += 2 {
		q.Set(kv[i], kv[i+1])
	}
	return "/" + composePath + "?" + q.Encode()
}

func (s composeState) hidden(skip ...string) []Hidden {
	q := s.values()
	var out []Hidden
	for _, k := range slices.Sorted(maps.Keys(q)) {
		if !slices.Contains(skip, k) {
			out = append(out, Hidden{k, q.Get(k)})
		}
	}
	return out
}

// composePage shows the composer, doing first the press the address asks for (op), after
// which the address is the composer as it now is.
func (u *UI) composePage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s := readCompose(q)
	flash := ""
	if op := q.Get("op"); op != "" {
		s, flash = u.composeOp(r.Context(), s, op, q)
		w.Header().Set("HX-Push-Url", s.url())
		r.URL, _ = url.Parse(s.url())
	}
	u.renderComposer(w, r, s, flash, nil)
}

// composeOp does one press: ins puts in what a key fits (k), del takes the picked step
// away, set gives the open value v (typed, or j as JSON), clear takes it away.
func (u *UI) composeOp(ctx context.Context, s composeState, op string, q url.Values) (composeState, string) {
	cat := u.host.Catalog()
	switch op {
	case "ins":
		id := q.Get("k")
		if id == "time.every" {
			s.d.Every = "15m"
			return s.with(func(n *composeState) { n.sel, n.field = "start", "every" }), ""
		}
		for _, k := range s.d.Fits(cat, s.cur, func(v string) bool { return u.host.Allowed(ctx, v) }, u.mine(ctx)) {
			if k.ID == id && k.Step != nil {
				return s.put(cat, k.Step), ""
			}
		}
		return s, id + " doesn't fit there."
	case "put": // a step the screen offers, whole
		var st compose.Step
		if json.Unmarshal([]byte(q.Get("j")), &st) != nil || len(st) == 0 {
			return s, "That step can't go in."
		}
		return s.put(cat, st), ""
	case "back":
		if s.sel != "" {
			return u.composeOp(ctx, s, "del", q)
		}
		d, cur := s.d.Backspace(s.cur)
		return s.with(func(n *composeState) { n.d, n.cur, n.field = d, cur, "" }), ""
	case "del":
		if s.sel == "start" {
			s.d.Every = ""
		} else if s.sel != "" {
			s.d, s.cur = s.d.Remove(s.sel), s.sel
		}
		return s.with(func(n *composeState) { n.sel, n.field = "", "" }), ""
	case "set", "clear":
		var v any
		if op == "set" {
			if j := q.Get("j"); j != "" {
				json.Unmarshal([]byte(j), &v)
			} else {
				v = typedValue(q.Get("v"))
			}
		}
		if s.sel == "start" {
			if e, ok := v.(string); ok && everyRE.MatchString(e) {
				s.d.Every = e
			}
			return s.with(func(n *composeState) { n.field = "" }), ""
		}
		d, err := s.d.Set(s.sel, s.field, v)
		if err != nil {
			return s, err.Error()
		}
		// on to the step's next blank, or back to the keys
		next := ""
		if holes := fieldsOf(d.Tokens(cat, s.cur), s.sel, true); len(holes) > 0 && op == "set" {
			next = holes[0]
		}
		return s.with(func(n *composeState) {
			n.d, n.field = d, next
			if next == "" {
				n.sel = ""
			}
		}), ""
	case "title":
		s.d.Title = strings.TrimSpace(q.Get("t"))
		return s.with(func(n *composeState) { n.name = false }), ""
	}
	return s, ""
}

var everyRE = regexp.MustCompile(`^[1-9][0-9]*[mhd]$`)

// typedValue is typed text as a value: a whole number or a word stays as typed text.
func typedValue(s string) any {
	s = strings.TrimSpace(s)
	switch s {
	case "":
		return nil
	case "true", "yes":
		return true
	case "false", "no":
		return false
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return n
	}
	return s
}

// mine are the person's own routines, by name: the composer's lilac keys.
func (u *UI) mine(ctx context.Context) []string {
	dir := u.store.personal(whoID(ctx))
	if dir == "" {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.cue"))
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".cue"))
	}
	slices.Sort(out)
	return out
}

// composePost saves the draft as one of the person's own routines, or with do, runs it for
// real once.
func (u *UI) composePost(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "keeping needs an htmx request", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s := readCompose(r.PostForm)
	if r.PostForm.Get("do") != "" {
		u.doDraft(w, r, s)
		return
	}
	if t := strings.TrimSpace(r.PostForm.Get("t")); t != "" {
		s.d.Title = t
	}
	s.name = false
	w.Header().Set("HX-Push-Url", s.url())
	r.URL, _ = url.Parse(s.url())
	if s.d.Title == "" {
		s.name = true
		u.renderComposer(w, r, s, "", &Problem{Summary: "Give it a name to save it."})
		return
	}
	_, rt, err := u.loadDraft(r.Context(), s.d)
	if err != nil {
		u.renderComposer(w, r, s, "", &Problem{Summary: "It can't be saved yet: " + plainErr(err)})
		return
	}
	done, err := u.saveOwn(r.Context(), rt, true)
	if err != nil {
		u.renderComposer(w, r, s, "", &Problem{Summary: err.Error()})
		return
	}
	u.renderComposer(w, r, s, map[bool]string{true: "Saved over", false: "Saved"}[done == "replaced"]+" as my."+rt.Name+": it is one of your keys now.", nil)
}

// doDraft runs the draft for real, once: acts are done.
func (u *UI) doDraft(w http.ResponseWriter, r *http.Request, s composeState) {
	w.Header().Set("HX-Push-Url", s.url())
	r.URL, _ = url.Parse(s.url())
	_, rt, err := u.loadDraft(r.Context(), s.d)
	if err != nil {
		u.renderComposer(w, r, s, "", &Problem{Summary: "It can't run yet: " + plainErr(err)})
		return
	}
	n := 0
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	ctx = routine.WithWatch(ctx, func(x routine.Seen) {
		if x.Verb != "" && x.Err == nil {
			n++
		}
	})
	u.readForget(ctx) // what it does may change what was read: it reads afresh and keeps that
	if err := rt.Run(ctx, nil, keepingCaller{u}); err != nil {
		// Short in the head; why, in full, where the step's picture would be.
		say := fmt.Sprintf("Stopped: a step failed (%d call%s ran)", n, plural(n))
		if m := errPathRE.FindStringSubmatch(err.Error()); m != nil {
			n1, _ := strconv.Atoi(strings.SplitN(m[1], ".", 2)[0])
			say = fmt.Sprintf("Stopped at step %d (%d call%s ran)", n1+1, n, plural(n))
			s = s.keep(func(x *composeState) { x.sel, x.field, x.view = m[1], "", "" })
		}
		u.renderComposer(w, r, s, "", &Problem{Summary: say, Detail: plainErr(err)})
		return
	}
	u.renderComposer(w, r, s, fmt.Sprintf("Ran for real: %d call%s.", n, plural(n)), nil)
}

// plainErr is an error as a sentence.
func plainErr(err error) string {
	s := err.Error()
	if i := strings.Index(s, ": "); i > 0 && strings.HasPrefix(s, "routine ") {
		s = s[i+2:]
	}
	if m := errPathRE.FindStringSubmatch(s); m != nil { // the step is shown; say what went wrong
		s = m[2]
	}
	return s
}

// loadDraft loads the draft with the person's routines, so it can run theirs.
func (u *UI) loadDraft(ctx context.Context, d compose.Draft) (*routine.Set, *routine.Routine, error) {
	set, err := u.store.draft(u.host.Catalog(), whoID(ctx), d.Name()+".cue", d.Source())
	if err != nil {
		return nil, nil, err
	}
	return set, set.Get(d.Name()), nil
}

func (u *UI) renderComposer(w http.ResponseWriter, r *http.Request, s composeState, flash string, problem *Problem) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	set, err := u.routines(ctx)
	p := u.deeper(ctx, set, err, Location{Routine: deeperID, Button: "compose"})
	c := u.composer(ctx, s)
	c.Said = flash
	if problem != nil {
		c.Said, c.SaidNo = problem.Summary, true
		if problem.Detail != "" && c.Screen != nil && c.Edit == nil { // why it stopped, in full, on the screen
			c.Screen.Kind, c.Screen.Why, c.Screen.Tray = "failed", problem.Detail, nil
		}
	}
	if c.Said != "" && c.Info == nil {
		c.Info = &ComposeInfo{}
	}
	p.Bay = Bay{Composer: c, Title: "Compose"}
	p.Chain[len(p.Chain)-1].URL = s.url()
	u.render(w, r.WithContext(ctx), p, http.StatusOK)
}

// stepPath is a run's path for a step ("steps.1.do.0") as the draft names it ("1.do.0").
func stepPath(p string) string { return strings.TrimPrefix(p, "steps.") }

var errPathRE = regexp.MustCompile(`(?:^|: )steps\.([0-9]+(?:\.[a-z]+\.[0-9]+)*): (.*)$`)

// composer lays the composer out: it loads the draft, runs it the way Try does (reads for
// real, acts only said), and offers what fits at the cursor.
func (u *UI) composer(ctx context.Context, s composeState) *Composer {
	cat := u.host.Catalog()
	c := &Composer{Name: "my." + s.d.Name(), Back: "/routines/routines", State: s.hidden()}
	c.Save = s.with(func(n *composeState) { n.name = true }).url()
	c.Erase = s.op("op", "back")
	c.Saving = "Save"
	if s.d.Title != "" {
		c.Saving = "Save " + c.Name
	}
	if s.d.On != "" { // a press on items: say on which, and what the item is called
		c.Name += " on each " + s.d.On + " as $" + cmp.Or(s.d.Item, "item")
	}
	if s.name {
		c.Naming = &ComposeName{Title: s.d.Title, Form: s.hidden("name")}
	}
	if set, err := u.routines(ctx); err == nil && set.Get(s.d.Name()) != nil {
		c.Kept = true
	}
	bad := map[string]string{}
	seen := map[string]routine.Seen{}
	var order []string
	_, rt, err := u.loadDraft(ctx, s.d)
	if err != nil {
		if m := errPathRE.FindStringSubmatch(err.Error()); m != nil {
			bad[m[1]] = m[2]
			// what comes before the unfinished step still runs, so the screen shows it
			top, _, _ := strings.Cut(m[1], ".")
			if n, _ := strconv.Atoi(top); n > 0 && n <= len(s.d.Steps) {
				before := s.d
				before.Steps = s.d.Steps[:n]
				if _, r, e := u.loadDraft(ctx, before); e == nil {
					rt, err = r, nil
				}
			}
		} else {
			c.Warn = append(c.Warn, plainErr(err))
		}
	}
	if err == nil && len(s.d.Steps) > 0 {
		for _, w := range rt.Lint() {
			bad[stepPath(w.Path)] = w.Say
			c.Warn = append(c.Warn, w.Say)
		}
		// A slow read (a Wi-Fi scan takes seconds) gets its time once; then it is kept.
		run, cancel := context.WithTimeout(ctx, 25*time.Second)
		run = routine.WithBudget(routine.WithWatch(run, func(x routine.Seen) {
			p := stepPath(x.Path)
			if _, ok := seen[p]; !ok {
				order = append(order, p)
			}
			seen[p] = x
		}), 2000)
		if err := rt.Run(run, nil, tryCaller{u, ctx}); err != nil {
			if m := errPathRE.FindStringSubmatch(err.Error()); m != nil {
				bad[m[1]] = m[2]
			} else {
				c.Warn = append(c.Warn, plainErr(err)) // no step to pin it on: it still shows
			}
		}
		cancel()
	}
	for _, t := range s.d.TokensInside(cat, s.cur, u.inside(ctx, s)) {
		pt := Part{Tok: t}
		switch {
		case t.Open != "":
			pt.URL = s.toggle(t.Open).url()
		case t.Inner: // it reads; it is changed in its own routine
		case t.Kind == "gap":
			pt.URL = s.with(func(n *composeState) { n.cur, n.sel, n.field = t.Gap, "", "" }).url()
		case t.Field != "":
			pt.URL = s.with(func(n *composeState) { n.sel, n.field = t.Step, t.Field }).url()
			pt.Picked = t.Step == s.sel && t.Field == s.field
		default:
			pt.URL = s.with(func(n *composeState) { n.sel, n.field = t.Step, "" }).url()
			pt.Picked = t.Step == s.sel
		}
		pt.Hue = hueOf(t.Hue)
		if t.Kind == "name" {
			if x, ok := seen[t.Step]; ok && (x.Value != nil || x.Err != nil || x.Branch != "") {
				pt.Live = liveText(x) // a step that gave nothing says nothing (a lone dash read as its name)
			}
			pt.Bad = bad[t.Step]
		}
		c.Parts = append(c.Parts, pt)
	}
	switch {
	case s.sel != "":
		c.Info = u.stepInfo(ctx, s, seen[s.sel], bad[s.sel])
		if s.field != "" {
			c.Edit = u.composeEdit(ctx, s, seen)
			c.Back = s.with(func(n *composeState) { n.sel, n.field = "", "" }).url() // Back: up from the blank
		}
	default:
		c.Info = &ComposeInfo{Head: "What it would do now · nothing is done until Run"}
		for _, p := range order {
			c.Info.Lines = append(c.Info.Lines, Pair{say(s.d, p), lineText(seen[p])})
		}
		if len(c.Info.Lines) == 0 && len(s.d.Steps) > 0 { // nothing read yet: what the last step is
			last := s
			last.sel = strconv.Itoa(len(s.d.Steps) - 1)
			c.Info = u.stepInfo(ctx, last, seen[last.sel], bad[last.sel])
		}
	}
	// What stops it running, said by Subroutine itself, from what the steps really gave.
	values := map[string]any{}
	for p, x := range seen {
		if x.Err == nil {
			values[p] = x.Value
		}
	}
	problems := s.d.Diagnose(cat, s.d.Seen(values)).Errors()
	for _, p := range problems {
		if bad[p.Step] == "" {
			bad[p.Step] = p.Message
		}
	}
	c.Screen = u.screen(ctx, s, seen, order, c.Info, problems)
	if c.Edit != nil && c.Screen != nil && c.Screen.Input != nil && len(c.Screen.Input.Pad) > 0 {
		c.Edit.Padded = true
	}
	if c.Edit != nil { // every slot there, the box in the last row's place: nothing moves
		slots := keysPerPage + 1
		if !c.Edit.Padded {
			slots -= 3
		}
		c.Edit.Choices = c.Edit.Choices[:min(len(c.Edit.Choices), slots)]
		for len(c.Edit.Choices) < slots {
			c.Edit.Choices = append(c.Edit.Choices, Pick{})
		}
	}
	keys := s.d.Fits(cat, s.cur, func(v string) bool { return u.host.Allowed(ctx, v) }, u.mine(ctx))
	press := func(k compose.Key) string { return s.op("op", "ins", "k", k.ID) }
	key := func(k compose.Key) ComposeKey {
		return ComposeKey{Cat: k.Cat + ".", Fn: k.Fn, Note: k.Note, Hue: hueOf(k.Hue), URL: press(k),
			Hold: s.with(func(n *composeState) { n.page, n.group, n.ring = s.page, s.group, k.Group }).url()}
	}
	// The grid: in a group, its members after a key back to All; else the likeliest few,
	// then one key per group, ordered by its likeliest member, holding all of them.
	var grid []ComposeKey
	if s.group != "" {
		// the group's own key leads, lit: pressing it again closes it, as Back does
		up := s.with(func(*composeState) {}).url()
		n, hue := 0, ""
		for _, k := range keys {
			if k.Group == s.group {
				n++
				hue = cmp.Or(hue, hueOf(cmpHue(k)))
			}
		}
		grid = append(grid, ComposeKey{Fn: groupName(s.group), Note: strconv.Itoa(n), Hue: "group open " + hue, URL: up})
		c.Back = up
		for _, k := range keys {
			if k.Group == s.group {
				grid = append(grid, key(k))
			}
		}
	} else {
		var order []string
		count := map[string]int{}
		for _, k := range keys {
			if count[k.Group] == 0 {
				order = append(order, k.Group)
			}
			count[k.Group]++
		}
		top := max(6, keysPerPage-len(order))
		for _, k := range keys[:min(top, len(keys))] {
			grid = append(grid, key(k))
		}
		for _, g := range order {
			first := slices.IndexFunc(keys, func(k compose.Key) bool { return k.Group == g })
			if count[g] == 1 {
				if first >= top {
					grid = append(grid, key(keys[first])) // a group of one is its key
				}
				continue
			}
			grid = append(grid, ComposeKey{Fn: groupName(g), Note: strconv.Itoa(count[g]), Hue: "group " + hueOf(cmpHue(keys[first])),
				URL: s.with(func(n *composeState) { n.group = g }).url()})
		}
	}
	per := keysPerPage
	if len(grid) <= keysPerPage+1 {
		per = keysPerPage + 1 // all of them fit, More's place too
	}
	pages := max(1, (len(grid)+per-1)/per)
	pg := min(s.page, pages-1)
	c.Keys = grid[pg*per : min(len(grid), (pg+1)*per)]
	// Every slot is there from the start, so a short group doesn't move what is above it.
	for n := len(c.Keys); n < keysPerPage+1 && (pages == 1 || n < per); n++ {
		c.Keys = append(c.Keys, ComposeKey{})
	}
	closed := s.with(func(n *composeState) { n.page, n.group = s.page, s.group }).url()
	if s.ring != "" {
		c.Ring = ring(s.ring, keys, press, closed)
	}
	c.Console = console(s, keys, press)
	if c.Console != nil && c.Console.Ring != nil { // the primary acts, big, in the bottom corners
		c.Console.Ring.Corners = []Corner{corner("Save", "keep", c.Save, "", 135), corner("Run", "do", "", ".cmp-do .cmp-softkey.do", 45)}
	}
	c.Page = fmt.Sprintf("%d/%d", pg+1, pages)
	if pages > 1 {
		c.More = s.with(func(n *composeState) { n.page, n.group = (pg+1)%pages, s.group }).url()
	}
	c.Fits = fitsWhere(s)
	if s.group != "" {
		c.Fits = groupName(s.group) + " · " + strings.ToLower(c.Fits[:1]) + c.Fits[1:]
	}
	return c
}

// fitsWhere says where the cursor is, over the keys.
func fitsWhere(s composeState) string {
	parts := strings.Split(s.cur, ".")
	where := "Fits first"
	n, _ := strconv.Atoi(parts[len(parts)-1])
	base := strings.Join(parts[:len(parts)-1], ".")
	if n > 0 {
		where = "Fits after " + say(s.d, join2(base, strconv.Itoa(n-1)))
	}
	if len(parts) == 1 && n == 0 {
		where = "Fits at the start"
	}
	if len(parts) > 1 {
		block := parts[len(parts)-2]
		where += " · inside " + map[string]string{"then": "if", "else": "else", "do": "each", "repeat": "repeat", "try": "try", "catch": "catch"}[block]
	}
	return where
}

func join2(base, last string) string {
	if base == "" {
		return last
	}
	return base + "." + last
}

// say is a step's first words: its category.name.
func say(d compose.Draft, path string) string {
	st := d.Step(path)
	switch {
	case st == nil:
		return ""
	case st["call"] != nil:
		return fmt.Sprint(st["call"])
	case st["run"] != nil:
		return "my." + fmt.Sprint(st["run"])
	case st["if"] != nil:
		return "flow.if"
	case st["each"] != nil:
		return "flow.each"
	case st["repeat"] != nil:
		return "flow.repeat"
	case st["try"] != nil:
		return "flow.try"
	case st["set"] != nil:
		return "var.set " + fmt.Sprint(st["set"])
	case st["give"] != nil:
		return "flow.give"
	case st["stop"] != nil:
		return "flow.stop"
	}
	return ""
}

// liveText is what a step gave, short enough to sit beside it.
func liveText(x routine.Seen) string {
	switch {
	case x.Err != nil:
		return "failed"
	case x.Branch != "":
		return x.Branch
	}
	if m, ok := x.Value.(map[string]any); ok && m["would"] == true {
		return "would"
	}
	return short(x.Value)
}

// lineText is liveText with room: a failure says why.
func lineText(x routine.Seen) string {
	if x.Err != nil {
		return "failed: " + plainErr(x.Err)
	}
	return liveText(x)
}

// short is a value in a few characters: a list's count, a thing's label.
func short(v any) string {
	switch v := v.(type) {
	case nil:
		return "—"
	case []any:
		return strconv.Itoa(len(v))
	case map[string]any:
		for _, k := range []string{"value", "count"} {
			if x, ok := v[k]; ok {
				return short(x)
			}
		}
		for _, x := range v {
			if l, ok := x.([]any); ok && len(v) <= 3 {
				return strconv.Itoa(len(l))
			}
		}
		for _, k := range []string{"label", "title", "name", "id"} {
			if x, ok := v[k].(string); ok {
				return clip(x, 14)
			}
		}
		return strconv.Itoa(len(v)) + " fields"
	case bool:
		return map[bool]string{true: "yes", false: "no"}[v]
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		return clip(v, 14)
	}
	return clip(fmt.Sprint(v), 14)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// stepInfo says what the picked step is and does: what it takes and gives, where it comes
// from, what it gave now.
func (u *UI) stepInfo(ctx context.Context, s composeState, x routine.Seen, bad string) *ComposeInfo {
	cat := u.host.Catalog()
	st := s.d.Step(s.sel)
	info := &ComposeInfo{Head: say(s.d, s.sel) + " · what it does",
		Remove: s.op("op", "del"),
		After:  s.with(func(n *composeState) { n.cur, n.sel, n.field = nextGap(s.sel), "", "" }).url()}
	if s.sel == "start" {
		info.Head = "time.every · starts it by itself"
		info.Lines = []Pair{{"runs", "every " + s.d.Every + ", without a press"}, {"tells", "once per change, where an if says once"}}
		info.After = ""
		return info
	}
	if st == nil {
		return nil
	}
	if id, ok := st["call"].(string); ok {
		vb, _ := cat.Verb(id)
		info.Lines = append(info.Lines, Pair{"is", vb.Title})
		var takes []string
		for _, p := range cat.Params(id) {
			takes = append(takes, p.Name+map[bool]string{true: "?", false: ""}[p.Optional])
		}
		info.Lines = append(info.Lines, Pair{"takes", cmp.Or(strings.Join(takes, ", "), "nothing")})
		info.Lines = append(info.Lines, Pair{"gives", cmp.Or(vb.Result, "nothing")})
		if o, ok := cat.Owner(id); ok {
			info.Lines = append(info.Lines, Pair{"from", o.Adapter})
		}
		info.Lines = append(info.Lines, Pair{"try", map[bool]string{true: "says what it would do; does nothing", false: "reads for real"}[vb.Tier == "act"]})
	}
	if name, ok := st["run"].(string); ok {
		if set, err := u.routines(ctx); err == nil && set.Get(name) != nil {
			rt := set.Get(name)
			info.Lines = append(info.Lines, Pair{"is", rt.Title}, Pair{"steps", strconv.Itoa(len(rt.Steps()))})
			info.Inside, info.Opened = s.toggle(s.sel).url(), slices.Contains(s.open, s.sel)
		}
	}
	if x.Path != "" || x.Err != nil {
		now := short(x.Value)
		switch {
		case x.Err != nil:
			now = "failed: " + x.Err.Error()
		case x.Branch != "":
			now = "the " + x.Branch + " part runs"
		}
		info.Lines = append(info.Lines, Pair{"now", now})
	}
	if bad != "" && (x.Err == nil || !strings.Contains(bad, x.Err.Error())) {
		info.Lines = append(info.Lines, Pair{"note", bad})
	}
	return info
}

// inside is which routines the draft runs are shown opened, and where their steps come from:
// the routines this person has.
func (u *UI) inside(ctx context.Context, s composeState) compose.Inside {
	in := compose.Inside{Open: map[string]bool{}}
	for _, p := range s.open {
		in.Open[p] = true
	}
	if set, err := u.routines(ctx); err == nil {
		in.Steps = func(name string) []any {
			if rt := set.Get(name); rt != nil {
				return rt.Steps()
			}
			return nil
		}
	}
	return in
}

// toggle opens the routine run at path in place, or closes it with any opened inside it.
func (s composeState) toggle(path string) composeState {
	return s.with(func(n *composeState) {
		was := slices.Contains(s.open, path)
		n.open = nil
		for _, p := range s.open {
			if p != path && !strings.HasPrefix(p, path+"/") {
				n.open = append(n.open, p)
			}
		}
		if !was {
			n.open = append(n.open, path)
		}
	})
}

// nextGap is the cursor just after the step at path.
func nextGap(path string) string {
	parts := strings.Split(path, ".")
	n, _ := strconv.Atoi(parts[len(parts)-1])
	parts[len(parts)-1] = strconv.Itoa(n + 1)
	return strings.Join(parts, ".")
}

// composeEdit opens the picked value: its likely values as presses (names in scope and
// their fields, a verb's choices, ops), and a box to type it.
func (u *UI) composeEdit(ctx context.Context, s composeState, seen map[string]routine.Seen) *ComposeEdit {
	cat := u.host.Catalog()
	e := &ComposeEdit{Field: s.field, Title: strings.TrimPrefix(s.field, "with."), Form: s.hidden("f"), Clear: s.op("op", "clear")}
	e.Form = append(e.Form, Hidden{"f", s.field}, Hidden{"op", "set"})
	set := func(label, sub string, v any) {
		if len(e.Choices) >= keysPerPage+1 {
			return
		}
		j, _ := json.Marshal(v)
		e.Choices = append(e.Choices, Pick{label, sub, s.op("op", "set", "j", string(j))})
	}
	if s.sel == "start" {
		e.Typed = s.d.Every
		for _, v := range []string{"5m", "15m", "30m", "1h", "6h", "1d"} {
			set(v, "", v)
		}
		return e
	}
	cur := s.d.Get(s.sel, s.field)
	if cur != nil {
		e.Typed = compose.Say(cur)
	}
	last := s.field[strings.LastIndex(s.field, ".")+1:]
	if last == "op" {
		for _, op := range []string{"==", "!=", ">", ">=", "<", "<=", "empty", "notEmpty"} {
			set(op, "", op)
		}
		return e
	}
	if last == "than" {
		set("yes", "", true)
		set("no", "", false)
	}
	if verb, ok := s.d.Step(s.sel)["call"].(string); ok && strings.HasPrefix(s.field, "with.") {
		if pk, ok := cat.PickOf(verb, last); ok {
			for _, ch := range cat.Choices(pk.From) {
				set(cmp.Or(ch.Label, fmt.Sprint(ch.Value)), "", ch.Value)
			}
		}
	}
	// what is in scope here, and the fields of what it gave
	for _, n := range s.d.Scope(cat, s.sel) {
		set("$"+n.Name, n.Entity, "$"+n.Name)
		var v any
		for p, x := range seen {
			st := s.d.Step(p)
			switch {
			case st == nil:
			case n.Item && st["each"] != nil && st["as"] == n.Name:
				v = x.With["item"] // an each's item: its first stands for all
			case !n.Item && (st["as"] == n.Name || st["set"] == n.Name):
				v = x.Value
			}
		}
		if m, ok := v.(map[string]any); ok {
			for _, k := range slices.Sorted(maps.Keys(m)) {
				set("$"+n.Name+"."+k, short(m[k]), "$"+n.Name+"."+k)
			}
		}
	}
	return e
}

// tryCaller runs reads for real and only says what an act would do, as Try does; time.wait
// doesn't wait.
type tryCaller struct {
	u   *UI
	ctx context.Context
}

func (t tryCaller) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	vb, _ := t.u.host.Catalog().Verb(verb)
	if vb.Tier == "act" || verb == "time.wait" {
		return map[string]any{"would": true, "verb": verb, "params": params}, nil
	}
	if v, ok := t.u.readKept(ctx, verb, params); ok {
		return v, nil
	}
	v, err := t.u.host.Call(ctx, verb, params)
	if err == nil {
		t.u.readKeep(ctx, verb, params, v)
	}
	return v, err
}

// hueOf is the colour class of what a part works on: Boldly's flow and time, the person's
// own (my), and every adapter's category its own of eight, the same wherever it shows.
func hueOf(h string) string {
	switch h {
	case "":
		return ""
	case "flow", "my", "time":
		return "hue-" + h
	}
	n := uint32(2166136261)
	for _, b := range []byte(h) {
		n = (n ^ uint32(b)) * 16777619
	}
	return "hue-" + strconv.Itoa(int(n%8))
}

// groupName is a group as its key says it: Logic, Yours, Phone.
func groupName(g string) string {
	switch g {
	case "my":
		return "Yours"
	case "":
		return "Other"
	}
	return strings.ToUpper(g[:1]) + g[1:]
}
