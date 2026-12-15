package shelf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/plugin"
	"github.com/casaide/boldly/view"
)

const (
	id  = "abc123ab"
	src = "/stream/jellyfin/abc123ab/master.m3u8"
)

// source is a stream the way Jellyfin's HLS looks through Boldly: a master playlist naming one
// variant, the variant listing its segments, and the segments. fail makes a segment fail
// once.
type source struct {
	mu      sync.Mutex
	asked   map[string]int
	fail    map[string]bool
	who     []string // the person each request came as
	masterQ string   // the master playlist's query, last asked
}

func newSource() *source { return &source{asked: map[string]int{}, fail: map[string]bool{}} }

func (s *source) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, _ := person.From(r.Context())
	s.who = append(s.who, p.ID)
	s.asked[r.URL.Path]++
	if s.fail[r.URL.Path] {
		delete(s.fail, r.URL.Path)
		http.Error(w, "jellyfin: dial tcp: connection refused", http.StatusBadGateway)
		return
	}
	switch strings.TrimPrefix(r.URL.Path, "/stream/jellyfin/"+id+"/") {
	case "master.m3u8":
		s.masterQ = r.URL.RawQuery
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=2000000\nmain.m3u8?DeviceId=boldly-keep&x=1\n")
	case "main.m3u8":
		if r.URL.Query().Get("x") != "1" {
			http.Error(w, "lost the query", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-TARGETDURATION:6\n#EXTINF:6.000000, nodesc\nhls1/main/0.ts?runtimeTicks=0\n#EXTINF:4.5, nodesc\nhls1/main/1.ts?runtimeTicks=60000000\n#EXT-X-ENDLIST\n")
	case "hls1/main/0.ts":
		fmt.Fprint(w, "segment zero")
	case "hls1/main/1.ts":
		fmt.Fprint(w, "segment one")
	case "poster.jpg":
		fmt.Fprint(w, "a poster")
	default:
		http.NotFound(w, r)
	}
}

func ana() context.Context { return person.With(context.Background(), person.Person{ID: "ana"}) }

// kept waits for the copy of id to finish, one way or the other.
func kept(t *testing.T, s *Shelf, id string) Copy {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c := s.Copy(id); c.State != Fetching {
			return c
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("copy of %s never finished: %+v", id, s.Copy(id))
	return Copy{}
}

func get(t *testing.T, h http.Handler, path string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// A film kept on the device is fetched whole through Boldly's own stream (as the person who
// kept it, in the smaller copy), and from then on it plays from the device: its playlist and
// segments, seeking included, and its poster, even with the source gone.
func TestKeepThenPlayWithNoConnection(t *testing.T) {
	up := newSource()
	s := &Shelf{Dir: t.TempDir(), Fetch: up}
	if c := s.Copy(id); c.State != None {
		t.Fatalf("before keeping: %+v", c)
	}
	if err := s.Keep(ana(), Item{ID: id, Src: src, Title: "Arrival", Image: "/stream/jellyfin/abc123ab/poster.jpg?tag=7"}); err != nil {
		t.Fatal(err)
	}
	c := kept(t, s, id)
	if c.State != Kept || c.Done != 2 || c.Total != 2 || c.Bytes != int64(len("segment zero")+len("segment one")) {
		t.Fatalf("after keeping: %+v", c)
	}
	if !strings.Contains(up.masterQ, "keep=1") {
		t.Errorf("not asked for the smaller copy: %q", up.masterQ)
	}
	for _, who := range up.who {
		if who != "ana" {
			t.Fatalf("fetched as %q, not as the person keeping it", who)
		}
	}

	gone := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "jellyfin: no route to host", http.StatusBadGateway)
	})
	h := s.Serve(gone)
	w := get(t, h, src+"?ps=feed1234&audio=2")
	if w.Code != http.StatusOK {
		t.Fatalf("playlist: %d %s", w.Code, w.Body)
	}
	pl := w.Body.String()
	if !strings.Contains(pl, "#EXT-X-ENDLIST") || !strings.Contains(pl, "\nkept/s0.ts\n") || !strings.Contains(pl, "\nkept/s1.ts\n") || strings.Contains(pl, "runtimeTicks") {
		t.Fatalf("playlist:\n%s", pl)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/vnd.apple.mpegurl" {
		t.Errorf("playlist type %q", ct)
	}
	if w := get(t, h, "/stream/jellyfin/abc123ab/kept/s1.ts"); w.Body.String() != "segment one" {
		t.Errorf("segment: %d %q", w.Code, w.Body)
	}
	if w := get(t, h, "/stream/jellyfin/abc123ab/kept/s0.ts", "Range", "bytes=8-"); w.Code != http.StatusPartialContent || w.Body.String() != "zero" {
		t.Errorf("seek: %d %q", w.Code, w.Body)
	}
	if w := get(t, h, "/stream/jellyfin/abc123ab/poster.jpg?tag=7"); w.Body.String() != "a poster" {
		t.Errorf("poster: %d %q", w.Code, w.Body)
	}
	for _, p := range []string{"/stream/jellyfin/abc123ab/kept/../copy.json", "/stream/jellyfin/abc123ab/kept/copy.json", "/stream/jellyfin/ffff0000/master.m3u8"} {
		if w := get(t, h, p); w.Code == http.StatusOK {
			t.Errorf("%s served: %q", p, w.Body)
		}
	}

	// Kept across a restart.
	again := &Shelf{Dir: s.Dir, Fetch: gone}
	if c := again.Copy(id); c.State != Kept || c.Title != "Arrival" {
		t.Fatalf("after restart: %+v", c)
	}
	if w := get(t, again.Serve(gone), src); w.Code != http.StatusOK {
		t.Errorf("after restart: %d", w.Code)
	}
}

// A copy cut short (the connection went) says how far it got, and keeping it again carries
// on from there: what it already has isn't fetched again.
func TestKeepCarriesOn(t *testing.T) {
	up := newSource()
	up.fail["/stream/jellyfin/abc123ab/hls1/main/1.ts"] = true
	s := &Shelf{Dir: t.TempDir(), Fetch: up}
	s.Keep(ana(), Item{ID: id, Src: src, Title: "Arrival"})
	c := kept(t, s, id)
	if c.State != Failed || c.Done != 1 || c.Total != 2 || c.Error == "" {
		t.Fatalf("cut short: %+v", c)
	}
	if w := get(t, s.Serve(http.NotFoundHandler()), src); w.Code == http.StatusOK {
		t.Errorf("half a copy played: %q", w.Body)
	}
	s.Keep(ana(), Item{ID: id, Src: src, Title: "Arrival"})
	if c := kept(t, s, id); c.State != Kept {
		t.Fatalf("carried on: %+v", c)
	}
	if n := up.asked["/stream/jellyfin/abc123ab/hls1/main/0.ts"]; n != 1 {
		t.Errorf("segment 0 fetched %d times", n)
	}
}

// Removing a copy deletes it; its stream goes to the source again.
func TestRemove(t *testing.T) {
	s := &Shelf{Dir: t.TempDir(), Fetch: newSource()}
	s.Keep(ana(), Item{ID: id, Src: src})
	kept(t, s, id)
	if err := s.Remove(id); err != nil {
		t.Fatal(err)
	}
	if c := s.Copy(id); c.State != None {
		t.Errorf("after remove: %+v", c)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, id)); !os.IsNotExist(err) {
		t.Errorf("files left: %v", err)
	}
	if w := get(t, s.Serve(http.NotFoundHandler()), src); w.Code != http.StatusNotFound {
		t.Errorf("still served here: %d", w.Code)
	}
}

// Only a plain id and a stream on this Boldly are kept.
func TestKeepChecks(t *testing.T) {
	s := &Shelf{Dir: t.TempDir(), Fetch: newSource()}
	for _, it := range []Item{
		{ID: "../x", Src: src},
		{ID: id, Src: "https://elsewhere/x.m3u8"},
		{ID: id, Src: "/stream/../../x.m3u8"},
		{ID: id, Src: "/stream/x.mp4"},
	} {
		if err := s.Keep(ana(), it); err == nil {
			t.Errorf("kept %+v", it)
		}
	}
}

// caller is the media source as the shelf sees it while it sends a held place: what it
// says of the item, and what it was told.
type caller struct {
	lastPlayed string
	away       bool
	told       []map[string]any
	who        []string
}

func (c *caller) call(ctx context.Context, verb string, params map[string]any) (any, error) {
	p, _ := person.From(ctx)
	c.who = append(c.who, p.ID)
	if c.away {
		return nil, fmt.Errorf("jellyfin: %w", plugin.ErrUnavailable)
	}
	switch verb {
	case "media.get":
		return map[string]any{"mediaItem": map[string]any{"id": params["id"], "lastPlayed": c.lastPlayed}}, nil
	case "media.progress":
		c.told = append(c.told, params)
		return map[string]any{}, nil
	}
	return nil, errors.New("no such verb")
}

func as(id string) (context.Context, bool) {
	return person.With(context.Background(), person.Person{ID: id}), true
}

// Where someone got to while the source couldn't hear is kept for them, shown as where
// they left off, and sent as them once the source answers, unless they've watched it
// somewhere else since. Each person's place is their own.
func TestPlaceHeldThenSent(t *testing.T) {
	now := time.Date(2026, 12, 13, 20, 0, 0, 0, time.UTC)
	s := &Shelf{Dir: t.TempDir(), Now: func() time.Time { return now }}
	s.Hold(ana(), id, 600, view.PlayProgress)
	s.Hold(ana(), id, 1260, view.PlayStop)
	if at, ok := s.Place(ana(), id); !ok || at != 1260 {
		t.Fatalf("place: %d %v", at, ok)
	}
	if _, ok := s.Place(person.With(context.Background(), person.Person{ID: "mum"}), id); ok {
		t.Error("mum has ana's place")
	}

	c := &caller{away: true}
	s.Flush(context.Background(), as, c.call)
	if at, ok := (&Shelf{Dir: s.Dir}).Place(ana(), id); !ok || at != 1260 {
		t.Fatalf("lost while away, or not kept across a restart: %d %v", at, ok)
	}

	c = &caller{lastPlayed: now.Add(-time.Hour).Format(time.RFC3339)}
	s.Flush(context.Background(), as, c.call)
	if len(c.told) != 2 || c.told[0]["event"] != "start" || c.told[1]["event"] != "stop" || c.told[1]["at"] != 1260 || c.told[1]["id"] != id ||
		c.told[0]["session"] == "" || c.told[0]["session"] != c.told[1]["session"] {
		t.Fatalf("told: %v", c.told)
	}
	for _, w := range c.who {
		if w != "ana" {
			t.Fatalf("sent as %q", w)
		}
	}
	if _, ok := s.Place(ana(), id); ok {
		t.Error("still held once sent")
	}

	// Watched further on the TV since: that place stands.
	s.Hold(ana(), id, 300, view.PlayProgress)
	c = &caller{lastPlayed: now.Add(time.Minute).Format(time.RFC3339Nano)}
	s.Flush(context.Background(), as, c.call)
	if len(c.told) != 0 {
		t.Errorf("overwrote a later place: %v", c.told)
	}
	if _, ok := s.Place(ana(), id); ok {
		t.Error("an outdated place still held")
	}
}

// The shelf is a plugin too, so a routine can keep, list and remove copies.
func TestPlugin(t *testing.T) {
	s := &Shelf{Dir: t.TempDir(), Fetch: newSource()}
	fn := s.Plugin()
	run := func(verb string, params any) map[string]any {
		t.Helper()
		in, _ := json.Marshal(map[string]any{"verb": verb, "params": params})
		out, err := fn(ana(), in)
		if err != nil {
			t.Fatalf("%s: %v", verb, err)
		}
		var v map[string]any
		json.Unmarshal(out, &v)
		return v
	}
	if m, _ := fn(context.Background(), nil, "manifest"); !strings.Contains(string(m), `"downloads.add"`) {
		t.Fatalf("manifest: %s", m)
	}
	run("downloads.add", map[string]any{"id": id, "src": src, "title": "Arrival", "image": "/stream/jellyfin/abc123ab/poster.jpg?tag=7"})
	kept(t, s, id)
	list := run("downloads.list", map[string]any{})["media"].([]any)
	if len(list) != 1 {
		t.Fatalf("list: %v", list)
	}
	m := list[0].(map[string]any)
	if m["id"] != id || m["title"] != "Arrival" || m["image"] != "/stream/jellyfin/abc123ab/poster.jpg?tag=7" || m["collection"] != "Downloaded" {
		t.Errorf("listed: %v", m)
	}
	run("downloads.remove", map[string]any{"id": id})
	if got := run("downloads.list", map[string]any{})["media"].([]any); len(got) != 0 {
		t.Errorf("after remove: %v", got)
	}
}
