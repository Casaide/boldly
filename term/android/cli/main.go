// Command boldly lists and runs Boldly's capabilities from Boldly Terminal.
//
// It talks to the Terminal app over an abstract socket named in
// BOLDLY_SOCK; the app relays to Boldly's engine. One JSON line each way.
//
//	boldly                     list everything, grouped by where it comes from
//	boldly list torch          list what matches
//	boldly torch.set on=true   run one (values are JSON, else text)
//	boldly try torch.set on=true   show what it would do, without doing acts
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/signal"
	"sort"
	"strings"
	"time"
)

type cap struct {
	Name    string            `json:"name"`
	Source  string            `json:"source"`
	Kind    string            `json:"kind"`
	Group   string            `json:"group"`
	GTitle  string            `json:"groupTitle"`
	Colour  string            `json:"colour"`
	Title   string            `json:"title"`
	Summary string            `json:"summary"`
	Tier    string            `json:"tier"`
	Params  map[string]string `json:"params"`
}

type reply struct {
	OK      *bool  `json:"ok"`
	Error   string `json:"error"`
	Missing bool   `json:"missing"`
	Old     bool   `json:"old"`
	Denied  bool   `json:"denied"`
	Caps    []cap  `json:"caps"`
	Steps   []struct {
		Step   string `json:"step"`
		OK     bool   `json:"ok"`
		Detail string `json:"detail"`
	} `json:"steps"`
	Result json.RawMessage `json:"result"`
	Held   json.RawMessage `json:"held"`
	Raw    []byte          `json:"-"`
	Out    string          `json:"out"`
	Code   int             `json:"code"`
	Link   string          `json:"link"`
}

const reset, dim, bold, red = "\033[0m", "\033[2m", "\033[1m", "\033[31m"

// Each plugin keeps one colour from the terminal's palette.
var colours = []string{"\033[34m", "\033[35m", "\033[36m", "\033[33m", "\033[32m"}

// hex turns Boldly's "#RRGGBB" into a terminal colour.
func hex(h, fallback string) string {
	var r, g, b int
	if _, err := fmt.Sscanf(strings.TrimPrefix(h, "#"), "%02x%02x%02x", &r, &g, &b); err != nil {
		return fallback
	}
	return fmt.Sprintf("\033[38;2;%d;%d;%dm", r, g, b)
}

func colour(plugin string) string {
	if plugin == "phone" {
		return colours[0]
	}
	h := 0
	for _, r := range plugin {
		h = h*31 + int(r)
	}
	if h < 0 {
		h = -h
	}
	return colours[1+h%(len(colours)-1)]
}

// askRaw sends one request to Terminal and gives back its answer line, as it came.
func askRaw(req map[string]any) []byte {
	name := os.Getenv("BOLDLY_SOCK")
	if name == "" {
		fail("boldly only works inside Boldly Terminal")
	}
	c, err := net.Dial("unix", "@"+name)
	if err != nil {
		fail("Terminal isn't answering. Close this shell and open a new one")
	}
	defer c.Close()
	b, _ := json.Marshal(req)
	c.Write(append(b, '\n'))
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		fail("Terminal closed the connection")
	}
	return line
}

func ask(req map[string]any) reply {
	line := askRaw(req)
	var r reply
	if json.Unmarshal(line, &r) != nil {
		fail("Terminal sent something I can't read")
	}
	r.Raw = line
	switch {
	case r.Missing:
		fail("Boldly isn't installed on this phone. Install Boldly to use capabilities")
	case r.Old:
		fail("Boldly is too old for this. Update Boldly to use capabilities")
	case r.Denied:
		failCode("Not allowed: "+or(r.Error, "you said no"), 77)
	case r.Error == "away":
		failCode("That app is away. Open it, then try again", 75)
	case r.Error != "" || (r.OK != nil && !*r.OK):
		fail(or(r.Error, "Boldly said no without a reason. Run boldly doctor and send a screenshot"))
	}
	return r
}

const newHelp = "\033[1mWrite a plugin\033[0m: a script that gives Boldly new capabilities\n" +
	"  boldly plugin new hello      \033[2ma small working one, in ~/boldly/plugins\033[0m\n" +
	"  boldly plugin try hello      \033[2mrun it here\033[0m\n" +
	"  boldly plugin on hello       \033[2mBoldly asks, then it's in Capabilities\033[0m\n" +
	"\033[2mSave one capability with its values: boldly save torch-on torch.set on=true\033[0m\n"

// save stores one step as a routine of yours; Boldly asks first.
func save(name, call string, args []string) {
	r := ask(map[string]any{"op": "save", "name": name, "title": name, "glyph": "spark", "cause": "terminal",
		"steps": []any{map[string]any{"call": call, "with": parse(args)}}})
	_ = r
	fmt.Printf("%s●%s saved. Run it with %sboldly %s%s\n", colour("phone"), reset, bold, name, reset)
}

// doctor prints each step of reaching Boldly, so one screenshot shows what broke.
func doctor() {
	r := ask(map[string]any{"op": "doctor"})
	for _, s := range r.Steps {
		mark := "\033[32m●" + reset
		if !s.OK {
			mark = red + "●" + reset
		}
		fmt.Printf("%s %-18s %s%s%s\n", mark, s.Step, dim, s.Detail, reset)
	}
}

func list(filter string) {
	r := ask(map[string]any{"op": "list"})
	for _, c := range r.Caps {
		if c.Name == filter {
			run("run", c.Name, nil)
			return
		}
	}
	groups := map[string][]cap{}
	hues := map[string]string{}
	var order []string
	for _, c := range r.Caps {
		g := or(c.GTitle, c.Source)
		if c.Kind == "routine" && c.GTitle == "" {
			g = "Yours"
		}
		if filter != "" && !strings.Contains(strings.ToLower(g+" "+c.Name+" "+c.Title+" "+c.Summary), strings.ToLower(filter)) {
			continue
		}
		if _, ok := hues[g]; !ok {
			hues[g] = hex(c.Colour, colour(g))
			order = append(order, g)
		}
		groups[g] = append(groups[g], c)
	}
	if len(groups) == 0 {
		fmt.Println(dim + "Nothing matches." + reset)
		return
	}
	// Boldly's own order and colours, so both apps match.
	for _, n := range order {
		col := hues[n]
		fmt.Printf("%s%s%s%s\n", col, bold, strings.ToUpper(n), reset)
		for _, c := range groups[n] {
			fmt.Printf("  %s●%s %-20s %sboldly %s%s%s\n", col, reset, or(c.Title, c.Name), dim, c.Name, args(c.Params), reset)
		}
	}
	fmt.Println(dim + "Run one by typing its line. boldly try <name> shows what it would do first." + reset)
}

// args shows what a capability needs, as name=… after its name.
func args(p map[string]string) string {
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(" " + k + "=…")
	}
	return b.String()
}

// watch starts a stream (Helm's watch/take/stop), prints what each take
// brings until ^C, then stops it.
func watch(group string, args []string) {
	params := parse(args)
	ask(map[string]any{"op": "run", "name": group + ".watch", "params": params, "cause": "terminal"})
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	fmt.Println(dim + "Watching " + group + ". ^C stops." + reset)
	col := colour("phone")
	for {
		select {
		case <-stop:
			ask(map[string]any{"op": "run", "name": group + ".stop", "params": map[string]any{}, "cause": "terminal"})
			fmt.Println(dim + "Stopped." + reset)
			return
		case <-time.After(400 * time.Millisecond):
			r := ask(map[string]any{"op": "run", "name": group + ".take", "params": map[string]any{}, "cause": "terminal"})
			if len(r.Result) > 0 && string(r.Result) != "null" && string(r.Result) != "[]" && string(r.Result) != "{}" {
				show(col, r.Result, "")
			}
		}
	}
}

func parse(args []string) map[string]any {
	params := map[string]any{}
	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			fail("give values as name=value, for example on=true")
		}
		var x any
		if json.Unmarshal([]byte(v), &x) != nil {
			x = v
		}
		params[k] = x
	}
	return params
}

func run(op, name string, args []string) {
	params := parse(args)
	stdinParams(params)
	req := map[string]any{"op": op, "name": name, "params": params}
	if op == "run" {
		req["cause"] = "terminal"
	}
	r := ask(req)
	if asJSON {
		out := map[string]any{"result": r.Result}
		if len(r.Held) > 0 && string(r.Held) != "null" {
			out["held"] = r.Held
		}
		if len(r.Result) == 0 {
			out["result"] = nil
		}
		b, _ := json.Marshal(out)
		fmt.Println(string(b))
		return
	}
	col := colour("phone")
	show(col, r.Result, "")
	if len(r.Held) > 0 && string(r.Held) != "null" && string(r.Held) != "[]" {
		fmt.Println(dim + "Would also do, if you run it:" + reset)
		var held []struct {
			Name   string         `json:"name"`
			Params map[string]any `json:"params"`
		}
		json.Unmarshal(r.Held, &held)
		for _, h := range held {
			var b strings.Builder
			for k, v := range h.Params {
				j, _ := json.Marshal(v)
				b.WriteString(" " + k + "=" + plain(v, j))
			}
			fmt.Printf("  \033[33m●%s %s%s\n", reset, h.Name, b.String())
		}
	}
}

// show prints a result as plain lines: text as is, objects as name: value.
func show(col string, raw json.RawMessage, indent string) {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil || v == nil {
		fmt.Printf("%s●%s done\n", col, reset)
		return
	}
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b, _ := json.Marshal(x[k])
			if _, nested := x[k].(map[string]any); nested {
				fmt.Printf("%s%s%s%s\n", indent, col, k, reset)
				show(col, b, indent+"  ")
				continue
			}
			fmt.Printf("%s%s%s%s %s\n", indent, col, k, reset, plain(x[k], b))
		}
	case []any:
		for _, e := range x {
			b, _ := json.Marshal(e)
			fmt.Printf("%s%s●%s %s\n", indent, col, reset, plain(e, b))
		}
	default:
		b, _ := json.Marshal(x)
		fmt.Printf("%s%s●%s %s\n", indent, col, reset, plain(x, b))
	}
}

func plain(v any, b []byte) string {
	if s, ok := v.(string); ok {
		return s
	}
	return string(b)
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func fail(msg string) { failCode(msg, 1) }

func failCode(msg string, code int) {
	if st, err := os.Stderr.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == "" {
		msg = red + msg + reset
	}
	fmt.Fprintln(os.Stderr, msg)
	exit(code)
}

func main() {
	a := setup(os.Args[1:])
	defer exit(0)
	switch {
	case len(a) == 0:
		list("")
	case a[0] == "list":
		list(strings.Join(a[1:], " "))
	case a[0] == "help" || a[0] == "-h" || a[0] == "--help":
		fmt.Println("boldly                  what this phone can do\nboldly list <words>     find one\nboldly <name> a=b       run one\nboldly try <name> a=b   see what it would do first\nboldly apps              apps made from files, like the scanner\nboldly open|show|edit <app>   run it, read how it works, change it\nboldly copy <app> <new>  start your own from one\nboldly restore <app>     put an example back how it came\nboldly files             Boldly's own files: home, dock, theme, menu, widgets, routines\nboldly edit menu        change one in your EDITOR; Boldly checks it and asks first\nboldly undo             put back the last change to them\nboldly plugin            your plugins: scripts that add capabilities (boldly plugin help)\nboldly save <name> <capability> a=b   save it with its values, as yours\nboldly watch <group> a=b  live readings, e.g. boldly watch sensors sensors=magnet\nboldly doctor           check the link to Boldly, step by step\n\nIn scripts: --json prints JSON; a JSON object on stdin adds values;\nexit 0 done, 1 failed, 75 away, 77 not allowed. No colour unless it's a terminal.\n\nYour computers have their own command, named as you named them:\nmac                     a shell on it, in a new tab\nmac claude              open Claude Code there, or go back to it\nmac <command>           run one thing there, e.g. mac uptime")
	case a[0] == "watch" && len(a) > 1:
		watch(strings.TrimSuffix(a[1], ".watch"), a[2:])
	case a[0] == "edit" && len(a) > 1 && isFile(a[1]):
		editFile(a[1])
	case a[0] == "show" && len(a) > 1 && isFile(a[1]):
		showFile(a[1])
	case a[0] == "apps":
		apps()
	case a[0] == "open" && len(a) > 1:
		openApp(a[1])
	case a[0] == "show" && len(a) > 1:
		showApp(a[1])
	case a[0] == "files":
		files()
	case a[0] == "undo":
		ask(map[string]any{"op": "fundo", "cause": "terminal"})
		fmt.Println(colour("phone") + "●" + reset + " put back the last change")
	case a[0] == "edit" && len(a) > 1:
		editApp(a[1])
	case a[0] == "copy" && len(a) > 2:
		copyApp(a[1], a[2])
	case a[0] == "restore" && len(a) > 1:
		restoreApp(a[1])
	case a[0] == "new":
		fmt.Print(newHelp)
	case a[0] == "save" && len(a) > 2:
		save(a[1], a[2], a[3:])
	case a[0] == "delete" && len(a) > 1:
		ask(map[string]any{"op": "delete", "name": a[1], "cause": "terminal"})
		fmt.Println(colour("phone") + "●" + reset + " deleted " + a[1])
	case a[0] == "plugin" || a[0] == "plugins":
		plugin(a[1:])
	case a[0] == "place" && len(a) > 1:
		place(a[1], a[2:])
	case a[0] == "doctor":
		doctor()
	case a[0] == "try" && len(a) > 1:
		run("try", a[1], a[2:])
	case a[0] == "run" && len(a) > 1:
		run("run", a[1], a[2:])
	case !strings.Contains(a[0], ".") && len(a) == 1:
		list(a[0])
	default:
		run("run", a[0], a[1:])
	}
}
