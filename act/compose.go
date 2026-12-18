package act

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/syntax"
)

// At is where a composer is: the draft in its compact form, the cursor (where the next
// press puts a step: "2", "1.do.0"), and the step and value picked, if any. A host keeps it
// however suits it (an address, a form, a session) and hands it back with each press.
type At struct {
	Draft  string `json:"draft,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	// Step is the picked step's path, or "start" for when it starts.
	Step string `json:"step,omitempty"`
	// Field is the picked value of that step: "with.id", "if.than", "every".
	Field string `json:"field,omitempty"`
}

// Composed is a row of actions being put together a press at a time: what it reads as,
// what each step gives now (reads for real, acts held), what stops it, and what fits at
// the cursor. It is data; the host draws it.
type Composed struct {
	At At `json:"at"`
	// Name is what it is saved as: its title as a name, or "draft".
	Name  string `json:"name"`
	Title string `json:"title,omitempty"`
	// Saved: one of the routines here already has this name, so saving replaces it.
	Saved bool `json:"saved,omitempty"`
	// Says is the row as one line, once it reads as one.
	Says  string `json:"says,omitempty"`
	Parts []Part `json:"parts"`
	// Steps are what each step gave, in the order they first ran, each once (in a loop, the
	// last time round).
	Steps []Seen `json:"steps,omitempty"`
	Held  []Held `json:"held,omitempty"`
	// Problems are what stops it running or is likely a mistake, each on its step.
	Problems []Problem `json:"problems,omitempty"`
	// Acts: running it changes something.
	Acts bool  `json:"acts,omitempty"`
	Fits []Fit `json:"fits"`
	// Edit is the picked value opened: what it is, and what it can be.
	Edit *Edit `json:"edit,omitempty"`
	// Reading: ctx stopped waiting before every read had answered. Those steps show "…"
	// and nothing is said wrong of them; with Keep they go on, and composing the same row
	// again shows what they gave.
	Reading bool `json:"reading,omitempty"`
}

// Part is one part of the row as it reads: a step's category and name, a value, a word,
// a blank still to fill, a brace, or a gap the cursor can go in. A part with a Step picks
// it; one with a Field opens that value; a gap puts the cursor there.
type Part struct {
	Text  string `json:"text"`
	Kind  string `json:"kind"` // "cat", "name", "label", "value", "hole", "word", "brace", "gap", "sep"
	Step  string `json:"step,omitempty"`
	Field string `json:"field,omitempty"`
	Gap   string `json:"gap,omitempty"`
	Here  bool   `json:"here,omitempty"` // the gap the cursor is in
	Hue   string `json:"hue,omitempty"`  // what it works on: a category, "flow", "time", "my"
	// Picked: the picked step or value.
	Picked bool `json:"picked,omitempty"`
	// Live is, on a step's name, what it gives now, in a few characters: "9", "would", "then".
	Live string `json:"live,omitempty"`
	// Bad is why the step can't run, or what is likely a mistake.
	Bad string `json:"bad,omitempty"`
}

// Fit is one action that fits at the cursor, likeliest first: press it to put it in.
type Fit struct {
	ID    string `json:"id"` // "disk.list", "flow.if", "my.check-disks", "time.every"
	Cat   string `json:"cat"`
	Fn    string `json:"fn"`
	Note  string `json:"note,omitempty"`
	Hue   string `json:"hue,omitempty"`
	Group string `json:"group,omitempty"` // the family it is offered under as one key
}

// Problem is what is wrong with one step, in a sentence.
type Problem struct {
	Step  string `json:"step,omitempty"`
	Field string `json:"field,omitempty"`
	Say   string `json:"say"`
	// Warning: it runs, but is likely a mistake.
	Warning bool `json:"warning,omitempty"`
}

// Edit is one value opened: what it is now, and the likely values to press.
type Edit struct {
	Field   string   `json:"field"`
	Now     string   `json:"now,omitempty"` // as typed
	Choices []Choice `json:"choices,omitempty"`
	// Number: a number fits here.
	Number bool `json:"number,omitempty"`
}

// Choice is one value a press gives the opened value.
type Choice struct {
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"`
	Value any    `json:"value"`
}

// Press is one press on a composer.
type Press struct {
	// Op is what it does:
	//   put    puts in Key, a Fit's ID, at the cursor, and opens its first blank
	//   back   takes away the picked step, or else the one before the cursor
	//   remove takes away the picked step
	//   set    gives the picked value Value (Typed, when Value is nil, is read as typed text)
	//   clear  takes the picked value away
	//   title  names the row Title
	//   new    starts again from nothing
	Op    string `json:"op"`
	Key   string `json:"key,omitempty"`
	Value any    `json:"value,omitempty"`
	Typed string `json:"typed,omitempty"`
	Title string `json:"title,omitempty"`
}

var (
	pathRE  = regexp.MustCompile(`^[0-9]+(\.(then|else|do|repeat|try|catch)\.[0-9]+)*$`)
	fieldRE = regexp.MustCompile(`^[a-z]+(\.[a-zA-Z0-9_-]+)?$`)
	everyRE = regexp.MustCompile(`^[1-9][0-9]*[mhd]$`)
	// errPathRE finds the step a load or run error is about: "… steps.1.do.0: why".
	errPathRE = regexp.MustCompile(`(?:^|: )steps\.([0-9]+(?:\.[a-z]+\.[0-9]+)*): (.*)$`)
)

// clean is at with what can't be trusted dropped: a cursor or pick that isn't a path.
func clean(at At) (compose.Draft, At) {
	d := compose.Read(at.Draft)
	at.Draft = ""
	if len(d.Steps) > 0 || d.Title != "" || d.Every != "" {
		at.Draft = d.String()
	}
	if !pathRE.MatchString(at.Cursor) {
		at.Cursor = strconv.Itoa(len(d.Steps))
	}
	if at.Step != "start" && !pathRE.MatchString(at.Step) {
		at.Step = ""
	}
	if at.Step == "" || !fieldRE.MatchString(at.Field) {
		at.Field = ""
	}
	return d, at
}

func (at At) with(d compose.Draft) At {
	at.Draft = ""
	if len(d.Steps) > 0 || d.Title != "" || d.Every != "" {
		at.Draft = d.String()
	}
	return at
}

// Compose says what the row at at reads as, runs it the way Try does, and offers what
// fits at the cursor. It never fails: what is wrong is said in Problems.
func (e *Engine) Compose(ctx context.Context, at At) Composed {
	cat := e.Host.Catalog()
	d, at := clean(at)
	c := Composed{At: at, Name: d.Name(), Title: d.Title}
	if set, _ := e.Routines(); get(set, d.Name()) != nil {
		c.Saved = true
	}
	bad := map[string]string{}
	problem := func(p Problem) {
		c.Problems = append(c.Problems, p)
		if p.Step != "" && bad[p.Step] == "" {
			bad[p.Step] = p.Say
		}
	}
	seen := map[string]routine.Seen{}
	var order []string
	set, rt, err := e.loadDraft(d)
	if err != nil {
		if m := errPathRE.FindStringSubmatch(err.Error()); m != nil {
			problem(Problem{Step: m[1], Say: m[2]})
			// what comes before the unfinished step still runs, so its values show
			top, _, _ := strings.Cut(m[1], ".")
			if n, _ := strconv.Atoi(top); n > 0 && n <= len(d.Steps) {
				before := d
				before.Steps = d.Steps[:n]
				if s, r, e := e.loadDraft(before); e == nil {
					set, rt, err = s, r, nil
				}
			}
		} else if len(d.Steps) > 0 {
			problem(Problem{Say: plain(err)})
		}
	}
	if err == nil && len(d.Steps) > 0 {
		for _, w := range rt.Lint() {
			problem(Problem{Step: strings.TrimPrefix(w.Path, "steps."), Say: w.Say, Warning: true})
		}
		run, cancel := context.WithTimeout(ctx, 25*time.Second)
		run = routine.WithBudget(routine.WithWatch(run, func(x routine.Seen) {
			p := strings.TrimPrefix(x.Path, "steps.")
			if _, ok := seen[p]; !ok {
				order = append(order, p)
			}
			seen[p] = x
		}), 2000)
		h := &holder{host: e.Host, e: e}
		err := rt.Run(run, nil, h)
		c.Reading = ctx.Err() != nil
		if err != nil && !c.Reading {
			if m := errPathRE.FindStringSubmatch(err.Error()); m != nil {
				problem(Problem{Step: m[1], Say: m[2]})
			} else {
				problem(Problem{Say: plain(err)})
			}
		}
		cancel()
		c.Held = h.held
		c.Acts = tier(cat, set, d.Steps, map[string]bool{d.Name(): true}) == "act"
	}
	values := map[string]any{}
	for _, p := range order {
		x := seen[p]
		s := Seen{Path: p, Verb: x.Verb, With: x.With, Value: x.Value}
		if c.Reading && waiting(x.Err) {
			continue // still being read: no answer yet, and nothing wrong
		}
		if x.Err != nil {
			s.Error = plain(x.Err)
		} else {
			values[p] = x.Value
			if vb, ok := cat.Verb(x.Verb); ok && vb.Tier != "act" {
				s.View = describe(cat, x.Verb, x.Value)
				s.Picture = picture(cat, d, p, x.Value)
			}
		}
		c.Steps = append(c.Steps, s)
	}
	nameHeld(c.Held, c.Steps)
	// What stops it running, said by Subroutine itself, from what the steps really gave.
	if !c.Reading { // what hasn't answered yet would read as missing
		for _, p := range d.Diagnose(cat, d.Seen(values)).Errors() {
			problem(Problem{Step: p.Step, Field: p.Field, Say: p.Message})
		}
	}
	if len(d.Steps) > 0 && !slices.ContainsFunc(c.Problems, func(p Problem) bool { return !p.Warning }) {
		line := d
		line.Title = ""
		c.Says = syntax.String(cat, line)
	}
	for _, t := range d.Tokens(cat, at.Cursor) {
		if t.Inner || t.Kind == "open" {
			continue // routines opened in place are the host's to ask for, later
		}
		p := Part{Text: t.Text, Kind: t.Kind, Step: t.Step, Field: t.Field, Gap: t.Gap, Here: t.Here, Hue: t.Hue}
		if t.Step != "" && t.Step == at.Step {
			p.Picked = t.Field == at.Field || t.Field == "" && at.Field == ""
		}
		if t.Kind == "name" {
			if x, ok := seen[t.Step]; ok && (x.Value != nil || x.Err != nil || x.Branch != "") {
				p.Live = live(x)
				if c.Reading && waiting(x.Err) {
					p.Live = "…"
				}
			}
			p.Bad = bad[t.Step]
		}
		c.Parts = append(c.Parts, p)
	}
	for _, k := range d.Fits(cat, at.Cursor, func(v string) bool { return e.Host.Allowed(ctx, v) }, e.mine()) {
		c.Fits = append(c.Fits, Fit{ID: k.ID, Cat: k.Cat, Fn: k.Fn, Note: k.Note, Hue: k.Hue, Group: k.Group})
	}
	if at.Field != "" {
		c.Edit = e.edit(d, at, seen)
	}
	return c
}

// Press does one press on the row at at, and says where the composer is after it.
func (e *Engine) Press(ctx context.Context, at At, p Press) (At, error) {
	cat := e.Host.Catalog()
	d, at := clean(at)
	switch p.Op {
	case "new":
		return At{Cursor: "0"}, nil
	case "put":
		if p.Key == "time.every" {
			d.Every = cmp.Or(d.Every, "15m")
			at.Step, at.Field = "start", "every"
			return at.with(d), nil
		}
		for _, k := range d.Fits(cat, at.Cursor, func(v string) bool { return e.Host.Allowed(ctx, v) }, e.mine()) {
			if k.ID == p.Key && k.Step != nil {
				nd, cur := d.Insert(at.Cursor, k.Step)
				at = At{Cursor: cur}.with(nd)
				// its first blank opens: the keys become its input until it is filled
				for _, t := range nd.Tokens(cat, cur) {
					if t.Kind == "hole" && t.Field != "" && (cur == nextGap(t.Step) || strings.HasPrefix(cur, t.Step+".")) {
						at.Step, at.Field = t.Step, t.Field
						break
					}
				}
				return at, nil
			}
		}
		return at, fmt.Errorf("%s doesn't fit there", p.Key)
	case "back":
		if at.Step == "" {
			nd, cur := d.Backspace(at.Cursor)
			return At{Cursor: cur}.with(nd), nil
		}
		fallthrough
	case "remove":
		switch at.Step {
		case "":
			return at, errors.New("pick a step to take it away")
		case "start":
			d.Every = ""
			at.Cursor = strconv.Itoa(len(d.Steps))
		default:
			d, at.Cursor = d.Remove(at.Step), at.Step
		}
		at.Step, at.Field = "", ""
		return at.with(d), nil
	case "set", "clear":
		if at.Field == "" {
			return at, errors.New("pick a value to set it")
		}
		var v any
		if p.Op == "set" {
			v = cmp.Or[any](p.Value, typed(p.Typed))
		}
		if at.Step == "start" {
			s, _ := v.(string)
			if v != nil && !everyRE.MatchString(s) {
				return at, fmt.Errorf("%s isn't a time like 15m, 1h or 1d", compose.Say(v))
			}
			d.Every = s
			at.Field = ""
			return at.with(d), nil
		}
		nd, err := d.Set(at.Step, at.Field, v)
		if err != nil {
			return at, err
		}
		// on to the step's next blank, or back to the keys
		at.Field = ""
		if p.Op == "set" {
			for _, t := range nd.Tokens(cat, at.Cursor) {
				if t.Step == at.Step && t.Kind == "hole" && t.Field != "" {
					at.Field = t.Field
					break
				}
			}
		}
		if at.Field == "" {
			at.Step = ""
		}
		return at.with(nd), nil
	case "title":
		d.Title = strings.TrimSpace(p.Title)
		return at.with(d), nil
	}
	return at, fmt.Errorf("no press called %q", p.Op)
}

// Example is a row to start from, to see how one is made.
type Example struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	About string `json:"about,omitempty"` // what it does
	At    At     `json:"at"`              // a composer on it
	// Needs are the actions it calls that nothing here answers ("radio.scan"): it opens,
	// to read and change, but won't run until a source brings them.
	Needs []string `json:"needs,omitempty"`
}

// Examples are the host's examples (ExampleFiles), then Subroutine's, each ready to open
// in a composer, those that run here first. One that calls actions nothing here answers
// says which in Needs; one named like an example before it is left out.
func (e *Engine) Examples() []Example {
	cat := e.Host.Catalog()
	e.mu.Lock()
	if e.exCat == cat && e.examples != nil {
		defer e.mu.Unlock()
		return slices.Clone(e.examples)
	}
	e.mu.Unlock()
	out := e.examplesFor(cat)
	e.mu.Lock()
	e.examples, e.exCat = out, cat
	e.mu.Unlock()
	return slices.Clone(out)
}

func (e *Engine) examplesFor(cat *routine.Catalog) []Example {
	var xs []compose.Example
	if e.ExampleFiles != nil {
		files, _ := fs.Glob(e.ExampleFiles, "*.cue")
		for _, f := range files {
			src, err := fs.ReadFile(e.ExampleFiles, f)
			if err != nil {
				continue
			}
			d, err := compose.FromSource(src)
			if err != nil {
				continue
			}
			about, _, _ := strings.Cut(string(src), "\n")
			xs = append(xs, compose.Example{Name: strings.TrimSuffix(f, ".cue"), Title: d.Title, About: strings.TrimSpace(strings.TrimPrefix(about, "//")), Source: src})
		}
	}
	xs = append(xs, compose.Examples()...)
	var runs, needs []Example
	seen := map[string]bool{}
	for _, x := range xs {
		if seen[x.Name] {
			continue
		}
		seen[x.Name] = true
		d, err := compose.FromSource(x.Source)
		if err != nil {
			continue
		}
		d.Title = "" // a copy to change: saving it asks for a name of its own
		ex := Example{Name: x.Name, Title: x.Title, About: x.About, At: At{Cursor: strconv.Itoa(len(d.Steps))}.with(d)}
		for _, v := range calls(d.Steps) {
			if _, ok := cat.Owner(v); !ok {
				ex.Needs = append(ex.Needs, v)
			}
		}
		if len(ex.Needs) > 0 {
			needs = append(needs, ex)
			continue
		}
		if _, bad := cat.LoadEach(map[string][]byte{x.Name + ".cue": x.Source}); len(bad) > 0 {
			continue // it calls what is here, but wrongly for this host
		}
		runs = append(runs, ex)
	}
	return append(runs, needs...)
}

// calls are the verbs steps call, each once, in order: routines they run aren't verbs.
func calls(steps []any) []string {
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, s := range x {
				walk(s)
			}
		case map[string]any:
			if s, ok := x["call"].(string); ok && !slices.Contains(out, s) {
				out = append(out, s)
			}
			for _, k := range slices.Sorted(maps.Keys(x)) {
				if k != "call" && k != "with" {
					walk(x[k])
				}
			}
		}
	}
	walk(steps)
	return out
}

// Reopen is a composer on a routine here, to change it: saving keeps it under its name.
func (e *Engine) Reopen(name string) (At, error) {
	set, _ := e.Routines()
	r := get(set, name)
	if r == nil {
		return At{}, fmt.Errorf("%s: %w", name, ErrUnknown)
	}
	d := compose.Draft{Title: r.Title, Every: r.EveryText(), On: r.On, Item: r.Item, Steps: r.Steps(), Params: r.ParamNames()}
	return At{Cursor: strconv.Itoa(len(d.Steps))}.with(d), nil
}

// RunDraft does the row at at for real, once: its acts are done.
func (e *Engine) RunDraft(ctx context.Context, at At) (any, error) {
	d, _ := clean(at)
	if len(d.Steps) == 0 {
		return nil, errors.New("there is nothing to run yet")
	}
	_, rt, err := e.loadDraft(d)
	if err != nil {
		return nil, err
	}
	return rt.Give(ctx, nil, e.Host)
}

// SaveDraft keeps the row at at, under its title, as a routine in the first folder: the
// next row can use it like any other action. One already called that is replaced.
func (e *Engine) SaveDraft(at At) (Opened, error) {
	d, _ := clean(at)
	switch {
	case len(e.Dirs) == 0:
		return Opened{}, errors.New("no folder to save routines in")
	case d.Title == "":
		return Opened{}, errors.New("give it a name to save it")
	case len(d.Steps) == 0:
		return Opened{}, errors.New("there is nothing to save yet")
	}
	if _, _, err := e.loadDraft(d); err != nil {
		return Opened{}, err
	}
	if err := os.MkdirAll(e.Dirs[0], 0o755); err != nil {
		return Opened{}, err
	}
	if err := os.WriteFile(filepath.Join(e.Dirs[0], d.Name()+".cue"), d.Source(), 0o644); err != nil {
		return Opened{}, err
	}
	return e.Open(d.Name())
}

// loadDraft loads the draft with every routine here, so it can run them; it takes the
// place of one with its name.
func (e *Engine) loadDraft(d compose.Draft) (*routine.Set, *routine.Routine, error) {
	cat := e.Host.Catalog()
	srcs := map[string][]byte{}
	for p, b := range cat.Brought() {
		srcs[filepath.Base(p)] = b
	}
	for _, dir := range e.Dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.cue"))
		for _, f := range files {
			if b, err := os.ReadFile(f); err == nil {
				srcs[filepath.Base(f)] = b
			}
		}
	}
	file := d.Name() + ".cue"
	for f, b := range srcs { // the one it replaces may be in a file of another name
		if f != file && nameIn(b) == d.Name() {
			delete(srcs, f)
		}
	}
	srcs[file] = d.Source()
	set, failed := cat.LoadEach(srcs)
	if r := set.Get(d.Name()); r != nil {
		return set, r, nil
	}
	for _, f := range failed {
		if f.File == file {
			return nil, nil, f.Err
		}
	}
	return nil, nil, fmt.Errorf("%s didn't load", d.Name())
}

var nameRE = regexp.MustCompile(`(?m)^name:\s*"([^"]+)"`)

func nameIn(src []byte) string {
	if m := nameRE.FindSubmatch(src); m != nil {
		return string(m[1])
	}
	return ""
}

// mine are the routines saved in the first folder, by name: they fit like any action.
func (e *Engine) mine() []string {
	if len(e.Dirs) == 0 {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(e.Dirs[0], "*.cue"))
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".cue"))
	}
	slices.Sort(out)
	return out
}

// edit opens the picked value: the likely values (names in scope and their fields, a
// verb's choices, comparisons) and what it is now.
func (e *Engine) edit(d compose.Draft, at At, seen map[string]routine.Seen) *Edit {
	cat := e.Host.Catalog()
	ed := &Edit{Field: at.Field}
	add := func(label, sub string, v any) {
		if len(ed.Choices) < 40 {
			ed.Choices = append(ed.Choices, Choice{label, sub, v})
		}
	}
	if at.Step == "start" {
		ed.Now = d.Every
		for _, v := range []string{"5m", "15m", "30m", "1h", "6h", "1d"} {
			add(v, "", v)
		}
		return ed
	}
	if v := d.Get(at.Step, at.Field); v != nil {
		ed.Now = compose.Say(v)
	}
	last := at.Field[strings.LastIndex(at.Field, ".")+1:]
	switch last {
	case "op":
		for _, op := range []string{"==", "!=", ">", ">=", "<", "<=", "empty", "notEmpty"} {
			add(op, "", op)
		}
		return ed
	case "than":
		add("yes", "", true)
		add("no", "", false)
	}
	if verb, ok := d.Step(at.Step)["call"].(string); ok && strings.HasPrefix(at.Field, "with.") {
		if pk, ok := cat.PickOf(verb, last); ok {
			for _, ch := range cat.Choices(pk.From) {
				add(cmp.Or(ch.Label, fmt.Sprint(ch.Value)), "", ch.Value)
			}
		}
		for _, p := range cat.Params(verb) {
			if p.Name != last {
				continue
			}
			ed.Number = p.Number || p.Numeric
			for _, v := range p.Choices {
				add(compose.Say(v), "", v)
			}
		}
	}
	// what is in scope here, and the fields of what it gave
	for _, n := range d.Scope(cat, at.Step) {
		add("$"+n.Name, n.Entity, "$"+n.Name)
		var v any
		for p, x := range seen {
			st := d.Step(p)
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
				add("$"+n.Name+"."+k, short(m[k]), "$"+n.Name+"."+k)
			}
		}
	}
	return ed
}

// typed is typed text as a value: a number, yes or no, else the text.
func typed(s string) any {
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

func nextGap(path string) string {
	parts := strings.Split(path, ".")
	n, _ := strconv.Atoi(parts[len(parts)-1])
	parts[len(parts)-1] = strconv.Itoa(n + 1)
	return strings.Join(parts, ".")
}

// plain is an error as a sentence, without the routine and step it is said on.
func plain(err error) string {
	s := err.Error()
	if i := strings.Index(s, ": "); i > 0 && strings.HasPrefix(s, "routine ") {
		s = s[i+2:]
	}
	if m := errPathRE.FindStringSubmatch(s); m != nil {
		s = m[2]
	}
	return s
}

// live is what a step gave, in a few characters.
// waiting reports whether err is only that whoever asked stopped waiting.
func waiting(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

func live(x routine.Seen) string {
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

// picture is what the step at path gave, drawn by what it is: what its items are comes
// from the name it gave, which a list part carries over from what came in.
func picture(cat *routine.Catalog, d compose.Draft, path string, v any) *compose.Picture {
	as, _ := d.Step(path)["as"].(string)
	var ent routine.Entity
	items := ""
	for _, n := range d.Scope(cat, nextGap(path)) {
		if n.Name == as && as != "" {
			ent, _ = cat.Entity(n.Entity)
			items = n.Items
		}
	}
	p := compose.PictureOf(v, items, ent)
	if p.Kind == "" {
		return nil
	}
	return &p
}
