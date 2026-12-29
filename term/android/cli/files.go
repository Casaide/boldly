package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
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

// editFile opens the file in your EDITOR and hands each save (every :w) to
// Boldly straight away, which checks it and asks before applying, so nothing
// saved is lost if the app is closed or updated mid-edit. If an edit was cut
// off before, it asks whether to carry on from there. If Boldly doesn't take
// a save, you go back in to fix it.
func editFile(path string) {
	real, text := read(path)
	ed := os.Getenv("EDITOR")
	bin, err := exec.LookPath(ed)
	if ed == "" || ed == "boldly" || err != nil {
		fail("Set EDITOR (vim is here) to change Boldly's files from the shell")
	}
	tmp := filepath.Join(os.TempDir(), "boldly-edit", real)
	os.MkdirAll(filepath.Dir(tmp), 0o700)
	start := text
	// Before Boldly kept its own files as CUE, edits went to the .json copy;
	// JSON reads as CUE, so a cut-off edit there carries on here.
	from := tmp
	if old := strings.TrimSuffix(tmp, ".cue") + ".json"; old != tmp && mtime(tmp).IsZero() && !mtime(old).IsZero() {
		from = old
	}
	left, ok := leftOver(from, bin)
	if ok && left != text {
		if pick("Your last edit of "+real+" didn't reach Boldly.", "Carry on where you left off", "Start from the saved file") == 1 {
			start = left
		}
	}
	os.WriteFile(tmp, []byte(start), 0o600)
	if from != tmp {
		os.Remove(from)
	}
	for _, sw := range swaps(from) {
		os.Remove(sw)
	}
	for _, sw := range swaps(tmp) {
		os.Remove(sw)
	}
	sent := text
	for {
		p := &pusher{path: real, tmp: tmp, sent: sent}
		stop := p.watch()
		c := exec.Command(bin, tmp)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, realOut, os.Stderr
		c.Run()
		stop()
		sent = p.sent
		b, _ := os.ReadFile(tmp)
		if string(b) == sent {
			if sent == text {
				fmt.Println(dim + "No change." + reset)
			} else {
				fmt.Printf("%s●%s %s saved. Undo: boldly undo\n", colour("phone"), reset, real)
			}
			os.Remove(tmp)
			return
		}
		if p.push(string(b)) {
			fmt.Printf("%s●%s %s saved. Undo: boldly undo\n", colour("phone"), reset, real)
			os.Remove(tmp)
			return
		}
		fmt.Fprintf(os.Stderr, "%sBoldly didn't take it: %s%s\nPress Enter to fix it, or Ctrl-C to leave it.\n", red, or(p.err, "no reason given"), reset)
		var s string
		fmt.Scanln(&s)
	}
}

// pusher sends each save of tmp to Boldly while the editor is open.
type pusher struct {
	path, tmp, sent, err string
	mu                   sync.Mutex
}

func (p *pusher) push(text string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if text == p.sent {
		return true
	}
	var r reply
	json.Unmarshal(askRaw(map[string]any{"op": "fwrite", "path": p.path, "text": text, "cause": "terminal"}), &r)
	if r.OK != nil && *r.OK {
		p.sent, p.err = text, ""
		return true
	}
	p.err = r.Error
	return false
}

// watch pushes whenever the file's time changes; the returned func stops it.
func (p *pusher) watch() func() {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		last := mtime(p.tmp)
		for {
			select {
			case <-done:
				return
			case <-time.After(400 * time.Millisecond):
			}
			if t := mtime(p.tmp); !t.Equal(last) {
				last = t
				if b, err := os.ReadFile(p.tmp); err == nil {
					p.push(string(b))
				}
			}
		}
	}()
	return func() { close(done); wg.Wait() }
}

func mtime(f string) time.Time {
	st, err := os.Stat(f)
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// swaps lists vim's swap files for f (.f.swp, .f.swo...).
func swaps(f string) []string {
	m, _ := filepath.Glob(filepath.Join(filepath.Dir(f), "."+filepath.Base(f)+".sw?"))
	return m
}

// leftOver is what an edit that was cut off had: vim's swap file if there is
// one (unsaved typing), else the copy saved with :w.
func leftOver(tmp, vim string) (string, bool) {
	if sw := swaps(tmp); len(sw) > 0 && strings.Contains(filepath.Base(vim), "vi") {
		out := tmp + ".recovered"
		os.Remove(out)
		c := exec.Command(vim, "-u", "NONE", "-i", "NONE", "-N", "-es", "-r", sw[0], "-c", "w! "+out, "-c", "qa!")
		c.Stdin = strings.NewReader("")
		c.Run()
		if b, err := os.ReadFile(out); err == nil {
			os.Remove(out)
			return string(b), true
		}
	}
	b, err := os.ReadFile(tmp)
	return string(b), err == nil
}

// pick asks one question with numbered choices (Terminal shows them as
// buttons) and returns the number picked; Enter picks the first.
func pick(question string, choices ...string) int {
	for _, l := range wrap(question, columns(int(realOut.Fd()))) {
		fmt.Fprintln(realOut, l)
	}
	for i, c := range choices {
		mark := " "
		if i == 0 {
			mark = "❯"
		}
		fmt.Fprintf(realOut, "%s %d. %s\n", mark, i+1, c)
	}
	raw := exec.Command("stty", "-icanon", "-echo", "min", "1")
	raw.Stdin = os.Stdin
	if raw.Run() == nil {
		defer func() { c := exec.Command("stty", "sane"); c.Stdin = os.Stdin; c.Run() }()
	}
	b := make([]byte, 1)
	for {
		if n, err := os.Stdin.Read(b); n == 0 || err != nil {
			return 1
		}
		if b[0] == '\r' || b[0] == '\n' {
			return 1
		}
		if n := int(b[0] - '0'); n >= 1 && n <= len(choices) {
			fmt.Fprintln(realOut)
			return n
		}
	}
}
