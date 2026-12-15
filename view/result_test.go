package view

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/casaide/subroutine/routine"
)

func decode(t *testing.T, s string) any {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

var now = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

// Any entity draws as a list by its manifest's field map.
func TestResultList(t *testing.T) {
	ent := routine.Entity{ID: "id", Label: "title", Sub: "${when} · ${where}", State: "${status|is:late|if:warn:ok}", Dim: "${cancelled|if:yes:}"}
	v, objs := Result(decode(t, `{"events":[{"id":"e1","title":"Lunch","when":"12:30","where":"Café","status":"late"},{"id":"e2","title":"Gym","when":"18:00","where":"Club","cancelled":true}]}`),
		routine.Verb{Shape: "list", Items: "events"}, ent, now)
	if v.Kind != KindList || len(objs) != 2 {
		t.Fatalf("%+v", v)
	}
	a, b := v.List.Items[0], v.List.Items[1]
	if !reflect.DeepEqual(a, Item{ID: "e1", Label: "Lunch", Sub: "12:30 · Café", State: StateWarn}) || !b.Dim || b.State != StateOK {
		t.Fatalf("items %+v %+v", a, b)
	}
}

func TestResultCardTasksChart(t *testing.T) {
	ent := routine.Entity{ID: "id", Label: "title", Text: "notes", Rows: []routine.Row{{Label: "With", Field: "${people|join}"}, {Label: "Empty", Field: "nothing"}},
		Pairs: "readings"}
	v, _ := Result(decode(t, `{"event":{"title":"Lunch","notes":"Booked.","people":["ann","bob"],"readings":[{"label":"Temp","value":"40 °C"},{"label":"Pending","value":"8","normal":"normal 0","bad":true}]}}`),
		routine.Verb{Shape: "card", Items: "event"}, ent, now)
	if c := v.Card; c.Title != "Lunch" || c.Text != "Booked." || len(c.Rows) != 3 || c.Rows[0] != (Row{Label: "With", Value: "ann, bob"}) || c.Rows[1] != (Row{Label: "Temp", Value: "40 °C"}) ||
		c.Rows[2] != (Row{Label: "Pending", Value: "8", Normal: "normal 0", Bad: true}) { // a reading says what normal is, and when it is not
		t.Fatalf("card %+v", v.Card)
	}
	v, _ = Result(decode(t, `{"tasks":[{"id":"1","title":"Fix tap","done":false,"list":"House"},{"id":"2","title":"Paint","done":true,"list":"House"}]}`),
		routine.Verb{Shape: "tasks", Items: "tasks"}, routine.Entity{ID: "id", Label: "title", Done: "done", Group: "list"}, now)
	if len(v.Tasks.Items) != 2 || v.Tasks.Items[0].Done || !v.Tasks.Items[1].Done || v.Tasks.Items[0].Group != "" {
		t.Fatalf("tasks %+v", v.Tasks)
	}
	v, _ = Result(decode(t, `{"series":{"unit":"%","stacked":true,"times":[1,2],"dimensions":[{"name":"idle","values":[0,0]},{"name":"user","values":[2,4]},{"name":"system","values":[1,1]}]}}`),
		routine.Verb{Shape: "chart", Items: "series"}, routine.Entity{}, now)
	var names []string
	for _, l := range v.Chart.Lines {
		names = append(names, l.Name)
	}
	if len(names) != 3 || names[0] != "total" || names[1] != "user" || v.Chart.Lines[0].Values[1] != 5 {
		t.Fatalf("chart lines %v %+v", names, v.Chart.Lines)
	}
}

// A row's second line never repeats what the row already says: not its label (a note's path
// "Lists/Christmas" under "Christmas" reads "Lists"), not the heading it sits under.
func TestSubSaysSomethingNew(t *testing.T) {
	for _, tc := range []struct{ label, sub, group, want string }{
		{"Christmas", "Lists/Christmas", "", "Lists"},
		{"Christmas", "Christmas", "", ""},
		{"Fix the fan", "Tech/Archive TODO", "Tech/Archive TODO", ""},
		{"Fix the fan", "House", "Tech/Archive TODO", "House"},
	} {
		if got := newSub(tc.label, tc.sub, tc.group); got != tc.want {
			t.Errorf("newSub(%q, %q, %q) = %q, want %q", tc.label, tc.sub, tc.group, got, tc.want)
		}
	}
}

// A list that is one page of more carries how many there are in all.
func TestListTotal(t *testing.T) {
	v, _ := Result(decode(t, `{"media":[{"title":"A"},{"title":"B"}],"total":761}`), routine.Verb{Shape: "list", Items: "media"}, routine.Entity{Label: "title"}, now)
	if len(v.List.Items) != 2 || v.List.Total != 761 {
		t.Fatalf("list %+v", v.List)
	}
}

// A card says a thing once: a row repeating its big value, title or sub line goes.
func TestCardSaysOnce(t *testing.T) {
	ent := routine.Entity{Label: "name", Value: "year", Rows: []routine.Row{{Label: "Year", Field: "year"}, {Label: "Camera", Field: "camera"}}}
	c := CardOf(map[string]any{"name": "Beach", "year": "2024", "camera": "Pixel 8"}, ent, time.Now())
	if len(c.Rows) != 1 || c.Rows[0].Label != "Camera" {
		t.Errorf("rows = %+v", c.Rows)
	}
}
