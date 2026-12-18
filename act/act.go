// Package act is the power behind an interface where every action is visible: which actions
// there are, what each is made of, what it would do before it does it, and how a row of them
// is saved as a new one. It answers with data. Drawing it is the host's job, in whatever way
// suits its screen, its speaker or its terminal.
package act

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/syntax"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/view"
)

// Engine answers for every action its host's adapters and routine folders offer.
type Engine struct {
	Host *adapter.Host
	// Dirs are folders of routine files, laid over what the adapters bring: a file named
	// like a brought routine takes its place, and a later folder's over an earlier one's.
	// Save writes to the first.
	Dirs []string
	// ExampleFiles are routine files (*.cue) to start a row from, beside Subroutine's own:
	// the host's examples, made for its sources. Each opens in a composer as a copy.
	ExampleFiles fs.FS
	// Keep is how long a read made while composing is kept for the next press: a scan that
	// takes seconds is made once, not again on every key. A read still going when a
	// press stops waiting goes on, and the next press waits for it. Zero keeps none.
	Keep time.Duration

	reads    map[string]*read // what Keep keeps, by verb and params
	mu       sync.Mutex
	routines *loaded   // the last Routines, kept while nothing it was made from changed
	examples []Example // Examples, for the catalog it was made for
	exCat    *routine.Catalog
}

// loaded is a Routines answer and what it was made from.
type loaded struct {
	cat   *routine.Catalog
	files string // the folders' routine files: name, size and time changed
	set   *routine.Set
	err   error
}

// Action is one thing that can be done: a plugin's verb, or a routine of other actions.
type Action struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Kind is "verb" or "routine".
	Kind string `json:"kind"`
	// Tier is "read" for an action that only looks, "act" for one that changes something.
	// A routine acts if any step inside it does.
	Tier string `json:"tier"`
	// Source is the plugin that answers a verb, by name.
	Source string `json:"source,omitempty"`
	// Place and Role are the routine's or verb's own words for the host (see Subroutine).
	Place  string   `json:"place,omitempty"`
	Role   string   `json:"role,omitempty"`
	Params []string `json:"params,omitempty"`
}

// Opened is an action and what it is made of.
type Opened struct {
	Action
	// Says is a routine as one line, the way sub prints it and reads it back.
	Says string `json:"says,omitempty"`
	// Steps are a routine's steps in their stored form; a step that runs another routine
	// opens with Open in turn, down to plugin verbs.
	Steps []any `json:"steps,omitempty"`
	// Runs are the actions the steps call or run, in order, each once.
	Runs []string `json:"runs,omitempty"`
}

// Trial is what an action did with its acts held back: the reads ran for real, the acts
// only say what they would have done.
type Trial struct {
	Result any `json:"result,omitempty"`
	// View is what a verb's result is, for whatever draws it (see Seen.View).
	View  *view.View `json:"view,omitempty"`
	Steps []Seen     `json:"steps,omitempty"`
	Held  []Held     `json:"held,omitempty"`
	Error string     `json:"error,omitempty"`
}

// Seen is one step as it ran.
type Seen struct {
	Path  string         `json:"path"`
	Verb  string         `json:"verb,omitempty"`
	With  map[string]any `json:"with,omitempty"`
	Value any            `json:"value,omitempty"`
	// View is what the value is, as the verb's plugin describes it: a list of items with a
	// label, a sub-line, a value and a state ("Basil", "kitchen window", "22% wet", warn),
	// a card, a chart. A device with a voice or a 16×2 screen can say it without knowing
	// what a plant is.
	View *view.View `json:"view,omitempty"`
	// Picture is the value drawn by what it is, from the composer: a number a readout, a list
	// with a signal field a scan plot, with a percent meters, with a state a status board, a
	// series a trace, one thing its fields. Views says the other ways it can be drawn.
	Picture *compose.Picture `json:"picture,omitempty"`
	Error   string           `json:"error,omitempty"`
}

// Held is an act that was not done, and what it would have been done with.
type Held struct {
	Verb   string         `json:"verb"`
	Title  string         `json:"title"`
	Params map[string]any `json:"params"`
	// On is what it would act on, by name, when an earlier step read it: "Basil".
	On string `json:"on,omitempty"`
}

// ErrUnknown is an action no adapter or routine here offers.
var ErrUnknown = errors.New("no such action")

// Routines loads every routine the engine sees: what the adapters bring, with the folders
// over it. A routine that can't load is left out, and said in the error, which is nil when
// they all loaded.
func (e *Engine) Routines() (*routine.Set, error) {
	cat := e.Host.Catalog()
	files := e.stamp()
	e.mu.Lock()
	if l := e.routines; l != nil && l.cat == cat && l.files == files {
		e.mu.Unlock()
		return l.set, l.err
	}
	e.mu.Unlock()
	set, err := e.load(cat)
	e.mu.Lock()
	e.routines = &loaded{cat, files, set, err}
	e.mu.Unlock()
	return set, err
}

// stamp says what the folders' routine files are now: a change to any is a new stamp.
func (e *Engine) stamp() string {
	var b strings.Builder
	for _, dir := range e.Dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.cue"))
		for _, f := range files {
			if fi, err := os.Stat(f); err == nil {
				fmt.Fprintf(&b, "%s %d %d\n", f, fi.Size(), fi.ModTime().UnixNano())
			}
		}
	}
	return b.String()
}

func (e *Engine) load(cat *routine.Catalog) (*routine.Set, error) {
	srcs := map[string][]byte{}
	for p, b := range cat.Brought() {
		srcs[filepath.Base(p)] = b
	}
	for _, dir := range e.Dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.cue"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			srcs[filepath.Base(f)] = b
		}
	}
	set, failed := cat.LoadEach(srcs)
	var errs []error
	for _, f := range failed {
		if !errors.Is(f, routine.ErrNoAdapter) {
			errs = append(errs, f)
		}
	}
	return set, errors.Join(errs...)
}

// List is every action: the verbs, then the routines, each by name.
func (e *Engine) List() ([]Action, error) {
	cat := e.Host.Catalog()
	var out []Action
	verbs := cat.Verbs()
	slices.Sort(verbs)
	for _, id := range verbs {
		out = append(out, e.verb(cat, id))
	}
	set, err := e.Routines()
	if set == nil {
		return out, err
	}
	rs := set.All()
	slices.SortFunc(rs, func(a, b *routine.Routine) int { return strings.Compare(a.Name, b.Name) })
	for _, r := range rs {
		out = append(out, e.routine(cat, set, r))
	}
	return out, err
}

// Open is an action and what it is made of.
func (e *Engine) Open(name string) (Opened, error) {
	cat := e.Host.Catalog()
	if _, ok := cat.Verb(name); ok {
		return Opened{Action: e.verb(cat, name)}, nil
	}
	set, _ := e.Routines()
	r := get(set, name)
	if r == nil {
		return Opened{}, fmt.Errorf("%s: %w", name, ErrUnknown)
	}
	d := compose.Draft{Title: r.Title, Every: r.EveryText(), On: r.On, Item: r.Item, Steps: r.Steps(), Params: r.ParamNames()}
	d.Title = "" // the title is the action's own, not one of its steps
	return Opened{Action: e.routine(cat, set, r), Says: syntax.String(cat, d), Steps: r.Steps(), Runs: runs(r.Steps())}, nil
}

// Try runs an action with its acts held back.
func (e *Engine) Try(ctx context.Context, name string, args map[string]any) (Trial, error) {
	cat := e.Host.Catalog()
	h := &holder{host: e.Host}
	if vb, ok := cat.Verb(name); ok {
		v, err := h.Call(ctx, name, args)
		t := Trial{Result: v, Held: h.held}
		if vb.Tier == "act" {
			t.Result = nil
		} else if err == nil {
			t.View = describe(cat, name, v)
		}
		if err != nil {
			t.Error = err.Error()
		}
		return t, nil
	}
	set, _ := e.Routines()
	r := get(set, name)
	if r == nil {
		return Trial{}, fmt.Errorf("%s: %w", name, ErrUnknown)
	}
	var t Trial
	watch := routine.WithWatch(ctx, func(x routine.Seen) {
		s := Seen{Path: x.Path, Verb: x.Verb, With: x.With, Value: x.Value}
		if x.Err != nil {
			s.Error = x.Err.Error()
		} else if vb, ok := cat.Verb(x.Verb); ok && vb.Tier != "act" {
			s.View = describe(cat, x.Verb, x.Value)
		}
		t.Steps = append(t.Steps, s)
	})
	v, err := r.Give(watch, args, h)
	t.Result, t.Held = v, h.held
	nameHeld(t.Held, t.Steps)
	if err != nil {
		t.Error = err.Error()
	}
	return t, nil
}

// Run does an action for real and gives its result.
func (e *Engine) Run(ctx context.Context, name string, args map[string]any) (any, error) {
	if _, ok := e.Host.Catalog().Verb(name); ok {
		return e.Host.Call(ctx, name, args)
	}
	set, _ := e.Routines()
	r := get(set, name)
	if r == nil {
		return nil, fmt.Errorf("%s: %w", name, ErrUnknown)
	}
	return r.Give(ctx, args, e.Host)
}

// Save keeps a row of actions, written as one line ("volume.list > list.where …"), as a new
// routine called title, once it checks: the next row can use it like any other action.
func (e *Engine) Save(title, line string) (Opened, error) {
	if len(e.Dirs) == 0 {
		return Opened{}, errors.New("no folder to save routines in")
	}
	cat := e.Host.Catalog()
	d, _, diags := syntax.Parse(cat, line)
	if len(diags) > 0 {
		return Opened{}, fmt.Errorf("%s", diags)
	}
	d.Title = title
	src := d.Source()
	if _, err := cat.Load(src); err != nil {
		return Opened{}, err
	}
	if err := os.MkdirAll(e.Dirs[0], 0o755); err != nil {
		return Opened{}, err
	}
	if err := os.WriteFile(filepath.Join(e.Dirs[0], d.Name()+".cue"), src, 0o644); err != nil {
		return Opened{}, err
	}
	return e.Open(d.Name())
}

func (e *Engine) verb(cat *routine.Catalog, id string) Action {
	vb, _ := cat.Verb(id)
	owner, _ := cat.Owner(id)
	a := Action{Name: id, Title: vb.Title, Kind: "verb", Tier: vb.Tier, Source: owner.Adapter, Role: vb.Role}
	for _, p := range cat.Params(id) {
		a.Params = append(a.Params, p.Name)
	}
	return a
}

func (e *Engine) routine(cat *routine.Catalog, set *routine.Set, r *routine.Routine) Action {
	return Action{Name: r.Name, Title: r.Title, Kind: "routine", Tier: tier(cat, set, r.Steps(), map[string]bool{r.Name: true}), Place: r.Place, Role: r.Role, Params: r.ParamNames()}
}

// tier is "act" when any step, or any routine a step runs, acts.
func tier(cat *routine.Catalog, set *routine.Set, steps []any, seen map[string]bool) string {
	for _, name := range runs(steps) {
		if vb, ok := cat.Verb(name); ok {
			if vb.Tier == "act" {
				return "act"
			}
			continue
		}
		if r := get(set, name); r != nil && !seen[name] {
			seen[name] = true
			if tier(cat, set, r.Steps(), seen) == "act" {
				return "act"
			}
		}
	}
	return "read"
}

// runs is every verb called and routine run in steps, in order, each once.
func runs(steps []any) []string {
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, s := range x {
				walk(s)
			}
		case map[string]any:
			for _, k := range []string{"call", "run"} {
				if s, ok := x[k].(string); ok && !slices.Contains(out, s) {
					out = append(out, s)
				}
			}
			for _, k := range slices.Sorted(maps.Keys(x)) {
				if k != "call" && k != "run" && k != "with" {
					walk(x[k])
				}
			}
		}
	}
	walk(steps)
	return out
}

// nameHeld says what each held act would act on, from the items the steps read before it.
func nameHeld(held []Held, steps []Seen) {
	labels := map[string]string{}
	for _, s := range steps {
		if s.View != nil && s.View.List != nil {
			for _, it := range s.View.List.Items {
				labels[it.ID] = it.Label
			}
		}
	}
	for i, h := range held {
		for _, v := range h.Params {
			if id, ok := v.(string); ok && labels[id] != "" {
				held[i].On = labels[id]
			}
		}
	}
}

// describe is what a read verb's result is, as its plugin says, or nil when the plugin says
// nothing about it (a number from num.add).
func describe(cat *routine.Catalog, verb string, v any) *view.View {
	vb, _ := cat.Verb(verb)
	if vb.Result == "" {
		return nil // a list or a number from Subroutine's own parts: nothing to say what it is
	}
	out := draw(cat, vb, v)
	return &out
}

func get(set *routine.Set, name string) *routine.Routine {
	if set == nil {
		return nil
	}
	return set.Get(strings.TrimPrefix(name, "my."))
}

// holder calls reads through the host and keeps acts back, saying what they'd have been.
type holder struct {
	host *adapter.Host
	e    *Engine
	held []Held
}

// read is one read Keep keeps: done once it has answered.
type read struct {
	done chan struct{}
	at   time.Time
	v    any
	err  error
}

// kept reads verb with params as composing does: the answer kept from a press before if it
// is fresh, else one asked for now, on its own, so it goes on if ctx stops waiting.
func (e *Engine) kept(ctx context.Context, verb string, params map[string]any) (any, error) {
	if e.Keep <= 0 {
		return e.Host.Call(ctx, verb, params)
	}
	j, _ := json.Marshal(params)
	key := verb + " " + string(j)
	e.mu.Lock()
	if e.reads == nil {
		e.reads = map[string]*read{}
	}
	r := e.reads[key]
	if r == nil || r.stale(e.Keep) {
		for k, old := range e.reads {
			if old.stale(e.Keep) {
				delete(e.reads, k)
			}
		}
		r = &read{done: make(chan struct{})}
		e.reads[key] = r
		go func() {
			c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
			v, err := e.Host.Call(c, verb, params)
			cancel()
			e.mu.Lock()
			r.v, r.err, r.at = v, err, time.Now()
			e.mu.Unlock()
			close(r.done)
		}()
	}
	e.mu.Unlock()
	select {
	case <-r.done:
		e.mu.Lock()
		defer e.mu.Unlock()
		return r.v, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// stale reports whether r has answered and is no longer worth keeping: failed, or older
// than keep. Called with the engine's lock held.
func (r *read) stale(keep time.Duration) bool {
	select {
	case <-r.done:
		return r.err != nil || time.Since(r.at) > keep
	default:
		return false
	}
}

func (h *holder) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	vb, ok := h.host.Catalog().Verb(verb)
	if !ok {
		return nil, fmt.Errorf("%s: %w", verb, ErrUnknown)
	}
	if vb.Tier == "act" || verb == "time.wait" {
		h.held = append(h.held, Held{Verb: verb, Title: vb.Title, Params: params})
		return map[string]any{"would": true, "verb": verb, "params": params}, nil
	}
	if h.e != nil {
		return h.e.kept(ctx, verb, params)
	}
	return h.host.Call(ctx, verb, params)
}

// Look runs a plugin's read and draws what it gave as a view: each item as a row with a
// label, a sub, a value and a state, as the manifest describes its entity, and on each row
// the acts offered on it, ready to run. An interface can show that without knowing what the
// thing is. An action that changes something isn't looked at: try it, then run it.
func (e *Engine) Look(ctx context.Context, name string, args map[string]any) (view.View, error) {
	cat := e.Host.Catalog()
	vb, ok := cat.Verb(name)
	if !ok {
		if _, err := e.Open(name); err != nil {
			return view.View{}, err
		}
		return view.View{}, fmt.Errorf("%s is a routine: look draws a plugin's reads", name)
	}
	if vb.Tier == "act" {
		return view.View{}, fmt.Errorf("%s changes something: try it, then run it", name)
	}
	res, err := e.Host.Call(ctx, name, args)
	if err != nil {
		return view.View{}, err
	}
	v := draw(cat, vb, res)
	v.Heading = vb.Title
	return v, nil
}

// draw is a read's result as a view: each item as a row with a label, a sub, a value and a
// state, as the manifest describes its entity, and on each row the acts offered on it.
func draw(cat *routine.Catalog, vb routine.Verb, res any) view.View {
	now := time.Now()
	ent, _ := cat.Entity(vb.Result)
	v, objs := view.Result(res, vb, ent, now)
	if v.List == nil {
		return v
	}
	for i, o := range objs {
		for _, iv := range cat.ItemVerbs(vb.Result) {
			on, _ := cat.Verb(iv.ID)
			if !on.Row || on.When != "" && view.Field(on.When, o, now) == "" {
				continue
			}
			params, _ := json.Marshal(map[string]string{iv.Param: v.List.Items[i].ID})
			v.List.Items[i].Actions = append(v.List.Items[i].Actions, view.Button{Label: on.Title, Verb: iv.ID, Params: string(params), Confirm: on.Confirm, Danger: on.Danger})
		}
	}
	return v
}
