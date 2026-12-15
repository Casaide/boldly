// Package demo is four made-up sources as plugins: a film library ("films"), notes and
// lists ("notes"), a machine to look after ("machine") and a phone's radio ("radio"). Nothing is real and nothing is
// reached over a network; they keep their state in memory. They're what Boldly's own tests
// run against, and what a newcomer sees with nothing else installed: the same contract,
// entities and stations a real source brings, so the framework never depends on any one.
package demo

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casaide/subroutine/plugin"
)

//go:embed films.cue
var filmsCUE []byte

//go:embed notes.cue
var notesCUE []byte

//go:embed machine.cue
var machineCUE []byte

// Names of the demo plugins.
const (
	Films   = "films"
	Notes   = "notes"
	Machine = "machine"
)

// Demo is the made-up world the plugins share. The zero value is not ready: use New.
type Demo struct {
	mu    sync.Mutex
	now   func() time.Time
	away  map[string]string // plugin -> why it can't be reached
	calls map[string]int    // verb -> how many times it was called

	media    []Media
	places   map[string]int // media id -> seconds in, where it was left
	devices  []Device
	sessions []Session
	scans    int

	pages    map[string]*Page
	versions map[string][]Version

	alerting bool
	acked    map[string]bool
	volumes  []Volume
}

// New is the demo world as it starts: a small library, a few lists, a calm machine.
func New() *Demo {
	d := &Demo{now: time.Now, away: map[string]string{}, calls: map[string]int{}, places: map[string]int{}, acked: map[string]bool{}, versions: map[string][]Version{}}
	d.media = library()
	d.devices = []Device{{ID: "tv", Name: "Living room TV", Client: "Demo TV", Online: true}, {ID: "speaker", Name: "Kitchen speaker", Client: "Demo speaker"}}
	d.pages = pages()
	d.volumes = []Volume{
		{ID: "media", Label: "Media", Device: "/dev/md0", Size: 4e12, Used: 3.76e12, Avail: 0.24e12, Percent: 94},
		{ID: "photos", Label: "Photos", Device: "/dev/sdb1", Size: 2e12, Used: 1.42e12, Avail: 0.58e12, Percent: 71},
		{ID: "system", Label: "System", Device: "/dev/sda2", Size: 5e11, Used: 2e11, Avail: 3e11, Percent: 40},
	}
	return d
}

// Plugins are the demo plugins, by name, as in-process plugins.
func (d *Demo) Plugins() map[string]plugin.Func {
	return map[string]plugin.Func{Films: d.films(), Notes: d.notes(), Machine: d.machine(), Radio: d.radio()}
}

// SetAway makes a plugin unreachable (why != "") or reachable again (why == "").
func (d *Demo) SetAway(name, why string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if why == "" {
		delete(d.away, name)
	} else {
		d.away[name] = why
	}
}

// SetAlert raises the machine's alert (a disk filling up) or clears it.
func (d *Demo) SetAlert(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.alerting = on
}

// Calls is how many times verb was called.
func (d *Demo) Calls(verb string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls[verb]
}

// verbs wraps each handler: counted, refused while its plugin is away, under the lock.
func (d *Demo) verbs(name string, hs map[string]func(json.RawMessage) (any, error)) map[string]plugin.Verb {
	out := map[string]plugin.Verb{}
	hs[name+".check"] = func(json.RawMessage) (any, error) { return map[string]any{"detail": "demo " + name}, nil }
	for verb, h := range hs {
		out[verb] = func(_ context.Context, p json.RawMessage) (any, error) {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.calls[verb]++
			if why, ok := d.away[name]; ok {
				return nil, plugin.Away(why)
			}
			return h(p)
		}
	}
	return out
}

// decode reads params into v; a param the verb doesn't take is refused.
func decode(p json.RawMessage, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(p)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("params: %w", err)
	}
	return nil
}

var errNotFound = errors.New("not found")

func sortedKeys[M ~map[string]V, V any](m M) []string { return slices.Sorted(maps.Keys(m)) }

func itoa(n int) string { return strconv.Itoa(n) }
