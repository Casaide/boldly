package adapter

import (
	"context"
	"strings"
	"testing"

	"github.com/casaide/boldly/plugin"

	"github.com/casaide/subroutine/routine"
)

// The catalog is the slow part of a start (CUE), so with every plugin's manifest good it is
// built once, not once more per plugin; a bad one is still found and left out.
func TestHostBuildsTheCatalogOnceWhenAllIsWell(t *testing.T) {
	builds := 0
	was := newCatalog
	newCatalog = func(f routine.Facts, ms ...[]byte) (*routine.Catalog, error) { builds++; return was(f, ms...) }
	defer func() { newCatalog = was }()
	good := func(name string) plugin.Func {
		return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
			return []byte(`{"name":"` + name + `","version":"1.0.0","verbs":{"` + name + `.ping":{"params":{},"tier":"read"}}}`), nil
		}
	}
	funcs := map[string]plugin.Func{}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		funcs[n] = good(n)
	}
	h, err := New(context.Background(), &plugin.Runner{Funcs: funcs})
	if err != nil || len(h.Problems) > 0 || builds != 1 {
		t.Fatalf("good: %d builds, problems %v, %v", builds, h.Problems, err)
	}
	funcs["bad"] = func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		return []byte(`{"name":"bad","version":"1.0.0","verbs":{"bad.ping":{"params":{},"tier":"sometimes"}}}`), nil
	}
	h, err = New(context.Background(), &plugin.Runner{Funcs: funcs})
	if err != nil || len(h.Problems) != 1 || !strings.Contains(h.Problems[0], "plugin bad left out") {
		t.Fatalf("bad: problems %v, %v", h.Problems, err)
	}
	if _, ok := h.Catalog().Owner("e.ping"); !ok {
		t.Error("the good plugins went with the bad one")
	}
}
