package ui

import (
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// key is the address of the composer key category.fn.
func key(t *testing.T, bay, id string) string {
	t.Helper()
	c, f, _ := strings.Cut(id, ".")
	m := regexp.MustCompile(`<a class="cmp-key[^"]*" href="([^"]+)"[^>]*><small>[^<]*</small><span>` + regexp.QuoteMeta(c+".") + `<b>` + regexp.QuoteMeta(f) + `</b>`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no key %s in\n%s", id, bay)
	}
	return html.UnescapeString(m[1])
}

// part is the address of the draft's part whose text is text.
func part(t *testing.T, bay, kind, text string) string {
	t.Helper()
	m := regexp.MustCompile(`<a class="cmp-part ` + kind + `[^"]*" href="([^"]+)"[^>]*>` + regexp.QuoteMeta(html.EscapeString(text))).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no %s part %q in\n%s", kind, text, bay)
	}
	return html.UnescapeString(m[1])
}

// group opens the group named name and is the bay then.
func group(t *testing.T, u, bay, name string) string {
	t.Helper()
	m := regexp.MustCompile(`<a class="cmp-key group[^"]*" href="([^"]+)"[^>]*><small>[0-9]+</small><span><b>` + name + `</b>`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no group %s in\n%s", name, bay)
	}
	return get(t, u, html.UnescapeString(m[1]))
}

func firstKey(t *testing.T, bay string) string {
	t.Helper()
	m := regexp.MustCompile(`<a class="cmp-key[^"]*"[^>]*><small>[^<]*</small><span>([a-z]+\.)<b>([a-z-]+)</b>`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no keys in\n%s", bay)
	}
	return m[1] + m[2]
}

// The composer builds a routine with presses: each key is a routine that fits at the
// cursor, the draft reads as pseudo-code with what each step gives now, an act only says
// what it would do, a value is chosen or typed, and Keep makes it a key of its own.
func TestComposer(t *testing.T) {
	dir := t.TempDir()
	srv, _ := setup(t, false, Options{Routines: []string{dir}})
	u := srv.URL
	_, page, _ := fetch(t, "GET", u+"/routines", nil, false)
	bay := get(t, u, follow(t, page, "Compose"))
	mustContain(t, "an empty composer", bay, `class="composer"`, "Fits at the start", `data-history-back`, ">Run</button>")

	// A list: what fits next is going through it.
	bay = get(t, u, key(t, group(t, u, bay, "Media"), "media.latest"))
	mustContain(t, "the step", bay, `cmp-part cat`, `>latest<sup>`, "Fits after media.latest")
	if k := firstKey(t, bay); k != "flow.each" {
		t.Errorf("after a list, first key %s", k)
	}
	// Inside each: what works on its item comes first, filled in with it.
	bay = get(t, u, key(t, bay, "flow.each"))
	mustContain(t, "inside each", bay, "· inside each", "flow.", ">each<")
	bay = get(t, u, key(t, bay, "media.update"))
	mustContain(t, "an act", bay, "$media2.id")

	// A value opened: names in scope and their fields to choose, or typed.
	bay = get(t, u, part(t, bay, "value", "$media2.id"))
	mustContain(t, "the editor", bay, `: what it can be"`, `name="v"`, "$media")
	if !strings.Contains(bay, "would") {
		t.Error("the act doesn't say it would")
	}

	// Saved under a name, it is the person's own routine, and a key.
	bay = get(t, u, follow(t, bay, "Save"))
	form := formOf(t, bay, `name="t"`)
	form.Set("t", "Touch latest")
	code, kept, _ := fetch(t, "POST", u+"/routines/compose", form, true)
	if code != 200 || !strings.Contains(kept, "Saved as my.touch-latest") || !strings.Contains(kept, "Save my.touch-latest") {
		t.Fatalf("keep: %d %s", code, bayOf(t, kept))
	}
	src, err := os.ReadFile(filepath.Join(dir, "people", "owner", "touch-latest.cue"))
	if err != nil || !strings.Contains(string(src), `each:`) {
		t.Fatalf("kept %s %v", src, err)
	}
	fresh := get(t, u, "/routines/compose")
	key(t, fresh, "my.touch-latest")

	// A step taken out goes with what it holds.
	bay = get(t, u, part(t, bayOf(t, kept), "name", "each"))
	mustContain(t, "picked", bay, "flow.each · what it does", ">Delete<", ">Add after it<")
	bay = get(t, u, follow(t, bay, "Delete"))
	if regexp.MustCompile(`cmp-part name[^>]*>(each|update)<`).MatchString(bay) {
		t.Error("each is still there")
	}
}

// Backspace (the ⌫ key, or the keyboard's) takes away the step before the cursor.
func TestComposerBackspace(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	u := srv.URL
	bay := get(t, u, "/routines/compose")
	bay = get(t, u, key(t, group(t, u, bay, "Media"), "media.latest"))
	m := regexp.MustCompile(`<a class="cmp-softkey erase" href="([^"]+)"[^>]*data-key="Backspace"[^>]*>`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no ⌫ key in\n%s", bay)
	}
	bay = get(t, u, html.UnescapeString(m[1]))
	if regexp.MustCompile(`cmp-part name[^>]*>latest`).MatchString(bay) {
		t.Errorf("media.latest is still there:\n%s", bay)
	}
	mustContain(t, "back at the start", bay, "Fits at the start")
}

// A press the draft can't take is said, not done; time.every starts it by itself.
func TestComposerStart(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	u := srv.URL
	bay := get(t, u, "/routines/compose")
	bay = get(t, u, key(t, bay, "time.every"))
	mustContain(t, "every", bay, ">every<", "15m", "5m")
	bay = get(t, u, "/routines/compose?op=ins&k=nothing.here")
	mustContain(t, "refused", bay, "doesn&#39;t fit there")
	q := url.Values{"d": {`{"s":[{"call":"media.latest","as":"media"},{"stop":true},{"call":"media.latest"}]}`}}
	bay = get(t, u, "/routines/compose?"+q.Encode())
	mustContain(t, "lint", bay, "never runs")
}

// Holding a key opens its group as a ring over the keys; a segment does what its key does,
// the middle closes it. A wide screen has common groups docked open.
func TestComposerRing(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	u := srv.URL
	bay := get(t, u, key(t, group(t, u, get(t, u, "/routines/compose"), "Media"), "media.latest"))
	m := regexp.MustCompile(`data-hold="([^"]+)"`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatal("no key to hold")
	}
	ring := get(t, u, html.UnescapeString(m[1]))
	mustContain(t, "the ring", ring, `class="cmp-ring-over"`, `<path d="M`, `aria-label="Close"`, `class="cmp-dock"`, `class="cmp-ring hue-flow fanned"`, `class="cmp-pill`, `class="big do" href="#" data-click=`, `aria-label="Save"`)
	seg := regexp.MustCompile(`<a class="seg [^"]*" href="([^"]+)"[^>]*aria-label="flow\.each"`).FindStringSubmatch(ring)
	if seg == nil {
		t.Fatalf("no flow.each segment in\n%s", ring)
	}
	bay = get(t, u, html.UnescapeString(seg[1]))
	mustContain(t, "pressed from the ring", bay, "· inside each")
	if strings.Contains(bay, `class="cmp-ring-over"`) {
		t.Error("the ring stays open after a press")
	}
}

// Run runs the draft for real, once; nothing runs for real without it.
func TestComposerRun(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	form := url.Values{"d": {`{"s":[{"call":"media.latest","as":"media"}]}`}, "do": {"1"}}
	code, body, _ := fetch(t, "POST", srv.URL+"/routines/compose", form, true)
	if code != 200 || !strings.Contains(body, "Ran for real: 1 call.") {
		t.Fatalf("run: %d %s", code, bayOf(t, body))
	}
	// What it says sits in the composer's own panel, never above it: nothing moves.
	if !regexp.MustCompile(`<div class="vs-head">.*<span class="cmp-said[^"]*" role="status">Ran for real: 1 call.</span>`).MatchString(body) {
		t.Errorf("the word isn't in the panel:\n%s", bayOf(t, body))
	}
}

// The keys are the likeliest few, then a key per group (Logic, Data, a source's own, the
// family a manifest names): one press opens a group's members, none hidden behind More.
func TestComposerGroups(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	u := srv.URL
	bay := get(t, u, "/routines/compose")
	if strings.Contains(bay, "<b>More</b>") {
		t.Error("the start still pages with More")
	}
	logic := group(t, u, bay, "Logic")
	mustContain(t, "logic opened", logic, "Logic · ", "flow.<b>try</b>", "flow.<b>stop</b>", "flow.<b>repeat</b>", `class="cmp-key group open`)
	if !regexp.MustCompile(`class="cmp-softkey leave" href="/routines/compose`).MatchString(logic) {
		t.Error("Back in a group leaves the composer, not the group")
	}
	if strings.Contains(logic, "list.<b>sort</b>") {
		t.Error("an open group shows keys of another")
	}
	// A press inside it goes in, and the keys are all of them again.
	after := get(t, u, key(t, logic, "flow.try"))
	if strings.Contains(after, "Logic · ") {
		t.Error("the group stays open after a press")
	}
}

// The viewscreen draws what the step gives by what it is: volumes (a percent) as meters with
// a scale, any list as a table; exploring it offers the next steps, which go in when pressed.
func TestViewscreen(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	u := srv.URL
	bay := get(t, u, "/routines/compose?op=ins&k=volume.list")
	mustContain(t, "meters", bay, `class="vs is-meters"`, `class="vs-bar `, `class="vs-scale"`, ">meters<", ">table<", ">raw<", ">step<", "How many")
	// another view of the same
	bay = get(t, u, follow(t, bay, "table"))
	mustContain(t, "as a table", bay, `class="vs is-table"`, `<table class="vs-table">`)
	// an offer goes in after the step
	m := regexp.MustCompile(`<a class="vs-offer[^"]*" href="([^"]+)"[^>]*>How many`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no How many offer in\n%s", bay)
	}
	bay = get(t, u, html.UnescapeString(m[1]))
	mustContain(t, "counted", bay, `>count<sup>`)
	if !strings.Contains(bay, `class="vs is-readout"`) {
		t.Errorf("a count isn't a readout:\n%s", bay)
	}
}

// A step with blanks opens them one by one in the middle of the screen: a pad to type a
// number, what is in scope as keys; Set fills it and moves on, the last back to the keys.
func TestViewscreenInput(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	u := srv.URL
	bay := get(t, u, "/routines/compose?op=ins&k=num.div")
	mustContain(t, "the first blank", bay, `class="vs-input"`, `class="vs-pad"`, `class="vs-tab on"`)
	for _, k := range []string{"1", "0"} {
		m := regexp.MustCompile(`<a class="vs-padkey" href="([^"]+)"[^>]*>` + k + `<`).FindStringSubmatch(bay)
		if m == nil {
			t.Fatalf("no pad key %s in\n%s", k, bay)
		}
		bay = get(t, u, html.UnescapeString(m[1]))
	}
	mustContain(t, "typed", bay, `<output aria-live="polite">10</output>`)
	bay = get(t, u, follow(t, bay, "Set"))
	mustContain(t, "set, on to the next", bay, `>10<`, `class="vs-input"`)
}

// An empty composer offers examples to start from: only those this Boldly can run, each
// opening as the draft, to see how it is made.
func TestComposerExamples(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	u := srv.URL
	bay := get(t, u, "/routines/compose")
	mustContain(t, "examples", bay, `class="vs is-examples"`, ">Roll a die<", ">Toss a coin<")
	if strings.Contains(bay, ">Strongest Wi-Fi<") {
		t.Error("an example offered without its source (wifi.scan)")
	}
	m := regexp.MustCompile(`<a class="vs-tile example" href="([^"]+)"[^>]*><b>Roll a die</b>`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no die tile in\n%s", bay)
	}
	bay = get(t, u, html.UnescapeString(m[1]))
	mustContain(t, "the die, open", bay, `>int<sup>`, `>examples<`)
}

// While a number is typed, the screen still shows what the draft gives so far: the pad is
// a small panel over it, not a screen of its own.
func TestViewscreenPadOverOutput(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	d := `{"s":[{"as":"volumes","call":"volume.list"},{"as":"n","call":"num.div"}]}`
	bay := get(t, srv.URL, "/routines/compose?d="+url.QueryEscape(d)+"&sel=1&f=with.a")
	mustContain(t, "pad over meters", bay, `class="vs is-meters"`, `class="vs-input"`, `class="vs-pad"`)
}

// The console's circles never leave an outer circle of one or two presses.
func TestBandSizes(t *testing.T) {
	for n := 1; n <= 30; n++ {
		b := bandSizes(n)
		sum := 0
		for i, x := range b {
			sum += x
			if i > 0 && x < 3 {
				t.Errorf("%d: %v", n, b)
			}
		}
		if sum != n {
			t.Errorf("%d: %v sums to %d", n, b, sum)
		}
	}
}

// Run is one press, and on a wide screen Run and Save are drawn once: as the console's
// big corners, whose Run presses the form's own button.
func TestRunIsOnePress(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	bay := get(t, srv.URL, "/routines/compose?d="+url.QueryEscape(`{"s":[{"as":"n","call":"rand.int","with":{"from":1,"to":6}}]}`))
	if regexp.MustCompile(`<form class="cmp-do"[^>]*data-confirm`).MatchString(bay) {
		t.Error("Run asks to be pressed twice")
	}
	mustContain(t, "corners", bay, `class="big do" href="#" data-click=".cmp-do .cmp-softkey.do"`, `class="big keep"`)
}

// A step that fails says why, on the screen and in its line, never only "failed".
func TestComposerSaysWhyAStepFailed(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	d := url.QueryEscape(`{"s":[{"call":"radio.off","as":"radio"}]}`)
	bay := get(t, srv.URL, "/routines/compose?d="+d)
	mustContain(t, "failed", bay, `class="vs is-failed"`, "the radio is switched off")
	if strings.Contains(bay, "<dd>failed</dd>") {
		t.Errorf("a line says only failed:\n%s", bay)
	}
}

// What the draft reads is read once and reused for a while: each press doesn't scan again.
// Run reads afresh.
func TestComposerReusesReads(t *testing.T) {
	srv, world := setup(t, false, Options{Routines: []string{t.TempDir()}})
	n := func() int { return world.Calls("radio.scan") }
	d := url.QueryEscape(`{"s":[{"call":"radio.scan","as":"radio"}]}`)
	get(t, srv.URL, "/routines/compose?d="+d)
	get(t, srv.URL, "/routines/compose?d="+d+"&vw=table")
	if got := n(); got != 1 {
		t.Fatalf("scanned %d times for two presses", got)
	}
	form := url.Values{"d": {`{"s":[{"call":"radio.scan","as":"radio"}]}`}, "do": {"1"}}
	if code, body, _ := fetch(t, "POST", srv.URL+"/routines/compose", form, true); code != 200 {
		t.Fatalf("run: %d %s", code, body)
	}
	if got := n(); got != 2 {
		t.Errorf("Run didn't read afresh: %d scans", got)
	}
}

// While a press is on its way the composer stays lit and the screen says it is working.
func TestComposerShowsItIsWorking(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	bay := get(t, srv.URL, "/routines/compose?op=ins&k=volume.list")
	mustContain(t, "busy slot", bay, `<span class="vs-busy" aria-hidden="true">working</span>`)
}

// What stops the draft running is said on the screen as Subroutine says it, with each fix
// as a press that makes it.
func TestComposerOffersFixes(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	d := url.QueryEscape(`{"s":[{"call":"radio.scan","as":"radio"},{"call":"list.sort","with":{"in":"$radio"},"as":"s"},{"give":"$s"}]}`)
	bay := get(t, srv.URL, "/routines/compose?d="+d)
	mustContain(t, "problem", bay, `class="vs is-problem"`, "list.sort needs param `field`", "the items of $radio.devices have: rssi", "add field: rssi")
	press := func(bay, label string) string {
		t.Helper()
		m := regexp.MustCompile(`<a class="vs-offer[^"]*" href="([^"]+)"[^>]*>` + regexp.QuoteMeta(label)).FindStringSubmatch(bay)
		if m == nil {
			t.Fatalf("no fix %q in\n%s", label, bay)
		}
		return get(t, srv.URL, html.UnescapeString(m[1]))
	}
	bay = press(bay, "add field: rssi")
	mustContain(t, "next problem", bay, "is the whole answer of radio.scan", "write in: $radio.devices")
	bay = press(bay, "write in: $radio.devices")
	if strings.Contains(bay, `class="vs is-problem"`) {
		t.Errorf("fixed, it still has a problem:\n%s", bay)
	}
}

// A run that fails says which step and why in plain words, never a CUE path.
func TestComposerRunFailureIsReadable(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	form := url.Values{"d": {`{"s":[{"call":"rand.pick","with":{"in":[]},"as":"one"},{"give":"$one"}]}`}, "do": {"1"}}
	_, body, _ := fetch(t, "POST", srv.URL+"/routines/compose", form, true)
	mustContain(t, "can't run", body, `class="vs is-problem"`, "there is nothing to pick from")
	if strings.Contains(body, "#Manifest") || strings.Contains(body, "steps.0") {
		t.Errorf("raw internals shown:\n%s", bayOf(t, body))
	}
}

// A step that gets an empty list when it runs stops cleanly, and says so at that step.
func TestComposerRunStopsCleanly(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	form := url.Values{"d": {`{"s":[{"call":"list.where","with":{"in":[{"a":1}],"field":"a","op":">","value":5},"as":"none"},{"call":"rand.pick","with":{"in":"$none.items"},"as":"one"},{"give":"$one"}]}`}, "do": {"1"}}
	_, body, _ := fetch(t, "POST", srv.URL+"/routines/compose", form, true)
	mustContain(t, "stopped", body, "Stopped at step 2 (1 call ran)", `class="vs is-failed"`, "there is nothing to pick from")
	if strings.Contains(body, "#Manifest") || strings.Contains(body, "steps.1") {
		t.Errorf("raw internals shown:\n%s", bayOf(t, body))
	}
}

// A threshold is any number typed on the pad: list.where's value takes a number among other
// things, and the pad is there for it, so "over 87 % full" needs no preset.
func TestThresholdTypedOnThePad(t *testing.T) {
	srv, _ := setup(t, false, Options{Routines: []string{t.TempDir()}})
	d := `{"s":[{"as":"volumes","call":"volume.list"},{"as":"full","call":"list.where","with":{"field":"percent","op":">"}}]}`
	bay := get(t, srv.URL, "/routines/compose?d="+url.QueryEscape(d)+"&sel=1&f=with.value&tv=87")
	mustContain(t, "pad for the threshold", bay, `class="vs-pad"`)
	m := regexp.MustCompile(`href="(/routines/compose\?[^"]*op=set[^"]*)"`).FindStringSubmatch(bay)
	if m == nil {
		t.Fatalf("no Set for the typed number:\n%s", bay)
	}
	after := html.UnescapeString(get(t, srv.URL, html.UnescapeString(m[1])))
	if !strings.Contains(after, `%22value%22%3A87%7D`) { // {"value":87}: a number, not text
		t.Errorf("87 not set as the threshold:\n%s", after)
	}
}

// A routine's steps open from Each routine; a routine it runs reads {…}, and a tap opens
// its steps in place, read only, and its brace closes them again.
func TestComposerOpensRoutinesInside(t *testing.T) {
	tonight := `name: "tonight", title: "Tonight", place: "station", steps: [{run: "watching", title: "Watching", as: "watching"}, {call: "media.latest", title: "New", as: "new"}]`
	watching := `name: "watching", title: "Watching", steps: [{call: "session.list", title: "Playing", as: "playing"}]`
	srv, _ := setup(t, false, Options{}, "tonight.cue", tonight, "watching.cue", watching)
	u := srv.URL
	list := get(t, u, "/routines/routines")
	m := regexp.MustCompile(`<a class="press inside" href="([^"]+)"[^>]*aria-label="The steps of Tonight"`).FindStringSubmatch(list)
	if m == nil {
		t.Fatalf("no Steps for Tonight in\n%s", list)
	}
	bay := get(t, u, html.UnescapeString(m[1]))
	mustContain(t, "its steps", bay, ">watching<", "media.")
	bay = get(t, u, part(t, bay, "open", "{…}"))
	mustContain(t, "opened", bay, `<span class="cmp-part name hue-`, `inner">playing<`, `aria-label="Close its steps"`)
	if strings.Contains(bay, `>{…}<`) {
		t.Error("still closed")
	}
	bay = get(t, u, part(t, bay, "brace", "}"))
	mustContain(t, "closed again", bay, ">{…}<")

	// Picked, it says what it is, with a press to open it.
	bay = get(t, u, part(t, bay, "name", "watching"))
	mustContain(t, "picked", bay, "Watching", ">Open its steps<")
}
