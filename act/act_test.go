package act

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/casaide/subroutine/std"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"
)

const waterDry = `name: "water-dry", title: "Water the dry ones"
steps: [
	{call: "plant.list", as: "all"},
	{call: "list.where", with: {in: "$all.plants", field: "moisture", op: "<", value: 30}, as: "dry"},
	{each: "$dry.items", as: "p", do: [{call: "plant.water", with: id: "$p.id"}]},
]
`

func engine(t *testing.T) *Engine {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir()) // where the pretend plants keep how wet they are
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "water-dry.cue"), []byte(waterDry), 0o644)
	runner := &plugin.Runner{Dir: "../examples/plugins", Funcs: std.Plugins()}
	host, err := adapter.New(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Host: host, Dirs: []string{dir}}
}

// Every action is listed, the plugin's and the routines, each saying whether it acts.
func TestList(t *testing.T) {
	all, err := engine(t).List()
	if err != nil {
		t.Fatal(err)
	}
	tiers := map[string]string{}
	for _, a := range all {
		tiers[a.Name] = a.Kind + " " + a.Tier
	}
	for name, want := range map[string]string{"plant.list": "verb read", "plant.water": "verb act", "plants": "routine read", "water-dry": "routine act"} {
		if tiers[name] != want {
			t.Errorf("%s: %q, want %q", name, tiers[name], want)
		}
	}
}

// A routine opens into what it is made of, as one line and as the actions it calls.
func TestOpen(t *testing.T) {
	o, err := engine(t).Open("water-dry")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(o.Runs, []string{"plant.list", "list.where", "plant.water"}) || o.Says == "" || len(o.Steps) != 3 {
		t.Fatalf("opened: %+v", o)
	}
	if _, err := engine(t).Open("nothing"); err == nil {
		t.Fatal("an unknown action opened")
	}
}

// Try reads for real and holds the acts back; Run does them.
func TestTryThenRun(t *testing.T) {
	e := engine(t)
	ctx := context.Background()
	tr, err := e.Try(ctx, "water-dry", nil)
	if err != nil || tr.Error != "" {
		t.Fatal(err, tr.Error)
	}
	if len(tr.Held) != 1 || tr.Held[0].Verb != "plant.water" || tr.Held[0].Params["id"] != "basil" || len(tr.Steps) == 0 {
		t.Fatalf("held: %+v", tr.Held)
	}
	if again, _ := e.Try(ctx, "water-dry", nil); len(again.Held) != 1 {
		t.Fatal("trying watered the basil")
	}
	if _, err := e.Run(ctx, "water-dry", nil); err != nil {
		t.Fatal(err)
	}
	if after, _ := e.Try(ctx, "water-dry", nil); len(after.Held) != 0 {
		t.Fatalf("still dry after the run: %+v", after.Held)
	}
}

// A row of actions, as one line, is saved as a new action that opens and runs like any other.
func TestSave(t *testing.T) {
	e := engine(t)
	o, _ := e.Open("water-dry")
	saved, err := e.Save("Water them again", o.Says)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Name != "water-them-again" || saved.Tier != "act" || !slices.Equal(saved.Runs, o.Runs) {
		t.Fatalf("saved: %+v", saved)
	}
	if _, err := os.Stat(filepath.Join(e.Dirs[0], "water-them-again.cue")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Save("Broken", "plant.nothing"); err == nil {
		t.Fatal("a line that doesn't check was saved")
	}
}

// A read's result says what its things are, with what can be done to each, and a held act
// names what it would act on.
func TestTrialSaysWhatThingsAre(t *testing.T) {
	e := engine(t)
	tr, _ := e.Try(context.Background(), "plants", nil)
	if len(tr.Steps) != 1 || tr.Steps[0].View == nil {
		t.Fatalf("no view: %+v", tr.Steps)
	}
	basil := tr.Steps[0].View.List.Items[0]
	if basil.Label != "Basil" || basil.Value != "22% wet" || basil.State != "warn" || len(basil.Actions) != 1 || basil.Actions[0].Verb != "plant.water" {
		t.Fatalf("basil: %+v", basil)
	}
	tr, _ = e.Try(context.Background(), "water-dry", nil)
	if len(tr.Held) != 1 || tr.Held[0].On != "Basil" {
		t.Fatalf("held: %+v", tr.Held)
	}
}

// A read is drawn as rows the manifest describes, each with the acts offered on it; an act
// and a routine aren't looked at.
func TestLook(t *testing.T) {
	e := engine(t)
	ctx := context.Background()
	v, err := e.Look(ctx, "plant.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind != "list" || v.Heading != "Plants" || len(v.List.Items) != 3 {
		t.Fatalf("look: %+v", v)
	}
	basil := v.List.Items[0]
	if basil.Label != "Basil" || basil.Sub != "kitchen window" || basil.Value != "22% wet" || basil.State != "warn" {
		t.Fatalf("basil: %+v", basil)
	}
	if len(basil.Actions) != 1 || basil.Actions[0].Verb != "plant.water" || basil.Actions[0].Params != `{"id":"basil"}` {
		t.Fatalf("basil's actions: %+v", basil.Actions)
	}
	if v.List.Items[1].State != "ok" {
		t.Fatalf("fern: %+v", v.List.Items[1])
	}
	for _, name := range []string{"plant.water", "water-dry", "nothing"} {
		if _, err := e.Look(ctx, name, nil); err == nil {
			t.Errorf("%s was looked at", name)
		}
	}
}
