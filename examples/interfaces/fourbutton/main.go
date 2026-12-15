// Command fourbutton is Boldly on a device with a 128×64 screen and four buttons (up, down,
// OK, back): eight lines of 21 letters, one cursor, nothing typed. It draws the screen on
// the terminal, and reads the buttons as lines (u, d, o, b), so no hardware is needed.
//
// Everything goes through what Boldly answers: the plants as rows from look, an action
// opened into what it is made of, and a try before anything is done, because on four
// buttons a press in the wrong place is easy and the screen is the only place to say so.
//
//	boldly -plugins examples/plugins -routines examples/routines serve &
//	go run ./examples/interfaces/fourbutton
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/casaide/boldly/examples/interfaces/boldly"
	"github.com/casaide/boldly/view"
)

const cols, rows = 21, 8 // 128×64 in a 6×8 font

func main() {
	url := flag.String("url", "http://127.0.0.1:8787", "where boldly serve answers")
	look := flag.String("look", "plant.list", "the read on the home screen")
	flag.Parse()
	if err := run(boldly.Client{URL: *url}, *look, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// A menu is one screen: a title, and rows the cursor moves over.
type menu struct {
	title  string
	rows   []row
	cursor int
}

type row struct {
	text string
	ok   func() *menu // what OK opens; nil stays
}

func run(c boldly.Client, look string, in io.Reader, out io.Writer) error {
	var stack []*menu
	var home func() *menu
	tryMenu := func(title, name string, args map[string]any) *menu {
		t, err := c.Try(name, args)
		if err != nil {
			return &menu{title: "CAN'T", rows: []row{{text: err.Error()}}}
		}
		m := &menu{title: "WOULD"}
		for _, h := range t.Held {
			m.rows = append(m.rows, row{text: h.Would()})
		}
		if len(t.Held) == 0 {
			m.rows = append(m.rows, row{text: "nothing: it reads"})
			return m
		}
		doIt := func() *menu {
			if err := c.Run(name, args); err != nil {
				return &menu{title: "FAILED", rows: []row{{text: err.Error()}}}
			}
			stack = stack[:0]
			return home()
		}
		m.rows = append(m.rows, row{text: "OK: " + title, ok: doIt}, row{text: "BACK: leave it"})
		m.cursor = len(m.rows) - 2
		return m
	}
	home = func() *menu {
		v, err := c.Look(look, nil)
		if err != nil {
			return &menu{title: "CAN'T", rows: []row{{text: err.Error()}}}
		}
		m := &menu{title: v.Heading}
		for _, it := range v.List.Items {
			m.rows = append(m.rows, row{text: mark(it.State) + fit(it.Label, 11) + " " + it.Value, ok: func() *menu {
				sub := &menu{title: it.Label, rows: []row{{text: it.Sub}, {text: it.Value}}}
				for _, b := range it.Actions {
					sub.rows = append(sub.rows, row{text: "› " + b.Label, ok: func() *menu { return tryMenu(b.Label, b.Verb, boldly.Args(b)) }})
				}
				sub.cursor = len(sub.rows) - 1
				return sub
			}})
		}
		all, _ := c.Actions()
		for _, a := range boldly.Acts(all) {
			m.rows = append(m.rows, row{text: "» " + a.Title, ok: func() *menu {
				o, err := c.Open(a.Name)
				if err != nil {
					return &menu{title: "CAN'T", rows: []row{{text: err.Error()}}}
				}
				sub := &menu{title: a.Title, rows: []row{{text: "made of:"}}}
				for _, r := range o.Runs {
					sub.rows = append(sub.rows, row{text: "  " + r})
				}
				sub.rows = append(sub.rows, row{text: "› Try it", ok: func() *menu { return tryMenu("do it", a.Name, nil) }})
				sub.cursor = len(sub.rows) - 1
				return sub
			}})
		}
		return m
	}
	stack = append(stack, home())
	draw(out, stack[len(stack)-1])
	keys := bufio.NewScanner(in)
	for keys.Scan() {
		m := stack[len(stack)-1]
		switch strings.TrimSpace(keys.Text()) {
		case "u":
			m.cursor = max(m.cursor-1, 0)
		case "d":
			m.cursor = min(m.cursor+1, len(m.rows)-1)
		case "o":
			if len(m.rows) > 0 && m.rows[m.cursor].ok != nil {
				next := m.rows[m.cursor].ok()
				stack = append(stack, next)
			}
		case "b":
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case "q":
			return nil
		}
		draw(out, stack[len(stack)-1])
	}
	return keys.Err()
}

// draw is the screen: the title inverted, then the rows around the cursor.
func draw(w io.Writer, m *menu) {
	fmt.Fprintln(w, "┌"+strings.Repeat("─", cols)+"┐")
	fmt.Fprintln(w, "│\x1b[7m"+fit(strings.ToUpper(m.title), cols)+"\x1b[0m│")
	top := max(0, min(m.cursor-(rows-2), len(m.rows)-(rows-1)))
	for i := top; i < top+rows-1; i++ {
		line := ""
		if i < len(m.rows) {
			line = " " + m.rows[i].text
			if i == m.cursor {
				line = ">" + m.rows[i].text
			}
		}
		fmt.Fprintln(w, "│"+fit(line, cols)+"│")
	}
	fmt.Fprintln(w, "└"+strings.Repeat("─", cols)+"┘")
	fmt.Fprintln(w, "  u ▲   d ▼   o OK   b ◄")
}

// mark is a state in one letter, for a screen with no colour.
func mark(s view.State) string {
	switch s {
	case view.StateWarn:
		return "!"
	case view.StateCrit:
		return "‼"
	}
	return " "
}

// fit is s cut or padded to n letters.
func fit(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s + strings.Repeat(" ", n-len(r))
}
