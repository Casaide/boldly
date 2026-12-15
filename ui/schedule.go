package ui

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/person"
)

// schedule is what routines that start by themselves (start: every) need between runs:
// when each last started, which are running, and what each runner remembers for once.
type schedule struct {
	mu      sync.Mutex
	last    map[string]time.Time       // by runner and routine
	running map[string]bool            // by runner and routine
	mem     map[string]*routine.Memory // by runner: "" is Boldly itself, else a person's id
	loaded  bool                       // read back from the state folder
	save    sync.Mutex                 // one write of schedule.json at a time
}

// Schedule runs routines that start by themselves until ctx ends, looking every tick for
// those due.
func (u *UI) Schedule(ctx context.Context, tick time.Duration) {
	for {
		go u.Tick(ctx, u.opts.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(tick):
		}
	}
}

// due is one routine to run now, and as whom.
type due struct {
	runner string // "" for Boldly itself, else the person's id
	as     *person.Person
	set    *routine.Set
	r      *routine.Routine
}

// Tick runs every routine that starts by itself and is due at now: shared ones (the
// adapters' and the shared folders') once, as Boldly itself; a person's own, from their
// folder, as them. It returns when those runs have ended. One still running from an
// earlier Tick isn't started again. Schedule calls it every interval; a test or a host with
// its own clock can call it directly.
func (u *UI) Tick(ctx context.Context, now time.Time) {
	var wg sync.WaitGroup
	for _, d := range u.dueAt(now) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u.runDue(ctx, d)
		}()
	}
	wg.Wait()
}

// dueAt is what is due at now, marked started.
func (u *UI) dueAt(now time.Time) []due {
	var out []due
	cat := u.host.Catalog()
	if set, err := u.store.load(cat, ""); err == nil {
		for _, r := range set.All() {
			if r.Every > 0 {
				out = append(out, due{set: set, r: r})
			}
		}
	}
	for _, id := range u.peopleWithOwn() {
		p, ok := u.personOf(id)
		if !ok {
			continue // a folder for no one in the household: whose would it run as?
		}
		set, err := u.store.load(cat, id)
		if err != nil {
			continue
		}
		for _, name := range u.ownNames(id) {
			if r := set.Get(name); r != nil && r.Every > 0 {
				out = append(out, due{runner: id, as: &p, set: set, r: r})
			}
		}
	}
	s := &u.sched
	s.mu.Lock()
	defer s.mu.Unlock()
	u.readBack()
	return slices.DeleteFunc(out, func(d due) bool {
		k := d.runner + "/" + d.r.Name
		if s.running[k] || (!s.last[k].IsZero() && now.Sub(s.last[k]) < d.r.Every) {
			return true
		}
		s.last[k], s.running[k] = now, true
		return false
	})
}

// runDue runs d with its runner's memory, for no longer than it waits between runs (at most
// ten minutes), and keeps what it remembers.
func (u *UI) runDue(ctx context.Context, d due) {
	k := d.runner + "/" + d.r.Name
	defer func() {
		u.sched.mu.Lock()
		delete(u.sched.running, k)
		u.sched.mu.Unlock()
	}()
	limit := min(d.r.Every, 10*time.Minute)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if d.as != nil {
		ctx = person.With(ctx, *d.as)
	}
	ctx = routine.WithMemory(ctx, u.memory(d.runner))
	if err := d.r.Run(ctx, nil, u.host); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("schedule: %s: %v", k, err)
	}
	u.keep()
}

// peopleWithOwn is the ids of those with a folder of their own routines.
func (u *UI) peopleWithOwn() []string {
	if len(u.store.dirs) == 0 || u.store.dirs[0] == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(u.store.dirs[0], "people"))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// personOf is the person with id: the owner on a Boldly for one.
func (u *UI) personOf(id string) (person.Person, bool) {
	if u.opts.People != nil {
		if p, ok := u.opts.People(id); ok {
			return p, true
		}
	}
	if id == person.Owner.ID {
		return person.Owner, true
	}
	return person.Person{}, false
}

// ownNames is the names of the routines in id's own folder.
func (u *UI) ownNames(id string) []string {
	files, _ := filepath.Glob(filepath.Join(u.store.personal(id), "*.cue"))
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if name, err := routine.NameIn(b); err == nil {
			out = append(out, name)
		}
	}
	return out
}

// kept is what the schedule keeps in the state folder.
type kept struct {
	Last     map[string]time.Time `json:"last"`     // when each started, by runner and routine
	Remember map[string][]string  `json:"remember"` // once keys that hold, by runner
}

// readBack reads what was kept the first time it is needed; u.sched.mu is held.
func (u *UI) readBack() {
	s := &u.sched
	if s.loaded {
		return
	}
	s.loaded = true
	s.last, s.running, s.mem = map[string]time.Time{}, map[string]bool{}, map[string]*routine.Memory{}
	if u.opts.State == "" {
		return
	}
	var k kept
	if b, err := os.ReadFile(u.keptFile()); err == nil {
		if err := json.Unmarshal(b, &k); err != nil {
			log.Printf("schedule: %v", err)
		}
	}
	for key, at := range k.Last {
		s.last[key] = at
	}
	for who, keys := range k.Remember {
		m := routine.NewMemory()
		m.Hold(keys...)
		s.mem[who] = m
	}
}

// memory is runner's memory for once.
func (u *UI) memory(runner string) *routine.Memory {
	s := &u.sched
	s.mu.Lock()
	defer s.mu.Unlock()
	u.readBack()
	if s.mem[runner] == nil {
		s.mem[runner] = routine.NewMemory()
	}
	return s.mem[runner]
}

func (u *UI) keptFile() string { return filepath.Join(u.opts.State, "schedule.json") }

// keep writes when each routine last started and every runner's memory to the state
// folder, when there is one.
func (u *UI) keep() {
	if u.opts.State == "" {
		return
	}
	s := &u.sched
	s.save.Lock()
	defer s.save.Unlock()
	s.mu.Lock()
	k := kept{Last: map[string]time.Time{}, Remember: map[string][]string{}}
	for key, at := range s.last {
		k.Last[key] = at
	}
	for who, m := range s.mem {
		keys := m.Held()
		slices.Sort(keys)
		k.Remember[who] = keys
	}
	s.mu.Unlock()
	b, _ := json.MarshalIndent(k, "", "\t")
	tmp := u.keptFile() + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		log.Printf("schedule: %v", err)
		return
	}
	if err := os.Rename(tmp, u.keptFile()); err != nil {
		log.Printf("schedule: %v", err)
	}
}
