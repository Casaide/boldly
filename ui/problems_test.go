package ui

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// notes is a provider whose note.get fails the way a real one does, by page id.
type notes struct{}

func (notes) Name() string { return "silverbullet" }

func (notes) Configured() bool { return true }

func (notes) Poll() time.Duration { return time.Minute }

// One broken routine leaves only itself out: the rest still load, and one calm notice says
// which and why.
func TestBrokenRoutineLeftOut(t *testing.T) {
	srv, _ := setup(t, false, Options{}, "broken.cue", "name: \"broken\"\ntitle: \"Broken\"\nplace: \"station\"\nsteps: [{call: \"media.list\", title: \"X\", as: \"x\", with: type: \"nonsense\"}]\n")
	_, body, _ := fetch(t, "GET", srv.URL+"/notes", nil, false)
	mustContain(t, "notes still there", body, ">Lists<", "1 routine couldn&#39;t be loaded", "broken.cue", "Why this?")
	if strings.Contains(body, "The routines can&#39;t be loaded") {
		t.Error("one broken routine still blanks the frame")
	}
	if strings.Contains(between(body, `<nav id="stations"`, "</nav>"), "Broken") {
		t.Error("the broken routine is offered")
	}
}

// With no routines folder at all, Boldly still has what its adapters bring, and no alarm.
func TestNoRoutinesFolder(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{filepath.Join(t.TempDir(), "missing")}})
	_, body, _ := fetch(t, "GET", srv.URL+"/notes", nil, false)
	mustContain(t, "brought", body, ">Lists<")
	if strings.Contains(body, `role="alert"`) {
		t.Error("an alarm for a folder that isn't there yet")
	}
}

// The press chain never says the same thing twice in a row.
func TestChainNoRepeats(t *testing.T) {
	srv, _ := setup(t, false, Options{})
	for _, path := range []string{"/routines", "/routines/routines", "/routines/adapters", "/notes/lists", "/media/libraries"} {
		_, body, _ := fetch(t, "GET", srv.URL+path, nil, false)
		chain := between(body, `<ol id="chain"`, "</ol>")
		labels := regexp.MustCompile(`title="([^"]*)"`).FindAllStringSubmatch(chain, -1)
		for i := 1; i < len(labels); i++ {
			if labels[i][1] == labels[i-1][1] {
				t.Errorf("%s: chain repeats %q", path, labels[i][1])
			}
		}
	}
}

// An empty result is one line, in the routine's own words, offering the next step it names.
func TestEmptyOffersNextStep(t *testing.T) {
	r := `name: "quiet", title: "Quiet", place: "station", steps: [
		{call: "task.list", title: "Nope", as: "nope", with: lists: ["No such list"], empty: {say: "Nothing to do", go: "all"}},
		{call: "task.list", title: "All tasks", as: "all"},
	]`
	srv, _ := setup(t, false, Options{}, "quiet.cue", r)
	_, body, _ := fetch(t, "GET", srv.URL+"/quiet/nope", nil, false)
	mustContain(t, "empty", bayOf(t, body), `<p class="empty">Nothing to do · <a href="/quiet/all"`, `>All tasks ›</a></p>`)
	// A filter that matches nothing says so, and offers them all.
	_, body, _ = fetch(t, "GET", srv.URL+"/films/films?q=zzzzqq", nil, false)
	mustContain(t, "no match", bayOf(t, body), "Nothing matches “zzzzqq” · ", `href="/films/films"`, "Show all ›")
}
