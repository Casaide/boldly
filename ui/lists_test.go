package ui

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Notes makes lists: a new page, items added one after another, ticked, edited, moved and
// deleted, each change refused when the page changed under it.
func TestLists(t *testing.T) {
	srv, fx := setup(t, false, Options{}, "house.cue", houseRoutine)
	press := func(verb, params string, ask url.Values, back string) (int, string, http.Header) {
		t.Helper()
		form := url.Values{"params": {params}, "back": {back}}
		for k, v := range ask {
			form["ask."+k] = v
		}
		req, _ := http.NewRequest("POST", srv.URL+"/act/"+verb, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var b strings.Builder
		buf := make([]byte, 64<<10)
		for {
			n, err := res.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return res.StatusCode, b.String(), res.Header
	}
	var bay string
	_, body, _ := fetch(t, "GET", srv.URL+"/notes", nil, false)
	bank := bankOf(t, body)
	if i, j := strings.Index(bank, ">Lists<"), strings.Index(bank, ">New list<"); i < 0 || j < i {
		t.Fatalf("bank: %s", bank)
	}

	// New list: made, then opened under Lists, ready to add to.
	_, body, h := press("page.create", `{}`, url.Values{"title": {"Christmas"}}, "/notes/newList")
	if h.Get("HX-Push-Url") != "/notes/lists?item=Lists%2FChristmas" {
		t.Errorf("push = %q", h.Get("HX-Push-Url"))
	}
	mustContain(t, "new list", body, "Christmas", `name="ask.text"`, `id="again-item.add-text" data-again`, ">Add<")
	if fx.Page("Lists/Christmas") != "# Christmas\n\n" {
		t.Errorf("page = %q", fx.Page("Lists/Christmas"))
	}
	_, body, _ = press("page.create", `{}`, url.Values{"title": {"Christmas"}}, "/notes/newList")
	mustContain(t, "twice", body, "already exists")
	if fx.Page("Lists/Christmas") != "# Christmas\n\n" {
		t.Error("an existing page was replaced")
	}

	back := "/notes/lists?item=Lists%2FChristmas"
	for _, text := range []string{"Socks for Dad", "Book for Mum", "3"} {
		press("item.add", `{"page":"Lists/Christmas"}`, url.Values{"text": {text}}, back)
	}
	if got := fx.Page("Lists/Christmas"); got != "# Christmas\n\n- [ ] Socks for Dad\n- [ ] Book for Mum\n- [ ] 3\n" {
		t.Fatalf("after adding: %q", got)
	}
	_, body, _ = fetch(t, "GET", srv.URL+back, nil, false)
	bay = bayOf(t, body)
	// Each row: a box to tick, the text itself to type into, the rest behind ⋯; nothing else.
	mustContain(t, "list", bay, `class="item-bay editing"`, `role="checkbox" aria-checked="false" aria-label="Tick: Socks for Dad"`,
		`<label class="label edit-label" for="edit-`, `name="ask.text" value="Book for Mum"`, `class="row-menu"`, ">↓<", ">↑<", ">Delete<", `class="add-bar"`)
	for _, gone := range []string{"<summary>Edit</summary>", "Back to the list", "<h2>List</h2>", ">Tick<"} {
		if strings.Contains(bay, gone) {
			t.Errorf("list screen still has %q", gone)
		}
	}
	if strings.Index(bay, "Socks for Dad") > strings.Index(bay, "Book for Mum") {
		t.Error("not in page order")
	}

	yes := `"done":true`
	press("item.update", `{"id":"Lists/Christmas:3","was":"- [ ] Socks for Dad",`+yes+`}`, nil, back)
	press("item.move", `{"id":"Lists/Christmas:4","was":"- [ ] Book for Mum","dir":"up"}`, nil, back)
	press("item.update", `{"id":"Lists/Christmas:5","was":"- [ ] 3"}`, url.Values{"text": {"Three candles"}}, back)
	if got := fx.Page("Lists/Christmas"); got != "# Christmas\n\n- [ ] Book for Mum\n- [x] Socks for Dad\n- [ ] Three candles\n" {
		t.Fatalf("after tick, move, edit: %q", got)
	}
	_, body, _ = press("item.delete", `{"id":"Lists/Christmas:5","was":"- [ ] Three candles"}`, nil, back)

	// A delete can be undone, from the note that says it was done.
	mustContain(t, "undo offered", body, `class="flash"`, `class="undo`, ">Undo<", "/act/page.restore")
	undo := between(body, `class="undo`, "</form>")
	params := html.UnescapeString(between(undo, `name="params" value="`, `"`))
	_, body, _ = press("page.restore", params, nil, back)
	if got := fx.Page("Lists/Christmas"); !strings.Contains(got, "- [ ] Three candles\n") {
		t.Fatalf("after undo: %q (%s)", got, bayOf(t, body))
	}
	_, body, _ = press("item.delete", `{"id":"Lists/Christmas:5","was":"- [ ] Three candles"}`, nil, back)
	undo = html.UnescapeString(between(between(body, `class="undo`, "</form>"), `name="params" value="`, `"`))

	// Every earlier version is there to put back, from the page itself.
	_, body, _ = fetch(t, "GET", srv.URL+back, nil, false)
	bay = bayOf(t, body)
	mustContain(t, "versions", bay, ">⋯ More</summary>", ">Earlier versions</h2>", "Three candles", ">Restore<")

	// Someone else edits the page: a change made from the old reading is refused.
	fx.SetPage("Lists/Christmas", "# Christmas\n\n- [ ] Book for Mum and Dad\n- [x] Socks for Dad\n- Wrapping paper\n")
	_, body, _ = press("item.delete", `{"id":"Lists/Christmas:3","was":"- [ ] Book for Mum"}`, nil, back)
	mustContain(t, "conflict", body, "The page changed", "Reload")
	if !strings.Contains(fx.Page("Lists/Christmas"), "Book for Mum and Dad") {
		t.Error("wrote over someone else's change")
	}
	// An undo too never writes over a later change.
	_, body, _ = press("page.restore", undo, nil, back)
	mustContain(t, "late undo", body, "The page changed")
	if !strings.Contains(fx.Page("Lists/Christmas"), "Book for Mum and Dad") {
		t.Error("an undo wrote over someone else's change")
	}
	// A plain bullet is an item too, without a tick.
	_, body, _ = fetch(t, "GET", srv.URL+back, nil, false)
	bay = bayOf(t, body)
	i := strings.LastIndex(bay[:strings.Index(bay, `value="Wrapping paper"`)], "<li")
	row := bay[i:]
	row = row[:strings.Index(row, "</li>")]
	if i < 0 || strings.Contains(row, `role="checkbox"`) || !strings.Contains(row, `name="ask.text"`) {
		t.Errorf("bullet row: %s", row)
	}
}

// between is what s holds after the first from and before the next to; "" when absent.
func between(s, from, to string) string {
	_, rest, ok := strings.Cut(s, from)
	if !ok {
		return ""
	}
	in, _, _ := strings.Cut(rest, to)
	return in
}
