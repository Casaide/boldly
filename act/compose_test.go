package act

import (
	"context"
	"github.com/casaide/subroutine/compose"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

// A row is put together a press at a time: what fits comes first, a step's blank opens
// when it goes in, each step says what it gives now, the act is held, and the row saves as
// an action the next row can use.
func TestCompose(t *testing.T) {
	e := engine(t)
	ctx := context.Background()
	press := func(at At, p Press) At {
		t.Helper()
		next, err := e.Press(ctx, at, p)
		if err != nil {
			t.Fatalf("%+v: %v", p, err)
		}
		return next
	}
	fits := func(c Composed) []string {
		var ids []string
		for _, f := range c.Fits {
			ids = append(ids, f.ID)
		}
		return ids
	}
	c := e.Compose(ctx, At{})
	if len(c.Parts) != 1 || c.Parts[0].Kind != "gap" || !c.Parts[0].Here || !slices.Contains(fits(c), "plant.list") {
		t.Fatalf("empty: %+v fits %v", c.Parts, fits(c))
	}
	at := press(At{}, Press{Op: "put", Key: "plant.list"})
	c = e.Compose(ctx, at)
	name := slices.IndexFunc(c.Parts, func(p Part) bool { return p.Kind == "name" })
	if len(c.Steps) != 1 || name < 0 || c.Parts[name].Live != "3" || c.Says != "plants = plant.list" {
		t.Fatalf("one step: %+v says %q", c, c.Says)
	}
	if fs := fits(c); !slices.Contains(fs, "plant.water") {
		t.Fatalf("after plant.list: %v", fs)
	}
	at = press(at, Press{Op: "put", Key: "plant.water"})
	if at.Step != "1" || at.Field != "with.id" {
		t.Fatalf("the blank didn't open: %+v", at)
	}
	c = e.Compose(ctx, at)
	if c.Edit == nil || len(c.Problems) == 0 || c.Says != "" {
		t.Fatalf("blank: %+v", c)
	}
	at = press(at, Press{Op: "set", Typed: "basil"})
	c = e.Compose(ctx, at)
	if at.Field != "" || len(c.Held) != 1 || c.Held[0].Params["id"] != "basil" || !c.Acts {
		t.Fatalf("held: %+v at %+v", c, at)
	}
	if _, err := e.SaveDraft(at); err == nil {
		t.Fatal("saved without a name")
	}
	at = press(at, Press{Op: "title", Title: "Water basil"})
	o, err := e.SaveDraft(at)
	if err != nil || o.Name != "water-basil" || o.Tier != "act" {
		t.Fatal(o, err)
	}
	if _, err := os.Stat(filepath.Join(e.Dirs[0], "water-basil.cue")); err != nil {
		t.Fatal(err)
	}
	if fs := fits(e.Compose(ctx, At{})); !slices.Contains(fs, "my.water-basil") {
		t.Fatalf("not one of mine: %v", fs)
	}
	if c := e.Compose(ctx, at); !c.Saved {
		t.Fatal("doesn't say it's saved")
	}
	if again, err := e.Reopen("my.water-basil"); err != nil || e.Compose(ctx, again).Says != c.Says {
		t.Fatalf("reopened: %+v %v", again, err)
	}
	if _, err := e.RunDraft(ctx, at); err != nil {
		t.Fatal(err)
	}
	at = press(at, Press{Op: "back"})
	if c := e.Compose(ctx, at); len(c.Steps) != 1 {
		t.Fatalf("back left %+v", c.Steps)
	}
	if _, err := e.Press(ctx, at, Press{Op: "put", Key: "nothing.here"}); err == nil {
		t.Fatal("put what doesn't fit")
	}
}

// A cursor or pick that isn't a path is dropped, and a broken draft is empty.
func TestComposeCleans(t *testing.T) {
	c := engine(t).Compose(context.Background(), At{Draft: "{broken", Cursor: "../x", Step: "<b>", Field: "x y"})
	if c.At != (At{Cursor: "0"}) {
		t.Fatalf("%+v", c.At)
	}
}

// The examples that only need what is here are offered, each opening as a row that runs.
func TestExamples(t *testing.T) {
	e := engine(t)
	e.ExampleFiles = fstest.MapFS{
		"dry.cue":   {Data: []byte("// The plants under 30% wet.\nname: \"dry\"\ntitle: \"Dry plants\"\nsteps: [{call: \"plant.list\", as: \"all\"}, {call: \"list.where\", with: {in: \"$all.plants\", field: \"moisture\", op: \"<\", value: 30}, as: \"dry\"}]\n")},
		"radio.cue": {Data: []byte("name: \"radio\"\ntitle: \"Radio\"\nsteps: [{call: \"radio.scan\"}]\n")},
	}
	xs := e.Examples()
	if len(xs) < 3 || xs[0].Name != "dry" || xs[0].About != "The plants under 30% wet." || len(xs[0].Needs) != 0 {
		t.Fatalf("examples: %+v", xs)
	}
	i := slices.IndexFunc(xs, func(x Example) bool { return x.Name == "radio" })
	if i < 0 || !slices.Equal(xs[i].Needs, []string{"radio.scan"}) {
		t.Fatalf("radio: %+v", xs)
	}
	for _, x := range xs[i:] {
		if len(x.Needs) == 0 {
			t.Errorf("%s runs here but comes after one that doesn't", x.Name)
		}
	}
	for _, x := range xs {
		c := e.Compose(context.Background(), x.At)
		if x.Title == "" || len(c.Parts) < 2 || c.Title != "" {
			t.Errorf("%s: %+v", x.Name, c)
		}
	}
}

// Each step's value comes drawn by what it is: a list part keeps what its items are, and a
// count is one number, a readout.
func TestComposePictures(t *testing.T) {
	e := engine(t)
	ctx := context.Background()
	at, err := e.Press(ctx, At{}, Press{Op: "put", Key: "plant.list"})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"list.first", "list.count"} {
		if at, err = e.Press(ctx, at, Press{Op: "put", Key: key}); err != nil {
			t.Fatal(key, err)
		}
	}
	c := e.Compose(ctx, at)
	kinds := map[string]*compose.Picture{}
	for _, s := range c.Steps {
		kinds[s.Verb] = s.Picture
	}
	if p := kinds["list.first"]; p == nil || len(p.Marks) != 1 || p.Marks[0].Label == "" {
		t.Errorf("list.first: %+v", p)
	}
	if p := kinds["list.count"]; p == nil || p.Kind != "readout" || p.Number == nil || *p.Number != 1 {
		t.Errorf("list.count: %+v says %q", p, c.Says)
	}
}
