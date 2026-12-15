package notice

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/person"
)

func call(t *testing.T, b *Board, ctx context.Context, verb string, params any) map[string]any {
	t.Helper()
	in, _ := json.Marshal(map[string]any{"verb": verb, "params": params})
	out, err := b.Plugin()(ctx, in)
	if err != nil {
		t.Fatalf("%s: %v", verb, err)
	}
	var v map[string]any
	json.Unmarshal(out, &v)
	return v
}

// What a routine tells lands on the board of the person it ran for, newest first, and
// stays until cleared, across a restart.
func TestTellListClear(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 12, 16, 0, 0, 0, time.UTC)
	b := &Board{Dir: dir, Now: func() time.Time { return now }}
	ana := person.With(context.Background(), person.Person{ID: "ana"})
	mum := person.With(context.Background(), person.Person{ID: "mum"})
	call(t, b, ana, "notice.tell", map[string]any{"title": "Disks over 90 % full", "text": "Films"})
	now = now.Add(time.Minute)
	call(t, b, ana, "notice.tell", map[string]any{"title": "Services stopped", "text": "silverbullet"})
	if got := call(t, b, mum, "notice.list", map[string]any{})["notices"].([]any); len(got) != 0 {
		t.Errorf("mum sees ana's: %v", got)
	}
	got := call(t, &Board{Dir: dir}, ana, "notice.list", map[string]any{})["notices"].([]any)
	if len(got) != 2 || got[0].(map[string]any)["title"] != "Services stopped" {
		t.Fatalf("list: %v", got)
	}
	id := got[1].(map[string]any)["id"]
	call(t, b, ana, "notice.clear", map[string]any{"id": id})
	if got := call(t, b, ana, "notice.list", map[string]any{})["notices"].([]any); len(got) != 1 {
		t.Errorf("after clear: %v", got)
	}
}

// The board keeps a person's newest notices only.
func TestBoardBounded(t *testing.T) {
	b := &Board{}
	ctx := context.Background()
	for i := 0; i < max+10; i++ {
		call(t, b, ctx, "notice.tell", map[string]any{"title": "x"})
	}
	if got := call(t, b, ctx, "notice.list", map[string]any{})["notices"].([]any); len(got) != max {
		t.Errorf("kept %d", len(got))
	}
}

// Told also goes to whatever else can tell the person, such as the phone.
func TestAlso(t *testing.T) {
	var told []string
	b := &Board{Also: func(ctx context.Context, title, text string) { told = append(told, title+"/"+text) }}
	call(t, b, context.Background(), "notice.tell", map[string]any{"title": "a", "text": "b"})
	if len(told) != 1 || told[0] != "a/b" {
		t.Errorf("also: %q", told)
	}
}

// The board's manifest loads into a catalog.
func TestManifestLoads(t *testing.T) {
	if _, err := routine.NewCatalog(routine.Facts{}, manifest); err != nil {
		t.Fatal(err)
	}
}
