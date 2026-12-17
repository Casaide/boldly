package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly/caller"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/plugin"
)

// Host is every adapter behind one catalog: the plugins, in-process or executables. It
// knows none of them by name.
type Host struct {
	runner    *plugin.Runner
	manifests [][]byte

	mu  sync.RWMutex
	cat *routine.Catalog

	avail avail

	sourcesMu   sync.Mutex
	sourcesBusy bool // a refresh is on its way, behind
	sourcesAt   time.Time
	sources     []SourceState

	// Problems says which plugins were left out, and why.
	Problems []string

	// Allow is the host's say on who may call a verb, given the role the verb's manifest
	// names ("" when it names none). Set it before the Host is used; nil lets anyone.
	Allow func(ctx context.Context, role string) bool
}

// newCatalog is routine.NewCatalog; tests count the builds.
var newCatalog = routine.NewCatalog

// New asks every plugin for its manifest and builds the catalog. A plugin whose manifest
// can't be read or checked is left out, and said so in Problems.
func New(ctx context.Context, runner *plugin.Runner) (*Host, error) {
	h := &Host{runner: runner}
	var ms []plugin.Manifest
	var err error
	if runner != nil && (runner.Dir != "" || len(runner.Funcs) > 0) {
		if ms, err = runner.List(ctx); err != nil { // no plugins, said so: Boldly runs on what it has
			h.Problems = append(h.Problems, fmt.Sprintf("plugins left out: %v", err))
		}
	}
	all := h.manifests
	for _, m := range ms {
		all = append(all, m.Source)
	}
	// One catalog of everything, usually; only when that fails is each plugin tried in
	// turn, to leave out the ones that break it. Each try is a whole catalog, the slow part.
	cat, err := newCatalog(routine.Facts{}, all...)
	if err == nil {
		h.manifests = all
	} else {
		for _, m := range ms {
			if _, err := newCatalog(routine.Facts{}, append(h.manifests, m.Source)...); err != nil {
				h.Problems = append(h.Problems, fmt.Sprintf("plugin %s left out: %v", m.Name, err))
				continue
			}
			h.manifests = append(h.manifests, m.Source)
		}
		if cat, err = newCatalog(routine.Facts{}, h.manifests...); err != nil {
			return nil, err
		}
	}
	h.cat = cat
	return h, nil
}

// Catalog is the current catalog; Refresh replaces it.
func (h *Host) Catalog() *routine.Catalog {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.cat
}

// Refresh reads every pick source and rebuilds the catalog with what they hold now. A source
// that can't be read is left unread: its picks then take any value until it can be.
func (h *Host) Refresh(ctx context.Context) error {
	facts := routine.Facts{Lists: map[string][]routine.Choice{}}
	cat := h.Catalog()
	for from, pk := range cat.Picks() {
		vb, _ := cat.Verb(from)
		out, err := h.call(ctx, cat, from, nil)
		if err != nil {
			continue
		}
		entries, _ := listAt(out, vb.Items)
		facts.Lists[from] = pk.Choices(entries)
	}
	next, err := routine.NewCatalog(facts, h.manifests...)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.cat = next
	h.mu.Unlock()
	return nil
}

// Link trades a person's login in source for their own account there, by whichever adapter
// declares the account. It keeps nothing; the caller stores the link.
func (h *Host) Link(ctx context.Context, source, username, password string) (caller.Link, error) {
	acc, ok := h.Catalog().Accounts()[source]
	if !ok {
		return caller.Link{}, fmt.Errorf("no account to link in %q", source)
	}
	return h.runner.Link(ctx, acc.Adapter, username, password)
}

// ErrForbidden is a verb the person asking may not call.
var ErrForbidden = errors.New("not allowed")

// Allowed reports whether whoever ctx carries may call verb: the host's Allow says, given the
// role the verb's manifest names. With no Allow, anyone may.
func (h *Host) Allowed(ctx context.Context, verb string) bool {
	vb, ok := h.Catalog().Verb(verb)
	return ok && (h.Allow == nil || h.Allow(ctx, vb.Role))
}

// Call runs one verb with params, checked against the catalog first, and returns its result
// as decoded JSON. It is a routine.Caller.
func (h *Host) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	return h.call(ctx, h.Catalog(), verb, params)
}

func (h *Host) call(ctx context.Context, cat *routine.Catalog, verb string, params map[string]any) (any, error) {
	return h.callAs(ctx, cat, verb, params, false)
}

// callAs is call; a check (a plugin's own <name>.check) goes through to its source even
// while it is known to be down, since finding out whether it's back is the point.
func (h *Host) callAs(ctx context.Context, cat *routine.Catalog, verb string, params map[string]any, check bool) (any, error) {
	if params == nil {
		params = map[string]any{}
	}
	if err := cat.Check(verb, params); err != nil {
		return nil, err
	}
	if !h.Allowed(ctx, verb) {
		c, _ := caller.From(ctx)
		return nil, fmt.Errorf("%s: %w for %s", verb, ErrForbidden, c.Name)
	}
	owner, _ := cat.Owner(verb)
	vb, _ := cat.Verb(verb)
	source, key, read := h.Source(verb), callKey(ctx, verb, params), vb.Tier != "act"
	if u := h.avail.refuse(source, key, read); u != nil && !check {
		return nil, u
	}
	start := time.Now()
	res, err := h.run(ctx, owner, verb, params)
	if err != nil {
		if gaveUp(ctx, time.Since(start)) {
			return nil, err // the asker went, or its time went on something else: no word on the source
		}
		if reason, ok := unreachable(err); ok {
			return nil, h.avail.failed(source, key, read, reason)
		}
		h.avail.mark(source, true, "") // it answered, if with no
		return nil, err
	}
	h.avail.mark(source, true, "")
	if read {
		h.avail.keep(key, res)
	}
	return res, nil
}

// run calls the adapter that owns verb.
func (h *Host) run(ctx context.Context, owner routine.Owner, verb string, params map[string]any) (any, error) {
	out, err := h.runner.Run(ctx, owner.Adapter, owner.Verb, params)
	if err != nil {
		return nil, err
	}
	var res any
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("%s: %w", verb, err)
	}
	return res, nil
}

// listAt is the list of objects at path in a result ("" is the result itself).
func listAt(v any, path string) ([]map[string]any, bool) {
	if path != "" {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		v = m[path]
	}
	l, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]map[string]any, 0, len(l))
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, true
}

// Source is what people call whoever answers verb: the plugin that offers it.
func (h *Host) Source(verb string) string {
	owner, _ := h.Catalog().Owner(verb)
	name := owner.Adapter
	if name == "" {
		return "That source"
	}
	return title(name)
}

func title(name string) string {
	if name == "" {
		return ""
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// sourcesEvery is how long a sources count is kept: asking every provider is not free.
const sourcesEvery = 30 * time.Second

// SourceState is one source Boldly reads from and whether it answers.
type SourceState struct {
	Name   string
	OK     bool
	Detail string // version, page count, or what is wrong
}

// SourceList is every source Boldly reads from (each plugin that isn't part of Boldly itself,
// with what its check says when it has one), then the plugins left out. It is kept for a while: asking every provider is not free.
func (h *Host) SourceList(ctx context.Context) []SourceState {
	h.sourcesMu.Lock()
	defer h.sourcesMu.Unlock()
	if h.sourcesAt.IsZero() || time.Since(h.sourcesAt) >= sourcesEvery {
		h.sources, h.sourcesAt = h.sourceList(ctx), time.Now()
	}
	// Whether each answers is known between asks too, from its calls.
	out := append([]SourceState(nil), h.sources...)
	for i, s := range out {
		if a := h.avail.get(s.Name); !a.Up {
			out[i].OK, out[i].Detail = false, "unavailable since "+a.Since.Format("15:04")+": "+a.Reason
		}
	}
	return out
}

func (h *Host) sourceList(ctx context.Context) []SourceState {
	var out []SourceState
	cat := h.Catalog()
	for _, a := range cat.Adapters() {
		if a.Own {
			continue
		}
		s := SourceState{Name: title(a.Name), OK: true, Detail: strings.TrimSpace("plugin " + a.Version)}
		if _, ok := cat.Verb(a.Name + ".check"); ok {
			v, err := h.callAs(ctx, cat, a.Name+".check", nil, true)
			if err != nil {
				s.OK, s.Detail = false, err.Error()
			} else if m, ok := v.(map[string]any); ok {
				if d, ok := m["detail"].(string); ok {
					s.Detail = d
				}
			}
		}
		out = append(out, s)
	}
	for _, p := range h.Problems {
		out = append(out, SourceState{Name: "Plugin", Detail: p})
	}
	return out
}

// SourcesKnown is Sources without waiting: the last count, a fresh one asked for behind
// when it is old; until the first comes back, the sources whose state is known from calls.
func (h *Host) SourcesKnown(ctx context.Context) (ok, all int) {
	h.sourcesMu.Lock()
	list := append([]SourceState(nil), h.sources...)
	stale := h.sourcesAt.IsZero() || time.Since(h.sourcesAt) >= sourcesEvery
	if stale && !h.sourcesBusy {
		h.sourcesBusy = true
		go func() {
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			l := h.sourceList(rctx)
			h.sourcesMu.Lock()
			h.sources, h.sourcesAt, h.sourcesBusy = l, time.Now(), false
			h.sourcesMu.Unlock()
		}()
	}
	h.sourcesMu.Unlock()
	if list == nil {
		own := map[string]bool{}
		for _, a := range h.Catalog().Adapters() {
			own[title(a.Name)] = a.Own
		}
		for _, a := range h.avail.all() {
			if !own[a.Source] {
				list = append(list, SourceState{Name: a.Source, OK: a.Up})
			}
		}
	}
	for _, s := range list {
		if a := h.avail.get(s.Name); s.OK && a.Up {
			ok++
		}
	}
	return ok, len(list)
}

// Sources counts the sources Boldly reads from and how many of them answer now.
func (h *Host) Sources(ctx context.Context) (ok, all int) {
	list := h.SourceList(ctx)
	for _, s := range list {
		if s.OK {
			ok++
		}
	}
	return ok, len(list)
}

// Plugins are the manifests of the plugins in the catalog, by name: what another Boldly
// needs to offer them as its own (package remote). Plugins left out are not among them.
func (h *Host) Plugins(ctx context.Context) ([]plugin.Manifest, error) {
	if h.runner == nil {
		return nil, nil
	}
	in := map[string]bool{}
	for _, a := range h.Catalog().Adapters() {
		in[a.Name] = true
	}
	ms, err := h.runner.List(ctx)
	if err != nil {
		return nil, err
	}
	out := ms[:0]
	for _, m := range ms {
		if in[m.Name] {
			out = append(out, m)
		}
	}
	return out, nil
}
