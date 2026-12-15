package ui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/casaide/subroutine/routine"
)

// store loads the routines, again whenever the catalog or a file changes. Each person sees
// what the adapters bring, overlaid with the shared folders and then their own, people/<id>
// in the first folder: a file with the same name as a routine below takes its place.
type store struct {
	dirs []string

	mu    sync.Mutex
	cache map[string]*loaded // by person id
}

type loaded struct {
	cat    *routine.Catalog
	stamp  string
	set    *routine.Set
	err    error
	notice *Problem // what was left out
	absent *Problem // routines left out for an adapter this Boldly doesn't have; said only under Routines
}

func (s *store) load(cat *routine.Catalog, who string) (*routine.Set, error) {
	l := s.loaded(cat, who)
	return l.set, l.err
}

// notice is the calm word about the person's routines, or nil when they all loaded.
func (s *store) notice(cat *routine.Catalog, who string) *Problem {
	return s.loaded(cat, who).notice
}

// absent is the calm word about routines left out for an adapter this Boldly doesn't have
// (a phone with no plugins), or nil. It is no fault, so only Routines says it.
func (s *store) absent(cat *routine.Catalog, who string) *Problem {
	return s.loaded(cat, who).absent
}

func (s *store) loaded(cat *routine.Catalog, who string) *loaded {
	srcs, stamp, readErr := s.read(who)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		s.cache = map[string]*loaded{}
	}
	if l := s.cache[who]; l != nil && l.cat == cat && l.stamp == stamp && readErr == nil {
		return l
	}
	l := &loaded{cat: cat, stamp: stamp}
	s.cache[who] = l
	var failed []routine.Failure
	if readErr == nil {
		var all []routine.Failure
		l.set, all = cat.LoadEach(withBrought(cat, srcs))
		failed = broken(all)
		if n := len(all) - len(failed); n > 0 {
			var why []string
			for _, f := range all {
				if errors.Is(f, routine.ErrNoAdapter) {
					why = append(why, f.Error())
				}
			}
			l.absent = &Problem{Summary: fmt.Sprintf("%d routine%s need%s an adapter that isn't installed here, so %s left out.", n, plural(n), map[bool]string{true: "s", false: ""}[n == 1], map[bool]string{true: "it is", false: "they are"}[n == 1]), Detail: strings.Join(why, "\n"), Calm: true}
		}
	}
	var why []string
	if readErr != nil {
		why = append(why, readErr.Error())
	}
	for _, f := range failed {
		why = append(why, f.Error())
	}
	if l.set != nil && (len(failed) > 0 || readErr != nil) && len(l.set.All()) > 0 {
		n := len(failed)
		l.notice = &Problem{Summary: fmt.Sprintf("%d routine%s couldn't be loaded, so %s left out; the rest are here.", n, plural(n), map[bool]string{true: "it is", false: "they are"}[n == 1]), Detail: strings.Join(why, "\n")}
		return l
	}
	if l.set != nil && readErr == nil && len(failed) == 0 {
		return l
	}
	switch {
	case readErr != nil:
		l.err = readErr
	case len(failed) > 0:
		l.err = failed[0]
	}
	return l
}

// broken is the failures that are the routine's own fault. One over an adapter this Boldly
// doesn't have (a phone with no plugins) is left out quietly: it isn't broken, only absent.
func broken(failed []routine.Failure) []routine.Failure {
	var out []routine.Failure
	for _, f := range failed {
		if !errors.Is(f, routine.ErrNoAdapter) {
			out = append(out, f)
		}
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// withBrought is what the adapters bring with the folders' files over it: a file named like
// a brought routine (media.cue) takes its place.
func withBrought(cat *routine.Catalog, srcs map[string][]byte) map[string][]byte {
	own := map[string]bool{}
	for p := range srcs {
		own[filepath.Base(p)] = true
	}
	out := make(map[string][]byte, len(srcs))
	for p, b := range cat.Brought() {
		if !own[filepath.Base(p)] {
			out["brought/"+p] = b
		}
	}
	maps.Copy(out, srcs)
	return out
}

// personal is who's own folder, or "".
func (s *store) personal(who string) string {
	if len(s.dirs) == 0 || who == "" {
		return ""
	}
	return filepath.Join(s.dirs[0], "people", who)
}

// read is every .cue file the person sees, by path, and a stamp of their names and times.
func (s *store) read(who string) (map[string][]byte, string, error) {
	byName := map[string]string{} // file name -> path; a personal file replaces a shared one
	var order []string
	dirs := s.dirs
	if p := s.personal(who); p != "" {
		dirs = append(append([]string{}, s.dirs...), p)
	}
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.cue"))
		if err != nil {
			return nil, "", err
		}
		for _, f := range files {
			if _, ok := byName[filepath.Base(f)]; !ok {
				order = append(order, filepath.Base(f))
			}
			byName[filepath.Base(f)] = f
		}
	}
	srcs := map[string][]byte{}
	var stamp strings.Builder
	for _, name := range order {
		f := byName[name]
		st, err := os.Stat(f)
		if err != nil {
			return nil, "", err
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, "", fmt.Errorf("routines: %w", err)
		}
		srcs[f] = b
		fmt.Fprintf(&stamp, "%s %d %s\n", f, st.Size(), st.ModTime().Format(time.RFC3339Nano))
	}
	return srcs, stamp.String(), nil
}

// draft loads a routine being composed with the person's routines, so it can run theirs,
// under file; the error is the draft's own.
func (s *store) draft(cat *routine.Catalog, who, file string, src []byte) (*routine.Set, error) {
	srcs, _, err := s.read(who)
	if err != nil {
		srcs = map[string][]byte{}
	}
	srcs = withBrought(cat, srcs)
	srcs[file] = src
	set, failed := cat.LoadEach(srcs)
	for _, f := range failed {
		if f.File == file {
			return nil, f.Err
		}
	}
	return set, nil
}
