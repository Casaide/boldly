// Command demo records the README's terminal pictures: it builds boldly and the example
// client, runs each scene's commands from the repo root over the plants example (on copies,
// so nothing in the repo changes), and draws what they printed as an SVG terminal in docs/.
// Run from the repo root: go run ./scripts/demo
package main

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type scene struct {
	name, title string
	cmds        []string
}

var scenes = []scene{
	{"demo-hello", "hello, lamp", []string{
		`boldly list lamp`,
		`boldly try lamp.switch '{"on": true}'`,
		`boldly save "Lamp on" 'lamp.switch on: true'`,
		`boldly run lamp-on`,
		`boldly run lamp.get`,
	}},
	{"demo-open", "what there is, and what it's made of", []string{
		`boldly list plants`,
		`boldly open water-dry`,
	}},
	{"demo-try", "try, then run", []string{
		`boldly try water-dry`,
		`boldly run water-dry`,
		`boldly try water-dry`,
	}},
	{"demo-save", "a row saved as a new action", []string{
		`boldly save "Dry ones" 'all = plant.list › list.where in: $all.plants field: moisture op: "<" value: 30'`,
		`boldly open dry-ones`,
	}},
	{"demo-client", "an interface of your own", []string{
		`go run ./examples/client`,
	}},
	{"demo-fourbutton", "four buttons and a 128×64 screen: down to the routine, OK, OK", []string{
		`go run ./examples/interfaces/fourbutton`,
	}},
	{"demo-voice", "a speaker, and a yes", []string{
		`go run ./examples/interfaces/voice -quiet`,
	}},
	{"demo-terminal", "a shell script, the one with a keyboard", []string{
		`examples/interfaces/terminal/boldly.sh look plant.list`,
		`examples/interfaces/terminal/boldly.sh save "Water again" "$(examples/interfaces/terminal/boldly.sh open water-dry)"`,
		`examples/interfaces/terminal/boldly.sh list | grep water`,
	}},
}

// serving are the scenes boldly serve runs through.
var serving = map[string]bool{"demo-client": true, "demo-fourbutton": true, "demo-voice": true, "demo-terminal": true}

// frames is how many of a screen's last drawings a scene shows, side by side.
var frames = map[string]int{"demo-fourbutton": 3}

// frameLines is one drawing of the four-button screen: its box and the buttons under it.
const frameLines = 11

// A plain terminal: no palette of our own.
const (
	void  = "#0D1117"
	bar   = "#161B22"
	rule  = "#30363D"
	prose = "#E6EDF3"
	dim   = "#8B949E"
)

var ansi = []string{"#484F58", "#FF7B72", "#3FB950", "#D29922", "#58A6FF", "#BC8CFF", "#39C5CF", prose}

// input is what a scene's command reads, typed as if by a person.
var input = map[string]string{
	"go run ./examples/client":                  "2\ny\n",
	"go run ./examples/interfaces/fourbutton":   "d\nd\nd\no\no\n",
	"go run ./examples/interfaces/voice -quiet": "yes\n",
}

func main() {
	bin, err := os.MkdirTemp("", "boldly-demo")
	must(err)
	defer os.RemoveAll(bin)
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "boldly"), "./cmd/boldly")
	build.Stderr = os.Stderr
	must(build.Run())
	for _, s := range scenes {
		// every scene starts with dry basil and only the example routine (hello: just the lamp)
		state, routines := filepath.Join(bin, "state-"+s.name), filepath.Join(bin, "routines-"+s.name)
		must(os.MkdirAll(state, 0o755))
		must(os.MkdirAll(routines, 0o755))
		plugins := "examples/plugins"
		if s.name == "demo-hello" {
			plugins = "examples/hello" // the lamp on its own, as the README's first lines set it up
		} else {
			b, err := os.ReadFile("examples/routines/water-dry.cue")
			must(err)
			must(os.WriteFile(filepath.Join(routines, "water-dry.cue"), b, 0o644))
		}
		env := append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "FORCE_COLOR=1", "TMPDIR="+state,
			"SUBROUTINE_PLUGINS="+plugins, "BOLDLY_ROUTINES="+routines, "BOLDLY_LISTEN=127.0.0.1:8787")
		var srv *exec.Cmd
		if serving[s.name] {
			srv = exec.Command(filepath.Join(bin, "boldly"), "serve")
			srv.Env = env
			must(srv.Start())
			time.Sleep(time.Second)
		}
		var lines []string
		for i, c := range s.cmds {
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, "\x1b[2m$ \x1b[0m\x1b[1m"+c+"\x1b[0m")
			cmd := exec.Command("sh", "-c", c)
			cmd.Env = env
			cmd.Stdin = strings.NewReader(input[c])
			out, _ := cmd.CombinedOutput()
			if n := frames[s.name]; n > 0 {
				out = beside(string(out), n)
			}
			for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
				lines = append(lines, wrap(l)...)
			}
		}
		if srv != nil {
			srv.Process.Kill()
			srv.Wait()
		}
		svg := draw(s.title, lines)
		must(os.WriteFile(filepath.Join("docs", s.name+".svg"), []byte(svg), 0o644))
		fmt.Println("docs/" + s.name + ".svg")
	}
}

// beside lays the last n drawings of a screen next to each other, as presses move it on.
func beside(out string, n int) []byte {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	lines = lines[max(0, len(lines)-n*frameLines):]
	var b strings.Builder
	for i := range frameLines {
		for f := 0; f*frameLines+i < len(lines); f++ {
			if f > 0 {
				b.WriteString("     ")
			}
			l := lines[f*frameLines+i]
			b.WriteString(l + strings.Repeat(" ", max(0, 23-len([]rune(sgr.ReplaceAllString(l, ""))))))
		}
		b.WriteString("\n")
	}
	return []byte(b.String())
}

// wrap breaks a long pseudo-code line at its › joins, so a picture stays readable.
func wrap(l string) []string {
	const width = 120
	visible := func(s string) int { return len([]rune(sgr.ReplaceAllString(s, ""))) }
	if visible(l) <= width {
		return []string{l}
	}
	seps := joinRE.FindAllStringIndex(l, -1)
	if len(seps) == 0 {
		return []string{l}
	}
	var out []string
	start, cut := 0, -1 // cut: the end of the last join that still fit
	for _, m := range seps {
		if visible(l[start:m[0]]) > width && cut > start {
			out = append(out, strings.TrimRight(l[start:cut], " "))
			l = l[:cut] + "    " + l[cut:]
			start = cut
			// indices after the insert shift by 4
			for i := range seps {
				if seps[i][0] >= cut {
					seps[i][0] += 4
					seps[i][1] += 4
				}
			}
			m = []int{m[0] + 4, m[1] + 4}
		}
		cut = m[1]
	}
	if visible(l[start:]) > width && cut > start {
		out = append(out, strings.TrimRight(l[start:cut], " "))
		start = cut
		l = l[:cut] + "    " + l[cut:]
	}
	return append(out, l[start:])
}

// joinRE is one › join, with whatever colour codes surround it.
var joinRE = regexp.MustCompile(`(?:\x1b\[[0-9;]*m)*›(?:\x1b\[[0-9;]*m)* `)

type run struct {
	text, fg    string
	bold, faint bool
}

var sgr = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

func parse(line string) []run {
	var out []run
	st := run{}
	last := 0
	for _, m := range sgr.FindAllStringSubmatchIndex(line, -1) {
		if m[0] > last {
			r := st
			r.text = line[last:m[0]]
			out = append(out, r)
		}
		last = m[1]
		codes := strings.Split(line[m[2]:m[3]], ";")
		for i := 0; i < len(codes); i++ {
			n, _ := strconv.Atoi(codes[i])
			switch {
			case n == 0:
				st = run{}
			case n == 1, n == 7: // inverse, a screen's title, shown bold
				st.bold = true
			case n == 2:
				st.faint = true
			case n == 22:
				st.bold, st.faint = false, false
			case n == 39:
				st.fg = ""
			case n >= 30 && n <= 37:
				st.fg = ansi[n-30]
			case n >= 90 && n <= 97:
				st.fg = ansi[n-90]
			case n == 38 && i+2 < len(codes) && codes[i+1] == "5":
				i += 2
			}
		}
	}
	if last < len(line) {
		r := st
		r.text = line[last:]
		out = append(out, r)
	}
	return out
}

const (
	charW = 8.43
	lineH = 19.0
	pad   = 18.0
	top   = 34.0
)

func draw(title string, lines []string) string {
	cols := 60
	for _, l := range lines {
		if n := len([]rune(sgr.ReplaceAllString(l, ""))); n > cols {
			cols = n
		}
	}
	w := float64(cols)*charW + 2*pad
	h := top + pad + float64(len(lines))*lineH
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">`+"\n", w, h, w, h, html.EscapeString(title))
	fmt.Fprintf(&b, "<style>text{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,'DejaVu Sans Mono',monospace;font-size:14px;white-space:pre}.l{opacity:0;animation:in .25s ease-out forwards}@keyframes in{to{opacity:1}}@media (prefers-reduced-motion:reduce){.l{animation:none;opacity:1}}</style>\n")
	fmt.Fprintf(&b, `<rect width="%.0f" height="%.0f" rx="10" fill="%s" stroke="%s"/>`+"\n", w, h, void, rule)
	// title bar, with three grey dots
	fmt.Fprintf(&b, `<path d="M0 10 A10 10 0 0 1 10 0 H%.0f A10 10 0 0 1 %.0f 10 V24 H0 Z" fill="%s"/>`+"\n", w-10, w, bar)
	for i := range 3 {
		fmt.Fprintf(&b, `<circle cx="%d" cy="12" r="5" fill="%s"/>`+"\n", 16+i*16, rule)
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="16.5" fill="%s" text-anchor="middle" style="font-size:12px">%s</text>`+"\n", w/2, dim, html.EscapeString(title))
	delay := 0.0
	for i, l := range lines {
		y := top + pad + float64(i)*lineH - 5
		if strings.HasPrefix(l, "\x1b[2m$ ") {
			delay += 0.6
		} else {
			delay += 0.05
		}
		fmt.Fprintf(&b, `<text class="l" style="animation-delay:%.2fs" x="%.0f" y="%.1f" xml:space="preserve">`, delay, pad, y)
		for _, r := range parse(l) {
			fg := prose
			if r.fg != "" {
				fg = r.fg
			}
			attrs := fmt.Sprintf(` fill="%s"`, fg)
			if r.bold {
				attrs += ` font-weight="700"`
			}
			if r.faint {
				attrs += ` fill-opacity="0.6"`
			}
			fmt.Fprintf(&b, `<tspan%s>%s</tspan>`, attrs, html.EscapeString(r.text))
		}
		b.WriteString("</text>\n")
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
