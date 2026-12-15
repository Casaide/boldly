package adapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/std"

	"github.com/casaide/boldly/caller"
	"github.com/casaide/boldly/demo"
	"github.com/casaide/boldly/plugin"
)

// calendar is a plugin that is only an executable and its CUE manifest: a domain with no Go
// anywhere, to show one plugs in beside the in-process ones with no change to the host.
const calendar = `#!/bin/sh
if [ "$1" = manifest ]; then cat <<'END'
name:    "calendar"
version: "0.1.0"
entities: {
	event: {label: "title", sub: "${when} · ${where}", value: "when"}
	person: {label: "name", value: "status", state: "${status|is:free|if:ok:off}"}
}
verbs: {
	"event.list": {title: "Events", tier: "read", result: "event", shape: "list", items: "events", params: search?: string}
	"person.list": {title: "People", tier: "read", result: "person", shape: "list", items: "people", params: {}}
	"event.invite": {
		title: "Invite", tier: "act", item: "id"
		params: {id: string & !="", who: string & !=""}
		pick: who: {from: "person.list", name: "Person", live: "status", liveIs: "free"}
	}
}
END
exit 0; fi
job=$(cat)
case "$job" in
  *'"search":"lun'*'"event.list"'*) echo '{"events":[{"id":"e1","title":"Lunch with Ann","when":"12:30","where":"Café"}]}' ;;
  *'"event.list"'*) echo '{"events":[{"id":"e1","title":"Lunch with Ann","when":"12:30","where":"Café"},{"id":"e2","title":"Dentist","when":"15:00","where":"Town"}]}' ;;
  *'"person.list"'*) echo '{"people":[{"id":"ann","name":"Ann","status":"free"},{"id":"bob","name":"Bob","status":"busy"}]}' ;;
  *'"event.invite"'*) printf '{"done":%s}' "$job" ;;
  *) echo "unknown job" >&2; exit 1 ;;
esac
`

// host is the demo's plugins and the standard parts in process, and the calendar as an
// executable in a plugins folder.
func host(t *testing.T) (*Host, *demo.Demo) {
	t.Helper()
	h, d, _ := build(t)
	return h, d
}

// build is host, with the plugins folder.
func build(t *testing.T) (*Host, *demo.Demo, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "calendar"), []byte(calendar), 0o755); err != nil {
		t.Fatal(err)
	}
	d := demo.New()
	runner := &plugin.Runner{Dir: dir, Funcs: d.Plugins()}
	for name, fn := range std.Plugins() {
		runner.Funcs[name] = fn
	}
	h, err := New(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	return h, d, dir
}

// In-process plugins and executables share one catalog, and Call runs any verb by its name.
func TestHostCalls(t *testing.T) {
	h, _ := host(t)
	ctx := context.Background()
	verbs := strings.Join(h.Catalog().Verbs(), " ")
	for _, v := range []string{"media.list", "task.list", "event.list", "event.invite", "list.count"} {
		if !strings.Contains(verbs, v) {
			t.Fatalf("no %s in %s", v, verbs)
		}
	}
	out, err := h.Call(ctx, "event.list", map[string]any{"search": "lun"})
	if err != nil {
		t.Fatal(err)
	}
	if ev, _ := out.(map[string]any)["events"].([]any); len(ev) != 1 {
		t.Fatalf("executable call: %v", out)
	}
	out, err = h.Call(ctx, "media.list", map[string]any{"type": "movie", "limit": 3})
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := out.(map[string]any)["media"].([]any); len(m) != 3 {
		t.Fatalf("in-process call: %v", out)
	}
	// Params are checked against the catalog before anything runs.
	if _, err := h.Call(ctx, "media.list", map[string]any{"type": "poster"}); err == nil {
		t.Error("bad param value reached the plugin")
	}
	if _, err := h.Call(ctx, "nobody.list", nil); err == nil {
		t.Error("unknown verb ran")
	}
}

// Refresh reads every pick source, so a pick offers its live entries and refuses the rest.
func TestHostPicks(t *testing.T) {
	h, _ := host(t)
	ctx := context.Background()
	if err := h.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	s, err := h.Catalog().Slot("event.invite", "who")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Options) != 2 || s.Options[0] != (routine.Choice{Value: "ann", Label: "Ann", Live: true}) || s.Options[1].Live {
		t.Fatalf("who %+v", s)
	}
	if _, err := h.Call(ctx, "event.invite", map[string]any{"id": "e1", "who": "bob"}); err == nil {
		t.Error("invited someone busy")
	}
	if _, err := h.Call(ctx, "event.invite", map[string]any{"id": "e1", "who": "ann"}); err != nil {
		t.Error(err)
	}
	if s, _ := h.Catalog().Slot("media.play", "device"); len(s.Options) != 2 || !s.Options[0].Live || s.Options[1].Live {
		t.Errorf("devices for media.play: %+v", s.Options)
	}
}

// Sources counts the plugins that are sources (not the standard parts), and how many answer.
func TestSources(t *testing.T) {
	h, d := host(t)
	ok, all := h.Sources(context.Background())
	if all == 0 || ok != all {
		t.Fatalf("sources = %d/%d", ok, all)
	}
	// Between counts, a source's calls say whether it answers.
	d.SetAway(demo.Films, "the library is asleep")
	h.Call(context.Background(), "media.latest", nil)
	if ok2, all2 := h.Sources(context.Background()); all2 != all || ok2 != all-1 {
		t.Errorf("with films away: %d/%d", ok2, all2)
	}
}

// A verb's manifest role goes to the host's Allow, whoever builds the call.
func TestRoles(t *testing.T) {
	h, _ := host(t)
	h.Allow = func(ctx context.Context, role string) bool {
		c, ok := caller.From(ctx)
		return !ok || role == "" || c.Role == "admin"
	}
	member := caller.With(context.Background(), caller.Caller{ID: "tv", Role: "member"})
	if _, err := h.Call(member, "media.scan", nil); !errors.Is(err, ErrForbidden) {
		t.Errorf("member scan = %v", err)
	}
	if _, err := h.Call(member, "media.latest", nil); err != nil {
		t.Errorf("member latest = %v", err)
	}
	admin := caller.With(context.Background(), caller.Caller{ID: "d", Role: "admin"})
	if !h.Allowed(admin, "media.scan") || h.Allowed(member, "volume.list") || !h.Allowed(context.Background(), "volume.list") {
		t.Error("Allowed")
	}
}
