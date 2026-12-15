package main

import (
	"strings"
	"testing"

	"github.com/casaide/boldly/examples/interfaces/boldly"
	"github.com/casaide/boldly/examples/interfaces/internal/served"
)

// It says the dry basil first, asks before watering, and does it on a yes.
func TestSaysThenAsks(t *testing.T) {
	c := boldly.Client{URL: served.Start(t, "../../..")}
	var said []string
	if err := run(c, "plant.list", strings.NewReader("yes\n"), func(s string) { said = append(said, s) }); err != nil {
		t.Fatal(err)
	}
	want := []string{"Basil, kitchen window, is 22% wet.", "The other 2 are fine.", "Water the dry ones would water basil. Shall I?", "Done."}
	if strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Fatalf("said:\n%s", strings.Join(said, "\n"))
	}
	said = nil
	run(c, "plant.list", strings.NewReader(""), func(s string) { said = append(said, s) })
	if strings.Join(said, "\n") != "All 3 plants are fine." {
		t.Fatalf("after watering:\n%s", strings.Join(said, "\n"))
	}
}
