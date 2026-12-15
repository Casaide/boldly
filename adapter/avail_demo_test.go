package adapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/casaide/boldly/demo"
	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/plugin"
)

var films = map[string]any{"type": "movie", "limit": 3}

// A source that goes away is unavailable: its verbs answer at once, saying since when, and a
// read answers with what the source last said and when. Nothing waits on a dead host.
func TestUnavailableAnswersAtOnce(t *testing.T) {
	h, d, _ := build(t)
	ctx := context.Background()
	if _, err := h.Call(ctx, "media.list", films); err != nil {
		t.Fatal(err)
	}
	d.SetAway(demo.Films, "the library is asleep")
	_, err := h.Call(ctx, "media.list", films)
	var un *Unavailable
	if !errors.As(err, &un) || !errors.Is(err, plugin.ErrUnavailable) {
		t.Fatalf("an away source: %v", err)
	}
	if un.Source != "Films" || un.Since.IsZero() || un.Last == nil || un.LastAt.IsZero() {
		t.Errorf("unavailable says %+v", un)
	}
	tried := d.Calls("media.list")
	start := time.Now()
	for range 5 {
		if _, err := h.Call(ctx, "media.list", map[string]any{"type": "series"}); !errors.Is(err, plugin.ErrUnavailable) {
			t.Fatalf("while away: %v", err)
		}
	}
	if d.Calls("media.list") != tried {
		t.Errorf("calls went on to a source known to be away: %d more", d.Calls("media.list")-tried)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Errorf("answering while away took %s", time.Since(start))
	}
	// Another source is not touched by it.
	if _, err := h.Call(ctx, "event.list", nil); err != nil {
		t.Errorf("the calendar, while films are away: %v", err)
	}
	if a := h.Availability("Films"); a.Up || a.Reason == "" {
		t.Errorf("films' availability: %+v", a)
	}
	// It comes back by itself: the check finds it again.
	d.SetAway(demo.Films, "")
	h.Check(ctx)
	if _, err := h.Call(ctx, "media.list", films); err != nil {
		t.Errorf("after it came back: %v", err)
	}
	if a := h.Availability("Films"); !a.Up {
		t.Errorf("films after the check: %+v", a)
	}
}

// An executable says it can't reach what it wraps by exiting 75 (EX_TEMPFAIL): that is
// unavailable too, not a broken plugin.
func TestPluginSaysUnavailable(t *testing.T) {
	h, _, dir := build(t)
	ctx := context.Background()
	if _, err := h.Call(ctx, "event.list", nil); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "calendar")
	os.WriteFile(p, []byte(strings.Replace(calendar, "job=$(cat)", "echo 'calendar: no route to host' >&2; exit 75", 1)), 0o755)
	_, err := h.Call(ctx, "event.list", nil)
	var un *Unavailable
	if !errors.As(err, &un) || un.Last == nil {
		t.Fatalf("exit 75: %v", err)
	}
	if un.Reason != "calendar: no route to host" {
		t.Errorf("reason %q", un.Reason)
	}
}

// An act is never answered from memory: while its source is away it is refused, at once.
func TestUnavailableActRefused(t *testing.T) {
	h, d, _ := build(t)
	ctx := context.Background()
	d.SetAway(demo.Films, "the library is asleep")
	h.Check(ctx)
	_, err := h.Call(ctx, "media.scan", nil)
	var un *Unavailable
	if !errors.As(err, &un) || un.Last != nil {
		t.Fatalf("an act while away: %v", err)
	}
	if n := d.Calls("media.scan"); n != 0 {
		t.Errorf("the act went to the source: %d calls", n)
	}
}

// A plugin may name a cheap "check" verb: Check calls it, so a source that went away is known
// before anyone asks it for anything, and known to be back once it answers again.
func TestCheckVerb(t *testing.T) {
	dir := t.TempDir()
	flag := filepath.Join(dir, "down")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = manifest ]; then echo '{\"name\":\"nas\",\"version\":\"1.0.0\",\"verbs\":{\"check\":{\"params\":{},\"tier\":\"read\"}}}'; exit 0; fi\n" +
		"cat >/dev/null\n[ -e " + flag + " ] && { echo 'nas: asleep' >&2; exit 75; }\necho '{}'\n"
	if err := os.WriteFile(filepath.Join(dir, "nas"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h, err := New(context.Background(), &plugin.Runner{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	h.Check(ctx)
	if a := h.Availability(h.Source("nas.check")); !a.Up || a.Checked.IsZero() {
		t.Fatalf("answering check: %+v", a)
	}
	os.WriteFile(flag, nil, 0o644)
	h.Check(ctx)
	if a := h.Availability(h.Source("nas.check")); a.Up || a.Reason != "nas: asleep" {
		t.Fatalf("check exits 75: %+v", a)
	}
}

// The last answers outlive Boldly: kept in a folder, a Boldly started again (a phone app the
// system killed) answers with them while the source is away.
func TestLastAnswersSurviveRestart(t *testing.T) {
	state := t.TempDir()
	h, _, _ := build(t)
	if err := h.KeepIn(state); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := h.Call(ctx, "media.list", films); err != nil {
		t.Fatal(err)
	}
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}
	again, d, _ := build(t)
	if err := again.KeepIn(state); err != nil {
		t.Fatal(err)
	}
	d.SetAway(demo.Films, "the library is asleep")
	_, err := again.Call(ctx, "media.list", films)
	var un *Unavailable
	if !errors.As(err, &un) || un.Last == nil || un.LastAt.IsZero() {
		t.Fatalf("after a restart: %v", err)
	}
}

// What a source said to one person is theirs: someone else asking while it is away doesn't
// get it.
func TestLastAnswersArePerPerson(t *testing.T) {
	h, d, _ := build(t)
	ana := person.With(context.Background(), person.Person{ID: "ana", Name: "Ana", Role: person.Admin})
	sam := person.With(context.Background(), person.Person{ID: "sam", Name: "Sam", Role: person.Admin})
	if _, err := h.Call(ana, "media.list", films); err != nil {
		t.Fatal(err)
	}
	d.SetAway(demo.Films, "the library is asleep")
	_, err := h.Call(sam, "media.list", films)
	var un *Unavailable
	if !errors.As(err, &un) || un.Last != nil {
		t.Fatalf("Sam got Ana's answer: %v", err)
	}
}

// A call its asker gave up on (a press superseded, a page closed) says nothing about the
// source: it stays available. (A notes source once showed as unavailable while it answered.)
func TestGivingUpIsNotUnavailable(t *testing.T) {
	h, _, _ := build(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.Call(ctx, "event.list", nil); err == nil {
		t.Fatal("a cancelled call answered")
	}
	if a := h.Availability("Calendar"); !a.Up {
		t.Errorf("a cancelled call made the calendar unavailable: %+v", a)
	}
	if _, err := h.Call(context.Background(), "event.list", nil); err != nil {
		t.Errorf("the next call: %v", err)
	}
	// Nor does a page whose time ran out on another source's slow read first.
	late, cancel2 := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel2()
	h.Call(late, "event.list", map[string]any{"search": "dent"})
	if a := h.Availability("Calendar"); !a.Up {
		t.Errorf("a page out of time made the calendar unavailable: %+v", a)
	}
}

// What a read last answered can be had at once, without asking its source.
func TestKept(t *testing.T) {
	h, d, _ := build(t)
	ctx := context.Background()
	if _, _, ok := h.Kept(ctx, "media.list", films); ok {
		t.Fatal("kept before any read")
	}
	if _, err := h.Call(ctx, "media.list", films); err != nil {
		t.Fatal(err)
	}
	d.SetAway(demo.Films, "the library is asleep")
	n := d.Calls("media.list")
	v, at, ok := h.Kept(ctx, "media.list", films)
	if !ok || v == nil || at.IsZero() {
		t.Errorf("kept = %v %v %v", v, at, ok)
	}
	if d.Calls("media.list") != n {
		t.Error("Kept asked the source")
	}
}
