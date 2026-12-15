package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/casaide/boldly/examples/interfaces/boldly"
	"github.com/casaide/boldly/examples/interfaces/internal/served"
)

// Down to the basil, open it, Water: the screen says what it would do before OK does it.
func TestWaterTheBasil(t *testing.T) {
	c := boldly.Client{URL: served.Start(t, "../../..")}
	var out bytes.Buffer
	if err := run(c, "plant.list", strings.NewReader("o\no\no\n"), &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{"!Basil", "› Water", "WOULD", "Water basil", "OK: Water", " Basil       90% wet"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
}
