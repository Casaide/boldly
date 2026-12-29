package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Boldly's apps: whole things made from files (the scanner is the first example).

type app struct {
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	Colour  string   `json:"colour"`
	Example bool     `json:"example"`
	Edited  bool     `json:"edited"`
	Files   []string `json:"files"`
}

func appList() []app {
	r := ask(map[string]any{"op": "apps"})
	var out struct {
		Apps []app `json:"apps"`
	}
	json.Unmarshal(r.Raw, &out)
	return out.Apps
}

func apps() {
	list := appList()
	if len(list) == 0 {
		fmt.Println(dim + "No apps yet." + reset)
		return
	}
	for _, a := range list {
		col := hex(a.Colour, colours[0])
		tag := ""
		if a.Example {
			tag = dim + " example" + reset
		}
		if a.Edited {
			tag += dim + ", changed" + reset
		}
		fmt.Printf("  %s●%s %-18s%s %sboldly open %s%s\n", col, reset, or(a.Title, a.Name), tag, dim, a.Name, reset)
	}
	fmt.Println(dim + "See how one works: boldly show <name>. Start your own: boldly copy <name> <new-name>." + reset)
}

func find(name string) app {
	for _, a := range appList() {
		if a.Name == name {
			return a
		}
	}
	fail("There's no app called " + name + ". Type boldly apps to see them")
	return app{}
}

// show prints every file of an app, labelled, with JSON lightly coloured.
func showApp(name string) {
	a := find(name)
	col := hex(a.Colour, colours[0])
	fmt.Printf("%s%s%s%s  %s%d files%s\n", col, bold, strings.ToUpper(or(a.Title, a.Name)), reset, dim, len(a.Files), reset)
	for _, f := range a.Files {
		r := ask(map[string]any{"op": "read", "app": name, "path": f})
		var body struct {
			Text  string `json:"text"`
			About string `json:"about"`
		}
		json.Unmarshal(r.Raw, &body)
		fmt.Printf("\n%s● %s%s %s%s%s\n", col, f, reset, dim, or(body.About, about(f)), reset)
		fmt.Println(paint(body.Text))
	}
	fmt.Printf("\n%sChange it: boldly edit %s. Keep the original and make your own: boldly copy %s my-%s%s\n", dim, name, name, name, reset)
	if a.Example && a.Edited {
		fmt.Printf("%sYou've changed this example. Put it back: boldly restore %s%s\n", dim, name, reset)
	}
}

// about says in plain words what each kind of app file holds.
func about(f string) string {
	switch {
	case f == "app.json":
		return "title, icon, first screen and starting switches"
	case f == "live.json":
		return "where live readings come from, and how often"
	case f == "values.json":
		return "numbers and lists made from those readings"
	case strings.HasPrefix(f, "screens/"):
		return "one screen: its parts, tabs, live sources and effects"
	}
	return ""
}

func restoreApp(name string) {
	ask(map[string]any{"op": "restore", "app": name, "cause": "terminal"})
	fmt.Printf("%s●%s %s is back to how it came.\n", colours[0], reset, name)
}

// Code colours shared with Boldly's code view.
const (
	cKey = "\033[38;2;123;92;230m" // #7B5CE6
	cStr = "\033[38;2;30;159;111m" // #1E9F6F
	cNum = "\033[38;2;224;96;58m"  // #E0603A
)

func word(c byte) bool {
	return c == '_' || c == '#' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// paint colours JSON and CUE for reading, as Boldly's code view does.
func paint(s string) string {
	var b strings.Builder
	inStr, key := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case !inStr && c == '/' && i+1 < len(s) && s[i+1] == '/':
			j := strings.IndexByte(s[i:], '\n')
			if j < 0 {
				j = len(s) - i
			}
			b.WriteString(dim + "\033[3m" + s[i:i+j] + reset)
			i += j - 1
		case inStr:
			b.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else if c == '"' {
				inStr = false
				b.WriteString(reset)
			}
		case c == '"':
			j := strings.IndexByte(s[i+1:], '"')
			key = j >= 0 && strings.HasPrefix(strings.TrimLeft(s[i+1+j+1:], " "), ":")
			if key {
				b.WriteString(cKey)
			} else {
				b.WriteString(cStr)
			}
			b.WriteByte(c)
			inStr = true
		case word(c) && (i == 0 || !word(s[i-1])) && !(c >= '0' && c <= '9'):
			// A bare word: a CUE field name before ':', a value word, or plain.
			j := i
			for j < len(s) && word(s[j]) {
				j++
			}
			w, rest := s[i:j], strings.TrimLeft(s[j:], " ?!")
			switch {
			case strings.HasPrefix(rest, ":"):
				b.WriteString(cKey + w + reset)
			case w == "true" || w == "false" || w == "null":
				b.WriteString(cNum + w + reset)
			default:
				b.WriteString(w)
			}
			i = j - 1
		case (c >= '0' && c <= '9') || c == '-' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			j := i
			for j < len(s) && strings.IndexByte(",}] \n\t\r", s[j]) < 0 {
				j++
			}
			b.WriteString(cNum + s[i:j] + reset)
			i = j - 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func openApp(name string) {
	ask(map[string]any{"op": "open", "app": name})
	fmt.Println(dim + "Opened " + name + " in Boldly." + reset)
}

func copyApp(from, to string) {
	r := ask(map[string]any{"op": "copy", "app": from, "to": to, "cause": "terminal"})
	var out struct {
		Name string `json:"name"`
	}
	json.Unmarshal(r.Raw, &out)
	n := or(out.Name, to)
	fmt.Printf("%s●%s %s is yours now. Change it: %sboldly edit %s%s. Open it: %sboldly open %s%s\n", colours[0], reset, n, bold, n, reset, bold, n, reset)
}

// edit asks Terminal to open its editor on the app's files.
func editApp(name string) {
	ask(map[string]any{"op": "ui.edit", "app": name})
}

// verbIn finds the first verb name in a manifest, CUE or JSON: the first
// quoted key inside verbs.
func verbIn(m string) string {
	i := strings.Index(m, "verbs")
	if i < 0 {
		return ""
	}
	rest := m[i+5:]
	for {
		q := strings.IndexByte(rest, '"')
		if q < 0 {
			return ""
		}
		e := strings.IndexByte(rest[q+1:], '"')
		if e < 0 {
			return ""
		}
		w := rest[q+1 : q+1+e]
		after := strings.TrimLeft(rest[q+2+e:], " \t")
		if strings.HasPrefix(after, ":") && w != "" {
			return w
		}
		rest = rest[q+2+e:]
	}
}
