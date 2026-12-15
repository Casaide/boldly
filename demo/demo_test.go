package demo

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/casaide/subroutine/plugin"
	"github.com/casaide/subroutine/plugin/plugintest"
	"github.com/casaide/subroutine/routine"
)

// Each demo plugin keeps the plugin contract, and they load together.
func TestContract(t *testing.T) {
	var ms [][]byte
	for name, f := range New().Plugins() {
		plugintest.Contract(t, name, f)
		m, _ := f(context.Background(), nil, "manifest")
		ms = append(ms, m)
	}
	c, err := routine.NewCatalog(routine.Facts{}, ms...)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Keep("list"); !ok {
		t.Error("notes keep lists")
	}
}

func call(t *testing.T, f plugin.Func, verb string, params string) (map[string]any, error) {
	t.Helper()
	out, err := f(context.Background(), []byte(`{"verb": "`+verb+`", "params": `+params+`}`))
	if err != nil {
		return nil, err
	}
	var v map[string]any
	json.Unmarshal(out, &v)
	return v, nil
}

// A list made of items: add, tick, move, and every write keeps what was there.
func TestLists(t *testing.T) {
	d := New()
	f := d.Plugins()[Notes]
	if _, err := call(t, f, "item.add", `{"page": "Lists/Shopping", "text": "Eggs"}`); err != nil {
		t.Fatal(err)
	}
	v, _ := call(t, f, "item.list", `{"page": "Lists/Shopping"}`)
	items := v["items"].([]any)
	last := items[len(items)-1].(map[string]any)
	if last["text"] != "Eggs" || last["last"] != true {
		t.Fatalf("items = %v", items)
	}
	if _, err := call(t, f, "item.move", `{"id": "`+last["id"].(string)+`", "was": "- Eggs", "dir": "up"}`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.Page("Lists/Shopping"), "- Eggs\n- Coffee") {
		t.Fatalf("page = %q", d.Page("Lists/Shopping"))
	}
	if _, err := call(t, f, "item.delete", `{"id": "Lists/Shopping:0", "was": "- Bread"}`); err == nil {
		t.Fatal("a stale was went through")
	}
	v, _ = call(t, f, "page.versions", `{"page": "Lists/Shopping"}`)
	if len(v["versions"].([]any)) != 2 {
		t.Fatalf("versions = %v", v)
	}
}

// Tasks carry their attributes, so a list of tasks can keep a collection of anything.
func TestTasks(t *testing.T) {
	f := New().Plugins()[Notes]
	if _, err := call(t, f, "task.create", `{"title": "Lantern Street", "list": "Watchlist", "attrs": {"media": "film-lantern"}}`); err != nil {
		t.Fatal(err)
	}
	v, _ := call(t, f, "task.list", `{"lists": ["Watchlist"]}`)
	tasks := v["tasks"].([]any)
	if len(tasks) != 2 || tasks[1].(map[string]any)["attrs"].(map[string]any)["media"] != "film-lantern" {
		t.Fatalf("tasks = %v", tasks)
	}
	v, _ = call(t, f, "task.list", `{"tags": ["house"]}`)
	if len(v["tasks"].([]any)) != 2 {
		t.Fatalf("house tasks = %v", v)
	}
}

// Playing somewhere starts a session; a stop near the end counts as watched.
func TestFilms(t *testing.T) {
	d := New()
	f := d.Plugins()[Films]
	if _, err := call(t, f, "media.play", `{"id": "`+FilmTide+`", "device": "speaker"}`); err == nil {
		t.Error("played on a device that's off")
	}
	if _, err := call(t, f, "media.play", `{"id": "`+FilmTide+`", "device": "tv"}`); err != nil {
		t.Fatal(err)
	}
	v, _ := call(t, f, "session.list", `{}`)
	if len(v["sessions"].([]any)) != 1 {
		t.Fatalf("sessions = %v", v)
	}
	call(t, f, "media.progress", `{"id": "`+FilmTide+`", "event": "progress", "at": 1500}`)
	v, _ = call(t, f, "media.get", `{"id": "`+FilmTide+`"}`)
	if v["mediaItem"].(map[string]any)["resume"] != 1500.0 {
		t.Fatalf("item = %v", v)
	}
	call(t, f, "media.progress", `{"id": "`+FilmTide+`", "event": "stop", "at": 9800}`)
	v, _ = call(t, f, "media.get", `{"id": "`+FilmTide+`"}`)
	if v["mediaItem"].(map[string]any)["played"] != true {
		t.Fatalf("not watched: %v", v)
	}
}

// A plugin made away says so, as away rather than broken, until it's back.
func TestAway(t *testing.T) {
	d := New()
	d.SetAway(Machine, "switched off")
	if _, err := call(t, d.Plugins()[Machine], "volume.list", `{}`); !errors.Is(err, plugin.ErrAway) {
		t.Fatalf("away: %v", err)
	}
	d.SetAway(Machine, "")
	d.SetAlert(true)
	v, err := call(t, d.Plugins()[Machine], "alert.list", `{}`)
	if err != nil || len(v["alerts"].([]any)) != 2 {
		t.Fatalf("alert = %v, %v", v, err)
	}
}

// The plugins bring their routines, and each one loads.
func TestBroughtRoutines(t *testing.T) {
	var ms [][]byte
	for _, f := range New().Plugins() {
		m, _ := f(context.Background(), nil, "manifest")
		ms = append(ms, m)
	}
	c, err := routine.NewCatalog(routine.Facts{}, ms...)
	if err != nil {
		t.Fatal(err)
	}
	for name, src := range c.Brought() {
		if _, err := c.Load(src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
