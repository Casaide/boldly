package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The README's example, on the command line: list, open, try, run, and save a new action.
func TestPlantsExample(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	routines := t.TempDir()
	b, _ := os.ReadFile("../../examples/routines/water-dry.cue")
	os.WriteFile(filepath.Join(routines, "water-dry.cue"), b, 0o644)
	cmd := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := run(context.Background(), append([]string{"-json", "-plugins", "../../examples/plugins", "-routines", routines}, args...), &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}
	if l := cmd("list"); !strings.Contains(l, `"plant.water"`) || !strings.Contains(l, `"water-dry"`) {
		t.Fatalf("list: %s", l)
	}
	if o := cmd("open", "water-dry"); !strings.Contains(o, `"plant.water"`) || !strings.Contains(o, `"says"`) {
		t.Fatalf("open: %s", o)
	}
	if tr := cmd("try", "water-dry"); !strings.Contains(tr, `"held"`) || !strings.Contains(tr, `"basil"`) {
		t.Fatalf("try: %s", tr)
	}
	cmd("run", "water-dry")
	if tr := cmd("try", "water-dry"); strings.Contains(tr, `"held"`) {
		t.Fatalf("the basil is still dry: %s", tr)
	}
	var o struct{ Says string }
	json.Unmarshal([]byte(cmd("open", "water-dry")), &o)
	if s := cmd("save", "Water again", o.Says); !strings.Contains(s, `"water-again"`) {
		t.Fatalf("save: %s", s)
	}
}

// Over HTTP the same answers come back, and an unknown action is a 404.
func TestServe(t *testing.T) {
	e, err := engine(context.Background(), t.TempDir(), t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler(e))
	defer srv.Close()
	res, _ := srv.Client().Get(srv.URL + "/actions")
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(b), `"radio.scan"`) || !strings.Contains(string(b), `"machine"`) {
		t.Errorf("the demo's actions aren't there: %.200s", b)
	}
	if res, _ := srv.Client().Get(srv.URL + "/actions/nothing"); res.StatusCode != 404 {
		t.Errorf("unknown action: %s", res.Status)
	}
	res, _ = srv.Client().Post(srv.URL+"/actions/media.scan/try", "application/json", nil)
	b, _ = io.ReadAll(res.Body)
	if !strings.Contains(string(b), `"held"`) {
		t.Errorf("try held nothing: %s", b)
	}
	res, _ = srv.Client().Post(srv.URL+"/actions/radio.scan/look", "application/json", nil)
	b, _ = io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(b), `"kind":"list"`) {
		t.Errorf("look: %s %s", res.Status, b)
	}
	res, _ = srv.Client().Post(srv.URL+"/compose", "application/json", strings.NewReader(`{"press":{"op":"put","key":"radio.scan"}}`))
	b, _ = io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(b), `"radio.scan"`) || !strings.Contains(string(b), `"fits"`) {
		t.Errorf("compose: %s %s", res.Status, b)
	}
}

// On a terminal the same answers come in words: what a try would do, held back.
func TestSaysInWords(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	var out bytes.Buffer
	if err := run(context.Background(), []string{"-plugins", "../../examples/plugins", "-routines", "../../examples/routines", "try", "water-dry"}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"read   plant.list", "would  plant.water id: basil  (held back)", "1 held back"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}
