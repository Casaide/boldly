package ui

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// follow is the address of the link whose text starts with label.
func follow(t *testing.T, body, label string) string {
	t.Helper()
	m := regexp.MustCompile(`href="([^"]+)"[^>]*>(?:<[^>]+>)*` + regexp.QuoteMeta(label)).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no link %q in\n%s", label, body)
	}
	return html.UnescapeString(m[1])
}

// formOf is the hidden fields of the form that holds marker, by name.
func formOf(t *testing.T, body, marker string) url.Values {
	t.Helper()
	i := strings.Index(body, marker)
	if i < 0 {
		t.Fatalf("no form with %s in\n%s", marker, body)
	}
	form := body[strings.LastIndex(body[:i], "<form"):]
	form = form[:strings.Index(form, "</form>")]
	v := url.Values{}
	for _, m := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)"`).FindAllStringSubmatch(form, -1) {
		v.Add(html.UnescapeString(m[1]), html.UnescapeString(m[2]))
	}
	return v
}

// press is the address of the link of class cls whose text starts with label.
func press(t *testing.T, body, cls, label string) string {
	t.Helper()
	m := regexp.MustCompile(`<a class="(?:press )?` + cls + `[^"]*" href="([^"]+)"[^>]*>(?:<[^>]+>)*` + regexp.QuoteMeta(label)).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no %s %q in\n%s", cls, label, body)
	}
	return html.UnescapeString(m[1])
}

// whole is the whole page get opened last, bank and all.
func whole(t *testing.T, srv string) string {
	t.Helper()
	_, page, _ := fetch(t, "GET", srv+lastPath, nil, false)
	return page
}

// lastPath is the address get opened last: the page whose bank holds the bench's presses.
var lastPath string

func get(t *testing.T, srv string, path string) string {
	t.Helper()
	lastPath = path
	code, body, _ := fetch(t, "GET", srv+path, nil, false)
	if code != 200 {
		t.Fatalf("GET %s: %d\n%s", path, code, body)
	}
	return bayOf(t, body)
}
