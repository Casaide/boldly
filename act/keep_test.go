package act

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"
	"github.com/casaide/subroutine/std"
)

// A press doesn't wait on a slow read: the row shows it reading ("…"), nothing is said
// wrong of it, the read goes on, and the next press shows what it gave, reading it once.
func TestComposeKeepsSlowReads(t *testing.T) {
	var asked atomic.Int32
	fs := std.Plugins()
	num := fs["num"]
	fs["num"] = func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return num(ctx, stdin, args...)
		}
		asked.Add(1)
		select {
		case <-time.After(300 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return num(ctx, stdin, args...)
	}
	host, err := adapter.New(context.Background(), &plugin.Runner{Funcs: fs})
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Host: host, Keep: time.Minute}
	at := At{Draft: `{"s":[{"call":"num.add","with":{"a":1,"b":2}}]}`}

	quick, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	c := e.Compose(quick, at)
	if !c.Reading || len(c.Problems) > 0 || len(c.Steps) > 0 {
		t.Fatalf("while reading: reading %v problems %+v steps %+v", c.Reading, c.Problems, c.Steps)
	}
	live := ""
	for _, p := range c.Parts {
		if p.Kind == "name" {
			live = p.Live
		}
	}
	if live != "…" {
		t.Errorf("live while reading: %q", live)
	}

	c = e.Compose(context.Background(), at)
	if c.Reading || len(c.Steps) != 1 || c.Steps[0].Error != "" {
		t.Fatalf("after: reading %v steps %+v problems %+v", c.Reading, c.Steps, c.Problems)
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("read %d times, want once", n)
	}
	e.Compose(context.Background(), at)
	if n := asked.Load(); n != 1 {
		t.Errorf("kept read asked again: %d", n)
	}
}
