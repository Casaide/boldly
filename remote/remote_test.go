package remote_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"
	"github.com/casaide/boldly/remote"
)

// fn is a small in-process plugin: its manifest, and answer for each job.
func fn(manifest string, answer func(verb string, params map[string]any) (any, error)) plugin.Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return []byte(manifest), nil
		}
		var j struct {
			Verb   string
			Params map[string]any
			Person map[string]any
		}
		if err := json.Unmarshal(stdin, &j); err != nil {
			return nil, err
		}
		if j.Person != nil {
			return nil, fmt.Errorf("a person came through: %v", j.Person)
		}
		v, err := answer(j.Verb, j.Params)
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
}

// house lends films and a vault only the owner opens; its notes are away.
func house(t *testing.T) *adapter.Host {
	t.Helper()
	h, err := adapter.New(context.Background(), &plugin.Runner{Funcs: map[string]plugin.Func{
		"films": fn(`{"name":"films","version":"1.0.0","group":"media","verbs":{"film.list":{"params":{"q?":"string"},"tier":"read"}}}`,
			func(verb string, p map[string]any) (any, error) {
				return map[string]any{"films": []any{map[string]any{"name": "Brazil", "q": p["q"]}}}, nil
			}),
		"vault": fn(`{"name":"vault","version":"1.0.0","verbs":{"vault.open":{"params":{},"tier":"act","role":"owner"}}}`,
			func(string, map[string]any) (any, error) { return "open", nil }),
		"notes": fn(`{"name":"notes","version":"1.0.0","verbs":{"note.list":{"params":{},"tier":"read"}}}`,
			func(string, map[string]any) (any, error) { return nil, fmt.Errorf("%w: notes is asleep", plugin.ErrUnavailable) }),
	}})
	if err != nil {
		t.Fatal(err)
	}
	h.Allow = func(ctx context.Context, role string) bool { return role != "owner" }
	return h
}

// phone has a torch of its own, and borrows what the house lends.
func phone(t *testing.T, lent map[string]plugin.Func) *adapter.Host {
	t.Helper()
	funcs := map[string]plugin.Func{
		"torch": fn(`{"name":"torch","version":"1.0.0","verbs":{"torch.toggle":{"params":{},"tier":"act"}}}`,
			func(string, map[string]any) (any, error) { return map[string]any{"on": true}, nil }),
	}
	for n, f := range lent {
		funcs[n] = f
	}
	h, err := adapter.New(context.Background(), &plugin.Runner{Funcs: funcs})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Problems) > 0 {
		t.Fatalf("problems: %v", h.Problems)
	}
	return h
}

func TestTheHousesPluginsAreThePhonesToo(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(remote.Handler(house(t)))
	defer srv.Close()
	keep := filepath.Join(t.TempDir(), "house.json")
	lent, err := remote.Funcs(ctx, remote.From{URL: srv.URL, Keep: keep, Skip: func(n string) bool { return n == "torch" }})
	if err != nil {
		t.Fatal(err)
	}
	h := phone(t, lent)

	if got := h.Catalog().Group("film.list"); got != "media" {
		t.Errorf("film.list offered under %q, want the house's own group", got)
	}
	if _, err := h.Call(ctx, "torch.toggle", nil); err != nil {
		t.Errorf("own torch: %v", err)
	}
	res, err := h.Call(ctx, "film.list", map[string]any{"q": "b"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(res); string(b) != `{"films":[{"name":"Brazil","q":"b"}]}` {
		t.Errorf("film.list = %s", b)
	}
	// The house says who may: the phone can't open the vault by saying so.
	if _, err := h.Call(ctx, "vault.open", nil); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Errorf("vault opened from the phone: %v", err)
	}
	// Away at the house is away here.
	if _, err := h.Call(ctx, "note.list", nil); !errors.Is(err, plugin.ErrUnavailable) {
		t.Errorf("note.list: %v, want away", err)
	}

	// The house goes: its verbs are still known, and away.
	srv.Close()
	if _, err := remote.Funcs(ctx, remote.From{URL: srv.URL}); !errors.Is(err, plugin.ErrUnavailable) {
		t.Errorf("asking a house that's gone: %v", err)
	}
	if _, err := h.Call(ctx, "film.list", nil); !errors.Is(err, plugin.ErrUnavailable) {
		t.Errorf("film.list with the house gone: %v, want away", err)
	}
	again, err := remote.Funcs(ctx, remote.From{URL: srv.URL, Keep: keep})
	if !errors.Is(err, plugin.ErrUnavailable) || len(again) != 3 {
		t.Fatalf("next start with the house gone: %d plugins, %v", len(again), err)
	}
	h2 := phone(t, again)
	if _, ok := h2.Catalog().Verb("film.list"); !ok {
		t.Error("film.list unknown after a start without the house")
	}
	if _, err := h2.Call(ctx, "film.list", nil); !errors.Is(err, plugin.ErrUnavailable) {
		t.Errorf("film.list: %v, want away", err)
	}
}
