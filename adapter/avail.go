package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/plugin"
)

// Availability is part of every adapter's contract: Boldly wraps apps, systems and APIs that
// come and go, and one being away never breaks the rest. A source is up or down; while it is
// down its verbs answer at once with *Unavailable, a read with what the source last said,
// and a call is let through now and then (and Check asks every source) so it comes back by
// itself.

// Availability is whether a source answers now.
type Availability struct {
	Source  string
	Up      bool
	Since   time.Time // when it last went up or down
	Reason  string    // why it is down
	Checked time.Time // when it was last asked
}

// Unavailable is a call to a source that is down. Last, for a read, is what the source last
// answered to the same call, at LastAt; nil when it never did or for an act.
type Unavailable struct {
	Availability
	Last   any
	LastAt time.Time
}

func (u *Unavailable) Error() string {
	return fmt.Sprintf("%s unavailable since %s: %s", u.Source, u.Since.Format("15:04"), u.Reason)
}

func (u *Unavailable) Unwrap() error { return plugin.ErrUnavailable }

// retryAfter is how long calls to a source that is down are answered without asking it;
// then one is let through to see.
const retryAfter = 20 * time.Second

// lastKept is how many read answers are kept to answer with while their source is down.
const lastKept = 512

type lastRead struct {
	v  any
	at time.Time
}

type avail struct {
	mu    sync.Mutex
	state map[string]*Availability
	last  map[string]lastRead
	order []string // keys of last, oldest first
	now   func() time.Time

	dir   string // where the last answers are kept across restarts; "" for nowhere
	dirty bool   // answers kept since the last save
}

func (a *avail) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// refuse is the answer to a call to source while it is down and was asked lately; nil lets
// the call go ahead.
func (a *avail) refuse(source, key string, read bool) *Unavailable {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.state[source]
	if st == nil || st.Up || a.clock().Sub(st.Checked) >= retryAfter {
		if st != nil && !st.Up {
			st.Checked = a.clock() // this call is the one let through to see
		}
		return nil
	}
	return a.unavailable(st, key, read)
}

func (a *avail) unavailable(st *Availability, key string, read bool) *Unavailable {
	u := &Unavailable{Availability: *st}
	if l, ok := a.last[key]; ok && read {
		u.Last, u.LastAt = l.v, l.at
	}
	return u
}

// mark records an answer from source: up, or down for reason.
func (a *avail) mark(source string, up bool, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.markLocked(source, up, reason)
}

func (a *avail) markLocked(source string, up bool, reason string) *Availability {
	if a.state == nil {
		a.state = map[string]*Availability{}
	}
	now := a.clock()
	st := a.state[source]
	if st == nil {
		st = &Availability{Source: source, Up: true, Since: now}
		a.state[source] = st
	}
	if st.Up != up {
		st.Since = now
	}
	st.Up, st.Checked = up, now
	st.Reason = ""
	if !up {
		st.Reason = reason
	}
	return st
}

// failed records a call that could not reach source, and is what the caller gets.
func (a *avail) failed(source, key string, read bool, reason string) *Unavailable {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.unavailable(a.markLocked(source, false, reason), key, read)
}

// keep remembers a read's answer, to answer with while its source is down.
func (a *avail) keep(key string, v any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == nil {
		a.last = map[string]lastRead{}
	}
	if _, ok := a.last[key]; !ok {
		a.order = append(a.order, key)
		if len(a.order) > lastKept {
			delete(a.last, a.order[0])
			a.order = a.order[1:]
		}
	}
	a.last[key] = lastRead{v, a.clock()}
	a.dirty = true
}

// lastFile is the file in a state folder that holds the last answers.
const lastFile = "last-answers.json"

type savedRead struct {
	Key string    `json:"key"`
	At  time.Time `json:"at"`
	V   any       `json:"v"`
}

// KeepIn keeps the last answers in dir, so they outlive Boldly: an app the system stops and
// starts again still has what each source last said. It reads what dir holds now; Save
// writes. A file that can't be read is started afresh: it is only a cache.
func (h *Host) KeepIn(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	a := &h.avail
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dir = dir
	b, err := os.ReadFile(filepath.Join(dir, lastFile))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var saved []savedRead
	if json.Unmarshal(b, &saved) != nil {
		return nil
	}
	if a.last == nil {
		a.last = map[string]lastRead{}
	}
	for _, r := range saved {
		if _, ok := a.last[r.Key]; !ok {
			a.order = append(a.order, r.Key)
			a.last[r.Key] = lastRead{r.V, r.At}
		}
	}
	for len(a.order) > lastKept {
		delete(a.last, a.order[0])
		a.order = a.order[1:]
	}
	return nil
}

// Save writes the last answers to the folder KeepIn named, when there are new ones.
func (h *Host) Save() error {
	a := &h.avail
	a.mu.Lock()
	if a.dir == "" || !a.dirty {
		a.mu.Unlock()
		return nil
	}
	saved := make([]savedRead, 0, len(a.order))
	for _, k := range a.order {
		saved = append(saved, savedRead{k, a.last[k].at, a.last[k].v})
	}
	dir := a.dir
	a.dirty = false
	a.mu.Unlock()
	b, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, lastFile+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, lastFile))
}

func (a *avail) get(source string) Availability {
	a.mu.Lock()
	defer a.mu.Unlock()
	if st := a.state[source]; st != nil {
		return *st
	}
	return Availability{Source: source, Up: true}
}

func (a *avail) all() []Availability {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Availability, 0, len(a.state))
	for _, st := range a.state {
		out = append(out, *st)
	}
	return out
}

// hangAfter is how long a source may keep a call waiting before a deadline that ends it is
// put down to the source rather than to the asker.
const hangAfter = 4 * time.Second

// gaveUp says a call ended because its asker did, not its source: the request was cancelled
// (a press superseded, a page closed), or its deadline passed when the call itself had waited
// less than hangAfter (the time went on other reads first).
func gaveUp(ctx context.Context, waited time.Duration) bool {
	switch err := ctx.Err(); {
	case errors.Is(err, context.Canceled):
		return true
	case errors.Is(err, context.DeadlineExceeded):
		return waited < hangAfter
	}
	return false
}

// callKey names a call for the answers kept: who asked, the verb and its params. What a
// source said to one person is theirs alone.
func callKey(ctx context.Context, verb string, params map[string]any) string {
	b, _ := json.Marshal(params) // map keys come out sorted
	who := ""
	if p, ok := person.From(ctx); ok {
		who = p.ID
	}
	return who + " " + verb + " " + string(b)
}

// unreachable reports whether err says the source could not be reached, rather than that it
// answered no; and the reason, short.
func unreachable(err error) (string, bool) {
	var (
		ue *url.Error
		ne net.Error
		st interface{ HTTPStatus() int }
	)
	switch {
	case errors.Is(err, plugin.ErrUnavailable):
		return strings.TrimPrefix(err.Error(), plugin.ErrUnavailable.Error()+": "), true
	case errors.As(err, &st) && (st.HTTPStatus() == 502 || st.HTTPStatus() == 503 || st.HTTPStatus() == 504):
		return err.Error(), true
	case errors.As(err, &ue), errors.As(err, &ne), errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return err.Error(), true
	}
	return "", false
}

// Availability is whether source (as Source names it: "Jellyfin") answers now.
func (h *Host) Availability(source string) Availability { return h.avail.get(source) }

// Availabilities is every source asked so far.
func (h *Host) Availabilities() []Availability { return h.avail.all() }

// Check asks every plugin with a "check" verb whether it answers: called like any read, so
// its answer (or its exit 75) marks the plugin up or away. The rest are found up or down by
// their calls.
func (h *Host) Check(ctx context.Context) {
	cat := h.Catalog()
	for _, v := range cat.Verbs() {
		if owner, ok := cat.Owner(v); ok && v == owner.Adapter+".check" {
			h.callAs(ctx, cat, v, nil, true)
		}
	}
}

// Kept is what verb last answered to this person with these params, without asking its
// source: for a glance that must not wait (a station's readout as a page is drawn).
func (h *Host) Kept(ctx context.Context, verb string, params map[string]any) (any, time.Time, bool) {
	if params == nil {
		params = map[string]any{}
	}
	cat := h.Catalog()
	if cat.Check(verb, params) != nil || !h.Allowed(ctx, verb) {
		return nil, time.Time{}, false
	}
	key := callKey(ctx, verb, params)
	h.avail.mu.Lock()
	defer h.avail.mu.Unlock()
	l, ok := h.avail.last[key]
	return l.v, l.at, ok
}
