package ui

import (
	"strings"
	"testing"
)

// Notes: a page of prose opens as the page, formatted (headings, paragraphs, tables, links);
// only a page that is a list opens as a list to change in place (notes
// that aren't lists shouldn't be treated as lists).
func TestPageOrList(t *testing.T) {
	srv, fx := setup(t, false, Options{}, "house.cue", houseRoutine)
	fx.SetPage("Tech/How it works", "# How it works\n\nThe house computer is an **old desktop** in the hall.\n\n## Disks\n\n| Array | Size |\n|---|---|\n| films | 2.7 TB |\n\n- one bullet among prose\n\nSee [[House/Boiler]] and <script>alert(1)</script>.\n")
	fx.SetPage("Lists/Shopping", "# Shopping\n\n- [ ] milk\n- [ ] eggs\n- bread\n")

	_, body, _ := fetch(t, "GET", srv.URL+"/notes/lists?item=Tech%2FHow+it+works", nil, false)
	bay := bayOf(t, body)
	mustContain(t, "prose page", bay, "<h2", "Disks", "<strong>old desktop</strong>", "<table", "<td>2.7 TB</td>",
		`href="/notes/lists?item=House%2FBoiler"`)
	for _, bad := range []string{"<script>alert", "edit-label", "inline-edit", "<pre", "**old desktop**", "| Array |"} {
		if strings.Contains(bay, bad) {
			t.Errorf("prose page has %q:\n%s", bad, bay)
		}
	}

	_, body, _ = fetch(t, "GET", srv.URL+"/notes/lists?item=Lists%2FShopping", nil, false)
	bay = bayOf(t, body)
	mustContain(t, "list page", bay, "milk", "eggs", "edit-label", `name="ask.text"`)
}
