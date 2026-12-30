package android

import (
	"os"
	"strings"
	"testing"

	"github.com/casaide/subroutine/routine"
)

func TestEkho(t *testing.T) {
	data, err := os.ReadFile("../examples/android/ekho.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := routine.NewCatalog(routine.Facts{}, c.Manifest); err != nil {
		t.Fatalf("catalog: %v\n%s", err, c.Manifest)
	}
	if !strings.Contains(string(c.Manifest), `"minutes"?: int & >=1 & <=1440 | *15`) {
		t.Fatalf("param not turned into CUE:\n%s", c.Manifest)
	}
	if c.Events["message.arrived"].Read != "message.since" || c.Glyphs["lora.heard"] != "radar" {
		t.Fatal(c.Events, c.Glyphs)
	}
}

func TestRefuses(t *testing.T) {
	for name, src := range map[string]string{
		"version":      `{"boldly": 2, "manifest": {"name": "a", "version": "0.1.0", "verbs": {}}}`,
		"no manifest":  `{"boldly": 1}`,
		"param":        `{"boldly": 1, "manifest": {"name": "a", "version": "0.1.0", "verbs": {"a.b": {"tier": "read", "params": {"x": "int &"}}}}}`,
		"param kind":   `{"boldly": 1, "manifest": {"name": "a", "version": "0.1.0", "verbs": {"a.b": {"tier": "read", "params": {"x": 3}}}}}`,
		"glyph verb":   `{"boldly": 1, "manifest": {"name": "a", "version": "0.1.0", "verbs": {}}, "glyphs": {"a.b": "x"}}`,
		"glyph word":   `{"boldly": 1, "manifest": {"name": "a", "version": "0.1.0", "verbs": {"a.b": {"tier": "read", "params": {}}}}, "glyphs": {"a.b": "X Y"}}`,
		"event on act": `{"boldly": 1, "manifest": {"name": "a", "version": "0.1.0", "verbs": {"a.b": {"tier": "act", "params": {}}}}, "events": {"a.c": {"read": "a.b"}}}`,
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
