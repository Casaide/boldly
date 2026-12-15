package ui

import (
	"fmt"
	"html"
	"strings"
	"testing"
)

// Copy out (so the to-dos can be copied somewhere else): any
// list or checklist offers its whole self as plain text, every page of it, ready to copy or
// share. Ticked tasks keep their box, so the text pastes back as Markdown.
func TestCopyOut(t *testing.T) {
	srv, fx := setup(t, false, Options{})
	var page strings.Builder
	page.WriteString("# Inbox\n\n- [x] Old done thing\n")
	for i := 1; i <= 70; i++ {
		fmt.Fprintf(&page, "- [ ] To-do %d\n", i)
	}
	fx.SetPage("Inbox", page.String())

	_, body, _ := fetch(t, "GET", srv.URL+"/notes/inbox", nil, false)
	mustContain(t, "the press", bayOf(t, body), `href="/notes/inbox?as=text"`, ">Copy out<")

	_, body, _ = fetch(t, "GET", srv.URL+"/notes/inbox?as=text", nil, false)
	bay := bayOf(t, body)
	mustContain(t, "the text", bay, `<textarea`, `readonly`, ">Copy<", `href="/notes/inbox"`)
	text := html.UnescapeString(between(bay, ">", "</textarea>"))
	text = text[strings.LastIndex(text, ">")+1:]
	for _, want := range []string{"- [ ] To-do 1\n", "- [ ] To-do 70"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Old done thing") {
		t.Error("a done task the list doesn't show was copied out")
	}
}
