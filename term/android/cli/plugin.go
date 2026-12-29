package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const pluginHelp = "boldly plugin                 your plugins, and any that have a problem\n" +
	"boldly plugin new <name>      a small working one to start from\n" +
	"boldly plugin edit <name>     change it in your EDITOR (vim; EDITOR=boldly for the touch editor)\n" +
	"boldly plugin check <name>    does its manifest read right?\n" +
	"boldly plugin try <name> [verb] a=b   run it here, before Boldly sees it\n" +
	"boldly plugin on <name>       Boldly shows what it can do and asks\n" +
	"\n" + dim + "A plugin is a script in ~/boldly/plugins: asked `manifest` it prints what it\n" +
	"offers (CUE or JSON); otherwise it reads one call as JSON on stdin and answers\n" +
	"with JSON. Exit 75 means away. Changing it turns it off until you look again." + reset + "\n"

// next prints the step after this one, dim, so the first plugin is a walk
// through real commands rather than a wizard.
func next(cmd, why string) {
	fmt.Printf("%snext: %s%s%s  %s%s\n", dim, reset+bold, cmd, reset+dim, why, reset)
}

func plugin(a []string) {
	sub, name := "list", ""
	if len(a) > 0 {
		sub = a[0]
	}
	if len(a) > 1 {
		name = a[1]
	}
	if sub != "list" && sub != "help" && name == "" {
		fail("which plugin? for example: boldly plugin " + sub + " hello")
	}
	switch sub {
	case "help", "-h", "--help":
		fmt.Print(pluginHelp)
	case "list":
		var r struct {
			Dir     string `json:"dir"`
			Plugins []struct {
				Name     string `json:"name"`
				Manifest string `json:"manifest"`
			} `json:"plugins"`
			Problems []struct{ Name, Problem string } `json:"problems"`
		}
		json.Unmarshal(ask(map[string]any{"op": "plugin.list"}).Raw, &r)
		if asJSON {
			b, _ := json.Marshal(r)
			fmt.Println(string(b))
			return
		}
		if len(r.Plugins)+len(r.Problems) == 0 {
			fmt.Println("No plugins yet. They're scripts in " + r.Dir + ".")
			next("boldly plugin new hello", "writes a small one that works")
			return
		}
		for _, p := range r.Plugins {
			fmt.Printf("%s●%s %s\n", colour(p.Name), reset, p.Name)
		}
		for _, p := range r.Problems {
			fmt.Printf("%s●%s %s %s%s%s\n", red, reset, p.Name, dim, p.Problem, reset)
		}
	case "new":
		r := ask(map[string]any{"op": "plugin.new", "name": name})
		var p struct{ Path string }
		json.Unmarshal(r.Raw, &p)
		fmt.Printf("%s●%s %s is at %s\n", colour(name), reset, name, p.Path)
		fmt.Printf("%sIt's a short shell script: read it with cat, it explains itself.%s\n", dim, reset)
		next("boldly plugin try "+name, "runs it here")
	case "edit":
		// Your EDITOR (vim here, unless you change it); EDITOR=boldly for the touch editor.
		if ed := os.Getenv("EDITOR"); ed != "" && ed != "boldly" {
			if bin, err := exec.LookPath(ed); err == nil {
				f := filepath.Join(os.Getenv("HOME"), "boldly", "plugins", name)
				if _, err := os.Stat(f); err != nil {
					fail("No plugin called " + name + ". Make one: boldly plugin new " + name)
				}
				syscall.Exec(bin, []string{ed, f}, os.Environ())
			}
		}
		ask(map[string]any{"op": "plugin.edit", "name": name})
	case "check":
		r := ask(map[string]any{"op": "plugin.check", "name": name})
		var m struct{ Manifest string }
		json.Unmarshal(r.Raw, &m)
		fmt.Print(paint(m.Manifest))
		fmt.Printf("%s●%s %s reads right\n", colour("phone"), reset, name)
		next("boldly plugin on "+name, "Boldly shows what it can do and asks")
	case "try":
		verb, rest := "", a[2:]
		if len(rest) > 0 && !contains(rest[0], '=') {
			verb, rest = rest[0], rest[1:]
		}
		if verb == "" {
			verb = firstVerb(name)
		}
		params := parse(rest)
		stdinParams(params)
		r := ask(map[string]any{"op": "plugin.try", "name": name, "verb": verb, "params": params})
		var res struct{ Result string }
		json.Unmarshal(r.Raw, &res)
		if asJSON {
			fmt.Println(res.Result)
			return
		}
		show(colour(name), json.RawMessage(res.Result), "")
		next("boldly plugin edit "+name, "change a line, then try it again; or boldly plugin on "+name)
	case "on":
		ask(map[string]any{"op": "plugin.on", "name": name})
		fmt.Printf("%s●%s %s is on. Its capabilities are in the list now: boldly %s\n", colour(name), reset, name, name)
	default:
		fmt.Print(pluginHelp)
	}
}

func contains(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}

// firstVerb reads the verb a plugin offers first, so try needs only its name.
func firstVerb(name string) string {
	r := ask(map[string]any{"op": "plugin.check", "name": name})
	var m struct{ Manifest string }
	json.Unmarshal(r.Raw, &m)
	if v := verbIn(m.Manifest); v != "" {
		return v
	}
	fail("say which verb: boldly plugin try " + name + " <verb>")
	return ""
}
