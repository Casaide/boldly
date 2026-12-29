package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/casaide/boldly/term/wasm"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

// The same work the cloud trial timed (docs on the packages thread), on this phone.
const files, fileKB = 1000, 40

const script = `import json, re
s = sum(i * i for i in range(300000))
words = re.findall(r"[a-z]+", "the quick brown fox " * 20000)
print(json.dumps({"sum": s, "words": len(words)}))
`

type result struct {
	took time.Duration
	kb   int64 // peak memory of the process, in KB
	ok   bool
	out  string
}

// bench times preparing, starting and real work for each command, each in
// its own process so its memory is its own, and prints a short summary.
func bench() int {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".cache", "bench")
	fmt.Fprintf(os.Stderr, "%sSetting up test files (once)…%s\n", dim, reset)
	if err := setup(dir); err != nil {
		fmt.Fprintln(os.Stderr, "pkg bench:", err)
		return 1
	}
	self, _ := os.Executable()
	do := func(args ...string) result {
		c := exec.Command(self, append([]string{"_step"}, args...)...)
		c.Args[0] = "pkg"
		c.Dir = dir
		var out bytes.Buffer
		c.Stdout, c.Stderr = &out, &out
		t := time.Now()
		err := c.Run()
		r := result{took: time.Since(t), ok: err == nil, out: strings.TrimSpace(out.String())}
		if c.ProcessState != nil {
			if u, ok := c.ProcessState.SysUsage().(*syscall.Rusage); ok {
				r.kb = u.Maxrss
			}
		}
		return r
	}
	sh := func(line string) result {
		c := exec.Command(shell(), "-c", line)
		c.Dir = dir
		t := time.Now()
		out, err := c.CombinedOutput()
		return result{took: time.Since(t), ok: err == nil, out: strings.TrimSpace(string(out))}
	}
	best := func(n int, f func() result) result {
		var rs []result
		for i := 0; i < n; i++ {
			rs = append(rs, f())
		}
		sort.Slice(rs, func(i, j int) bool { return rs[i].took < rs[j].took })
		return rs[0]
	}

	var lines []string
	add := func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	add("Boldly packages · %s · Android %s · %s", prop("ro.product.model"), prop("ro.build.version.release"), runtime.GOARCH)

	here := func(c string) bool { p, err := wasm.Find(root(), c); return err == nil && p.Here() }
	var cmds []string
	for _, c := range []string{"rg", "jq", "python"} {
		if here(c) {
			cmds = append(cmds, c)
		} else {
			add("%s: not downloaded, so not timed (pkg add %s)", c, c)
		}
	}
	var prep, start []string
	for _, c := range cmds {
		fmt.Fprintf(os.Stderr, "%sPreparing %s from scratch…%s\n", dim, c, reset)
		r := do("cold", c)
		prep = append(prep, fmt.Sprintf("%s %s", c, secs(r)))
		do("warm", c) // and keep it ready in the real cache
	}
	add("ready the first time: %s", strings.Join(prep, ", "))

	fmt.Fprintf(os.Stderr, "%sTiming…%s\n", dim, reset)
	var rs []result
	quick := map[string][]string{"rg": {"--version"}, "jq": {"--version"}, "python": {"-c", "pass"}}
	for _, c := range cmds {
		r := best(3, func() result { return do(append([]string{"run", c}, quick[c]...)...) })
		start = append(start, fmt.Sprintf("%s %s", c, ms(r)))
		rs = append(rs, r)
	}
	add("start: %s", strings.Join(start, ", "))

	if here("rg") {
		rg := best(3, func() result { return do("run", "rg", "-c", "zebra", "corpus") })
		gp := best(3, func() result { return sh("grep -rc zebra corpus | wc -l") })
		add("rg, %d MB in %d files: %s, %s memory", files*fileKB/1000, files, ms(rg), mb(rg))
		add("phone's own grep, same files: %s", ms(gp))
		rs = append(rs, rg)
	}
	if here("jq") {
		jq := best(3, func() result { return do("run", "jq", "[.[] | select(.n % 7 == 0)] | length", "data.json") })
		add("jq, 4 MB of JSON: %s, %s memory", ms(jq), mb(jq))
		rs = append(rs, jq)
	}
	if here("python") {
		py := best(3, func() result { return do("run", "python", "bench.py") })
		add("python, small script: %s, %s memory", ms(py), mb(py))
		rs = append(rs, py)
	}
	if here("rg") && here("jq") {
		pipe := best(3, func() result {
			return sh("rg --json zebra corpus | jq -c 'select(.type == \"match\") | .data.line_number' | wc -l")
		})
		add("pipe rg | jq | wc: %s", ms(pipe))
		rs = append(rs, pipe)
	}
	for _, r := range rs {
		if !r.ok {
			add("problem: %s", firstLine(r.out))
		}
	}
	say("")
	say("%s%s%s", bold, lines[0], reset)
	for _, l := range lines[1:] {
		say("  %s", l)
	}
	say("")
	say("%sCopy the lines above and paste them back to Claude.%s", green, reset)
	return 0
}

// step is one timed piece of the bench, in its own process.
func step(args []string) int {
	switch args[0] {
	case "cold", "warm":
		r, err := run(args[1], nil)
		if err != nil {
			fmt.Println(err)
			return 1
		}
		if args[0] == "cold" {
			tmp, _ := os.MkdirTemp(filepath.Dir(cache()), "cold-")
			defer os.RemoveAll(tmp)
			r.Cache = tmp
		}
		if err := r.Prepare(context.Background()); err != nil {
			fmt.Println(err)
			return 1
		}
		return 0
	case "run":
		return command(args[1], args[2:])
	}
	return 2
}

// setup writes the test files once: text with a known word scattered in it,
// a JSON list and the Python script.
func setup(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, ".v2")); err == nil {
		return nil
	}
	os.RemoveAll(dir)
	rnd := rand.New(rand.NewSource(1))
	words := strings.Fields("the phone keeps a small folder of things you made and the tools that made them")
	for i := 0; i < files; i++ {
		var b strings.Builder
		zebra := rnd.Intn(fileKB * 10) // one line in each file has the word to find
		for line := 0; b.Len() < fileKB*1000; line++ {
			if line == zebra {
				b.WriteString("zebra ")
			}
			for j := 0; j < 12; j++ {
				b.WriteString(words[rnd.Intn(len(words))])
				b.WriteByte(' ')
			}
			b.WriteByte('\n')
		}
		p := filepath.Join(dir, "corpus", fmt.Sprintf("d%02d", i%20), fmt.Sprintf("f%04d.txt", i))
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil {
			return err
		}
	}
	var j strings.Builder
	j.WriteString("[")
	for i := 0; i < 50000; i++ {
		if i > 0 {
			j.WriteString(",")
		}
		fmt.Fprintf(&j, `{"n":%d,"name":"item %d","tags":["a","b"],"ok":%t}`, i, i, i%3 == 0)
	}
	j.WriteString("]")
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(j.String()), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "bench.py"), []byte(script), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".v2"), nil, 0o600)
}

func prop(k string) string {
	out, err := exec.Command("/system/bin/getprop", k).Output()
	if err != nil {
		return "?"
	}
	return strings.TrimSpace(string(out))
}

func ms(r result) string {
	if !r.ok {
		return "failed"
	}
	return fmt.Sprintf("%d ms", r.took.Milliseconds())
}

func secs(r result) string {
	if !r.ok {
		return "failed"
	}
	return fmt.Sprintf("%.1f s", r.took.Seconds())
}

func mb(r result) string { return fmt.Sprintf("%d MB", r.kb/1024) }

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// shell is the phone's sh (or any sh, when tried on a computer).
func shell() string {
	if _, err := os.Stat("/system/bin/sh"); err == nil {
		return "/system/bin/sh"
	}
	return "sh"
}
