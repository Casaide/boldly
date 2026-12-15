// Package system keeps the systems added in Boldly itself: which kind of system, and where it
// is. No address is built into Boldly; a system is added in Settings (or found), and kept in
// Boldly's own data, as CUE a person can read and edit. config.json may still name systems;
// one added here takes the place of the same kind there.
package system

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"cuelang.org/go/cue/cuecontext"
)

// File is the file in Boldly's data folder that holds the systems.
const File = "systems.cue"

// System is one system Boldly reads from: its kind (an adapter that can be set up, such as
// "jellyfin") and its address.
type System struct {
	Kind string
	URL  string
}

// Kind is a kind of system that can be added: the adapter, and what to call it.
type Kind struct {
	ID      string // the adapter, e.g. "jellyfin"
	Title   string // "Jellyfin"
	Example string // an address to show in the empty field, e.g. "http://server:8096"
	Account bool   // people link their own account in it, once it is added
}

// Store keeps the systems in Dir/systems.cue.
type Store struct {
	Dir string
	mu  sync.Mutex
}

var kindRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Check says what is wrong with sys, if anything.
func Check(sys System) error {
	if !kindRe.MatchString(sys.Kind) {
		return fmt.Errorf("%q is not a kind of system", sys.Kind)
	}
	u, err := url.Parse(sys.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(sys.URL, "\"\\\n\r\t ") {
		return fmt.Errorf("%q is not a web address: it starts http:// or https:// and names a host", sys.URL)
	}
	return nil
}

// List is every system kept, by kind.
func (s *Store) List() ([]System, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list()
}

func (s *Store) list() ([]System, error) {
	b, err := os.ReadFile(filepath.Join(s.Dir, File))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := cuecontext.New().CompileBytes(b)
	var m map[string]struct {
		URL string `json:"url"`
	}
	if err := v.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	var out []System
	for kind, sys := range m {
		out = append(out, System{Kind: kind, URL: sys.URL})
	}
	slices.SortFunc(out, func(a, b System) int { return strings.Compare(a.Kind, b.Kind) })
	return out, nil
}

// Put keeps sys, in place of any system of its kind.
func (s *Store) Put(sys System) error {
	sys.URL = strings.TrimRight(strings.TrimSpace(sys.URL), "/")
	if err := Check(sys); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.list()
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(o System) bool { return o.Kind == sys.Kind })
	return s.write(append(all, sys))
}

// PutAll keeps every system of all, each in place of any of its kind.
func (s *Store) PutAll(all []System) error {
	for i := range all {
		all[i].URL = strings.TrimRight(strings.TrimSpace(all[i].URL), "/")
		if err := Check(all[i]); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, err := s.list()
	if err != nil {
		return err
	}
	kept = slices.DeleteFunc(kept, func(o System) bool {
		return slices.ContainsFunc(all, func(n System) bool { return n.Kind == o.Kind })
	})
	return s.write(append(kept, all...))
}

// Remove forgets the system of kind.
func (s *Store) Remove(kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.list()
	if err != nil {
		return err
	}
	return s.write(slices.DeleteFunc(all, func(o System) bool { return o.Kind == kind }))
}

func (s *Store) write(all []System) error {
	slices.SortFunc(all, func(a, b System) int { return strings.Compare(a.Kind, b.Kind) })
	var b strings.Builder
	b.WriteString("// The systems added in Boldly (Settings › Sources), by kind. Boldly writes this file;\n// you may edit it, and Boldly reads it when it starts.\n")
	for _, sys := range all {
		fmt.Fprintf(&b, "%s: url: %s\n", sys.Kind, strconv.Quote(sys.URL))
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, File+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(b.String()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(s.Dir, File))
}
