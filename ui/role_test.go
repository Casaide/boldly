package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A routine may name the least role that sees it: a member's sidebar holds only what the
// household gave them, and making routines (Routines, the composer) is for admins.
func TestRoutineRole(t *testing.T) {
	_, srv, _, dir := householdServer(t)
	const ana, kids = "ana@example.com", "kids@example.com"
	src := `name: "kept"
title: "Kept back"
place: "station"
role: "admin"
steps: [{call: "media.latest", with: {limit: 1}}]
`
	if err := os.WriteFile(filepath.Join(dir, "kept.cue"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, home := as(t, srv, ana, "GET", "/", nil)
	mustContain(t, "an admin's sidebar", home, `href="/kept"`, `class="press routines"`)
	if code, _ := as(t, srv, ana, "GET", "/routines/compose", nil); code != 200 {
		t.Errorf("an admin's composer: %d", code)
	}

	_, home = as(t, srv, kids, "GET", "/", nil)
	if strings.Contains(home, `href="/kept"`) {
		t.Error("a member's sidebar has an admin's station")
	}
	if strings.Contains(home, `class="press routines"`) {
		t.Error("a member is offered Routines")
	}
	for _, path := range []string{"/kept", "/routines", "/routines/compose", "/routines/adapters"} {
		if code, _ := as(t, srv, kids, "GET", path, nil); code != 404 {
			t.Errorf("a member opens %s: %d", path, code)
		}
	}
	if code, _ := as(t, srv, kids, "POST", "/routines/compose", url.Values{"t": {"x"}}); code != 404 {
		t.Errorf("a member keeps from the composer: %d", code)
	}
}
