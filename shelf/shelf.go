// Package shelf keeps copies of what plays here on this device, so it plays with no
// connection, and keeps each person's place in what they watched while its source couldn't
// hear, until it can.
//
// A copy is fetched through Boldly's own stream (an HLS playlist and its segments, the same
// path a player asks for), as the person keeping it, and kept in Dir. From then on Serve
// answers that stream path from the device, online or not, so a page drawn from an old
// answer plays the copy too.
package shelf

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/plugin"
	"github.com/casaide/boldly/view"
)

// State is how far a copy has got.
type State string

const (
	None     State = ""         // not kept
	Fetching State = "fetching" // on its way
	Kept     State = "kept"     // whole, plays from here
	Failed   State = "failed"   // cut short; keeping it again carries on
)

// Item is what is kept: the item's id, the stream that plays it here, and what to show it
// by.
type Item struct {
	ID    string `json:"id"`
	Src   string `json:"src"`
	Title string `json:"title,omitempty"`
	Image string `json:"image,omitempty"`
	Type  string `json:"type,omitempty"` // film, episode: as its source says
}

// Copy is an item's copy on this device.
type Copy struct {
	Item
	State State     `json:"state"`
	Done  int       `json:"done"`  // segments fetched
	Total int       `json:"total"` // segments in all; 0 until the playlist is read
	Bytes int64     `json:"bytes"`
	Error string    `json:"error,omitempty"`
	At    time.Time `json:"at"` // when it was kept
}

// Percent is how much of the copy is here.
func (c Copy) Percent() int {
	if c.Total == 0 {
		return 0
	}
	return c.Done * 100 / c.Total
}

// Place is where someone got to in an item while its source couldn't hear.
type Place struct {
	At    int            `json:"at"` // seconds in
	Event view.PlayEvent `json:"event"`
	When  time.Time      `json:"when"`
}

// Shelf is the copies kept in Dir, and the places held there (places.json).
type Shelf struct {
	Dir string
	// Fetch answers stream paths, as the person in the request's context: Boldly's own stream
	// handler.
	Fetch http.Handler
	Now   func() time.Time

	mu     sync.Mutex
	loaded bool
	copies map[string]*Copy
	jobs   map[string]context.CancelFunc
	places map[string]map[string]Place // person id -> item id -> place
}

var (
	validID  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	validSrc = regexp.MustCompile(`^(/[A-Za-z0-9_-][A-Za-z0-9_.-]*)+\.m3u8$`)
	// keptFile is a file of a copy as Serve hands it out: a segment, or the playlist's init.
	keptFile = regexp.MustCompile(`^(s[0-9]{1,6}\.[a-z0-9]{1,5}|init\.[a-z0-9]{1,5})$`)
)

const (
	copyFile   = "copy.json"
	listFile   = "index.m3u8"
	posterFile = "poster"
	keptDir    = "kept" // where a copy's files are served, beside its stream
)

func (s *Shelf) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// load reads what is kept once. A copy that was on its way when Boldly stopped is cut short.
func (s *Shelf) load() {
	if s.loaded {
		return
	}
	s.loaded, s.copies, s.jobs, s.places = true, map[string]*Copy{}, map[string]context.CancelFunc{}, map[string]map[string]Place{}
	if s.Dir == "" {
		return
	}
	dirs, _ := os.ReadDir(s.Dir)
	for _, d := range dirs {
		if !d.IsDir() || !validID.MatchString(d.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, d.Name(), copyFile))
		if err != nil {
			continue
		}
		var c Copy
		if json.Unmarshal(b, &c) != nil || c.ID != d.Name() {
			continue
		}
		if c.State == Fetching {
			c.State, c.Error = Failed, "Boldly stopped while it was downloading"
		}
		s.copies[c.ID] = &c
	}
	if b, err := os.ReadFile(filepath.Join(s.Dir, "places.json")); err == nil {
		json.Unmarshal(b, &s.places)
	}
}

// Copy is how far the copy of id has got.
func (s *Shelf) Copy(id string) Copy {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if c, ok := s.copies[id]; ok {
		return *c
	}
	return Copy{Item: Item{ID: id}}
}

// Copies are the copies here, newest first.
func (s *Shelf) Copies() []Copy {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	out := make([]Copy, 0, len(s.copies))
	for _, c := range s.copies {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b Copy) int { return b.At.Compare(a.At) })
	return out
}

// Keep starts fetching a copy of it, as the person ctx carries, and returns at once. A copy
// already here, or on its way, is left as it is; one cut short carries on.
func (s *Shelf) Keep(ctx context.Context, it Item) error {
	if !validID.MatchString(it.ID) {
		return fmt.Errorf("downloads: bad id %q", it.ID)
	}
	if !validSrc.MatchString(it.Src) || strings.Contains(it.Src, "/../") || strings.Contains(it.Src, "/./") {
		return fmt.Errorf("downloads: %q is not a stream here", it.Src)
	}
	if s.Dir == "" || s.Fetch == nil {
		return errors.New("downloads: there's nowhere here to keep copies")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	c, ok := s.copies[it.ID]
	if ok && (c.State == Kept || c.State == Fetching) {
		return nil
	}
	if !ok {
		c = &Copy{At: s.now().UTC()}
		s.copies[it.ID] = c
	}
	c.Item, c.State, c.Error = it, Fetching, ""
	if err := os.MkdirAll(filepath.Join(s.Dir, it.ID), 0o700); err != nil {
		c.State, c.Error = Failed, err.Error()
		return err
	}
	s.saveCopy(c)
	job, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.jobs[it.ID] = cancel
	go s.fetch(job, it)
	return nil
}

// Remove deletes the copy of id, stopping it first if it is on its way.
func (s *Shelf) Remove(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("downloads: bad id %q", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if cancel, ok := s.jobs[id]; ok {
		cancel()
		delete(s.jobs, id)
	}
	delete(s.copies, id)
	if s.Dir == "" {
		return nil
	}
	return os.RemoveAll(filepath.Join(s.Dir, id))
}

// update changes the copy of id under the lock and saves it, unless it was removed meanwhile.
func (s *Shelf) update(id string, f func(c *Copy)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.copies[id]
	if !ok {
		return
	}
	f(c)
	s.saveCopy(c)
}

func (s *Shelf) saveCopy(c *Copy) {
	b, _ := json.Marshal(c)
	writeFile(filepath.Join(s.Dir, c.ID, copyFile), b)
}

func writeFile(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// fetch fetches the copy: the master playlist (in the smaller copy), its first variant, every
// segment not here yet, then the poster; and says how far it got.
func (s *Shelf) fetch(ctx context.Context, it Item) {
	err := s.fetchAll(ctx, it)
	s.mu.Lock()
	delete(s.jobs, it.ID)
	s.mu.Unlock()
	if ctx.Err() != nil {
		return // removed
	}
	s.update(it.ID, func(c *Copy) {
		if err != nil {
			c.State, c.Error = Failed, err.Error()
			return
		}
		c.State, c.Error = Kept, ""
	})
}

func (s *Shelf) fetchAll(ctx context.Context, it Item) error {
	dir := filepath.Join(s.Dir, it.ID)
	q := url.Values{"keep": {"1"}, "ps": {session()}}
	master, err := s.get(ctx, it.Src+"?"+q.Encode())
	if err != nil {
		return err
	}
	variant := ""
	for _, line := range lines(master) {
		if line != "" && !strings.HasPrefix(line, "#") {
			variant = resolve(it.Src, line)
			break
		}
	}
	list := master
	if variant != "" {
		if list, err = s.get(ctx, variant); err != nil {
			return err
		}
	} else {
		variant = it.Src
	}
	local, uris := localList(list)
	if len(uris) == 0 {
		return errors.New("the stream lists nothing to fetch")
	}
	total := 0
	for _, u := range uris {
		if !strings.HasPrefix(u.name, "init.") {
			total++
		}
	}
	s.update(it.ID, func(c *Copy) { c.Total = total })
	done, bytes := 0, int64(0)
	for _, u := range uris {
		p := filepath.Join(dir, u.name)
		if fi, err := os.Stat(p); err == nil {
			bytes += fi.Size()
		} else {
			n, err := s.save(ctx, resolve(variant, u.uri), p)
			if err != nil {
				return err
			}
			bytes += n
		}
		if !strings.HasPrefix(u.name, "init.") {
			done++
		}
		s.update(it.ID, func(c *Copy) { c.Done, c.Bytes = done, bytes })
	}
	if err := writeFile(filepath.Join(dir, listFile), local); err != nil {
		return err
	}
	if it.Image != "" && strings.HasPrefix(it.Image, "/") {
		s.save(ctx, it.Image, filepath.Join(dir, posterFile)) // a copy plays without its poster
	}
	return nil
}

// get is a whole small answer of Fetch, such as a playlist.
func (s *Shelf) get(ctx context.Context, p string) ([]byte, error) {
	var buf bytes.Buffer
	if err := s.ask(ctx, p, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// save writes the answer of Fetch for p to file, whole or not at all.
func (s *Shelf) save(ctx context.Context, p, file string) (int64, error) {
	f, err := os.CreateTemp(filepath.Dir(file), ".part-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(f.Name())
	cw := &counter{w: f}
	err = s.ask(ctx, p, cw)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	return cw.n, os.Rename(f.Name(), file)
}

// ask has Fetch answer p into w, as the person ctx carries.
func (s *Shelf) ask(ctx context.Context, p string, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, p, nil)
	if err != nil {
		return err
	}
	rw := &writer{w: w, h: http.Header{}}
	s.Fetch.ServeHTTP(rw, r)
	if rw.err != nil {
		return rw.err
	}
	if rw.code != 0 && rw.code != http.StatusOK {
		return fmt.Errorf("%s: %s", http.StatusText(rw.code), strings.TrimSpace(rw.msg.String()))
	}
	return nil
}

// writer is a ResponseWriter that streams a good answer into w and keeps the start of a bad one.
type writer struct {
	w    io.Writer
	h    http.Header
	code int
	msg  bytes.Buffer
	err  error
}

func (w *writer) Header() http.Header { return w.h }
func (w *writer) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
}
func (w *writer) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	if w.code != http.StatusOK {
		if w.msg.Len() < 300 {
			w.msg.Write(b)
		}
		return len(b), nil
	}
	if w.err != nil {
		return 0, w.err
	}
	n, err := w.w.Write(b)
	w.err = err
	return n, err
}

type counter struct {
	w io.Writer
	n int64
}

func (c *counter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n += int64(n)
	return n, err
}

// part is one file a playlist names: where it is, and its name here.
type part struct{ uri, name string }

var mapURI = regexp.MustCompile(`URI="([^"]+)"`)

// localList is a media playlist with every file it names renamed to the copy's own (s0.ts,
// s1.ts; init.mp4), and those files.
func localList(list []byte) ([]byte, []part) {
	var out bytes.Buffer
	var parts []part
	for _, line := range lines(list) {
		switch {
		case strings.HasPrefix(line, "#EXT-X-MAP:"):
			if m := mapURI.FindStringSubmatch(line); m != nil {
				name := "init" + ext(m[1], ".mp4")
				parts = append(parts, part{m[1], name})
				line = strings.Replace(line, m[0], `URI="`+keptDir+"/"+name+`"`, 1)
			}
		case line != "" && !strings.HasPrefix(line, "#"):
			name := "s" + strconv.Itoa(len(parts)) + ext(line, ".ts")
			parts = append(parts, part{line, name})
			line = keptDir + "/" + name
		}
		out.WriteString(line + "\n")
	}
	return out.Bytes(), parts
}

// ext is the extension of a playlist URI's path, if it is a plain one, else def.
func ext(uri, def string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return def
	}
	e := path.Ext(u.Path)
	if !regexp.MustCompile(`^\.[a-z0-9]{1,5}$`).MatchString(e) {
		return def
	}
	return e
}

func lines(b []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		out = append(out, strings.TrimSpace(sc.Text()))
	}
	return out
}

// resolve is ref, as a playlist at base names it, as a path on this Boldly.
func resolve(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil || r.Scheme != "" || r.Host != "" {
		return ""
	}
	return b.ResolveReference(r).RequestURI()
}

func session() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Serve answers the streams of whole copies from the device, and their posters; everything
// else goes on to next.
func (s *Shelf) Serve(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, file, ok := s.served(r.URL.Path); ok {
			dir := filepath.Join(s.Dir, c.ID)
			switch file {
			case listFile:
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			case posterFile:
				w.Header().Set("Content-Type", "image/jpeg")
			}
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, filepath.Join(dir, file))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// served is the copy and its file that p names, when that copy is whole: its stream is its
// playlist, kept/<file> beside it a segment, its picture the poster.
func (s *Shelf) served(p string) (Copy, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	for _, c := range s.copies {
		if c.State != Kept {
			continue
		}
		if p == c.Src {
			return *c, listFile, true
		}
		if file, ok := strings.CutPrefix(p, path.Dir(c.Src)+"/"+keptDir+"/"); ok && keptFile.MatchString(file) {
			return *c, file, true
		}
		if img, _, _ := strings.Cut(c.Image, "?"); img != "" && p == img {
			if _, err := os.Stat(filepath.Join(s.Dir, c.ID, posterFile)); err == nil {
				return *c, posterFile, true
			}
		}
	}
	return Copy{}, "", false
}

// who is the person ctx carries, or the one owner of a Boldly with no household.
func who(ctx context.Context) string {
	if p, ok := person.From(ctx); ok {
		return p.ID
	}
	return person.Owner.ID
}

// Hold keeps where the person ctx carries got to in id, for a report its source couldn't
// take. The latest place stands.
func (s *Shelf) Hold(ctx context.Context, id string, at int, ev view.PlayEvent) {
	if !validID.MatchString(id) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	p := who(ctx)
	if s.places[p] == nil {
		s.places[p] = map[string]Place{}
	}
	s.places[p][id] = Place{At: at, Event: ev, When: s.now().UTC()}
	s.savePlaces()
}

// Place is where the person ctx carries got to in id while its source couldn't hear, if
// that hasn't been sent yet.
func (s *Shelf) Place(ctx context.Context, id string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	pl, ok := s.places[who(ctx)][id]
	return pl.At, ok
}

func (s *Shelf) savePlaces() {
	if s.Dir == "" {
		return
	}
	os.MkdirAll(s.Dir, 0o700)
	b, _ := json.Marshal(s.places)
	writeFile(filepath.Join(s.Dir, "places.json"), b)
}

// Caller calls a verb, as the person ctx carries.
type Caller func(ctx context.Context, verb string, params map[string]any) (any, error)

// Flush sends every held place to the media source, as its person (as gives their context
// by id; one it doesn't know is skipped): a play from there that stops there, so the source keeps it the way it keeps any
// other screen's, watched when it is near the end. A place the person has gone past
// elsewhere since is dropped; one the source can't take yet stays.
func (s *Shelf) Flush(ctx context.Context, as func(id string) (context.Context, bool), call Caller) {
	s.mu.Lock()
	s.load()
	type held struct {
		who, id string
		pl      Place
	}
	var todo []held
	for p, items := range s.places {
		for id, pl := range items {
			todo = append(todo, held{p, id, pl})
		}
	}
	s.mu.Unlock()
	away := map[string]bool{}
	for _, h := range todo {
		if away[h.who] || ctx.Err() != nil {
			continue
		}
		pctx, ok := as(h.who)
		if !ok {
			continue // no longer of the household here: kept, in case they come back
		}
		res, err := call(pctx, view.GetVerb, map[string]any{"id": h.id})
		if errors.Is(err, plugin.ErrUnavailable) {
			away[h.who] = true
			continue
		}
		send := err == nil && !playedSince(res, h.pl.When)
		if send {
			ps := session()
			for _, ev := range []view.PlayEvent{view.PlayStart, view.PlayStop} {
				if _, err = call(pctx, view.ProgressVerb, map[string]any{"id": h.id, "event": string(ev), "at": h.pl.At, "session": ps}); err != nil {
					break
				}
			}
			if errors.Is(err, plugin.ErrUnavailable) {
				away[h.who] = true
				continue
			}
		}
		s.mu.Lock()
		if cur, ok := s.places[h.who][h.id]; ok && cur == h.pl {
			delete(s.places[h.who], h.id)
			if len(s.places[h.who]) == 0 {
				delete(s.places, h.who)
			}
			s.savePlaces()
		}
		s.mu.Unlock()
	}
}

// playedSince reports whether a media.get answer says it was played after when.
func playedSince(res any, when time.Time) bool {
	m, _ := res.(map[string]any)
	item, _ := m["mediaItem"].(map[string]any)
	s, _ := item["lastPlayed"].(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	return err == nil && t.After(when)
}
