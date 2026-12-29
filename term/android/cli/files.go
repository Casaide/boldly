package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Boldly's own files (home, dock, theme, menu, agents, widgets/<n>,
// routines/<n>): listed, read and changed through Boldly, which checks them
// and asks before it applies anything.

// settings are the bare names that mean a file, not an app.
var settings = map[string]bool{"home": true, "dock": true, "theme": true, "menu": true, "agents": true}

func isFile(arg string) bool {
	return settings[arg] || strings.Contains(arg, "/") || strings.HasSuffix(arg, ".cue") || strings.HasSuffix(arg, ".json")
}

func files() {
	var r struct {
		Dir   string `json:"dir"`
		Files []struct {
			Path     string `json:"path"`
			Size     int    `json:"size"`
			Writable bool   `json:"writable"`
			LeftOver bool   `json:"leftOver"`
		} `json:"files"`
	}
	json.Unmarshal(ask(map[string]any{"op": "folder"}).Raw, &r)
	if asJSON {
		b, _ := json.Marshal(r)
		fmt.Println(string(b))
		return
	}
	for _, f := range r.Files {
		note := ""
		if f.LeftOver {
			note = dim + "  old .json, the .cue is used" + reset
		} else if !f.Writable {
			note = dim + "  read only" + reset
		}
		fmt.Printf("%s●%s %s%s\n", colour(strings.SplitN(f.Path, "/", 2)[0]), reset, f.Path, note)
	}
	fmt.Printf("%sChange one: boldly edit menu  (or any path above)%s\n", dim, reset)
}

func read(path string) (string, string) {
	var f struct {
		Path, Text string
		Writable   bool
	}
	json.Unmarshal(ask(map[string]any{"op": "fread", "path": path}).Raw, &f)
	return f.Path, f.Text
}

func showFile(path string) {
	_, text := read(path)
	fmt.Print(paint(text))
}

// editFile opens the file in your EDITOR, then hands what you saved to Boldly,
// which checks it and asks before applying. If it doesn't read, you go back in.
func editFile(path string) {
	real, text := read(path)
	ed := os.Getenv("EDITOR")
	bin, err := exec.LookPath(ed)
	if ed == "" || ed == "boldly" || err != nil {
		fail("Set EDITOR (vim is here) to change Boldly's files from the shell")
	}
	tmp := filepath.Join(os.TempDir(), "boldly-edit", real)
	os.MkdirAll(filepath.Dir(tmp), 0o700)
	os.WriteFile(tmp, []byte(text), 0o600)
	defer os.Remove(tmp)
	for {
		c := exec.Command(bin, tmp)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		c.Run()
		b, _ := os.ReadFile(tmp)
		if string(b) == text {
			fmt.Println(dim + "No change." + reset)
			return
		}
		var r reply
		raw := askRaw(map[string]any{"op": "fwrite", "path": real, "text": string(b), "cause": "terminal"})
		json.Unmarshal(raw, &r)
		if r.OK != nil && *r.OK {
			fmt.Printf("%s●%s %s changed. Undo: boldly undo\n", colour("phone"), reset, real)
			return
		}
		fmt.Fprintf(os.Stderr, "%sBoldly didn't take it: %s%s\nPress Enter to fix it, or Ctrl-C to leave it.\n", red, or(r.Error, "no reason given"), reset)
		var s string
		fmt.Scanln(&s)
	}
}
