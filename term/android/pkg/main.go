// Command pkg runs Boldly Terminal's WebAssembly packages, and is each of
// their commands: Terminal links rg, jq and python in ~/.bin to this one
// program, which looks at the name it was started as.
//
//	pkg               what's installed and what each may touch
//	pkg bench         time them on this phone; prints a short result to paste back
//	rg, jq, python    the packages' own commands
//
// BOLDLY_PACKAGES is the folder of packages, BOLDLY_WASM_CACHE where compiled
// code is kept, BOLDLY_PHONE the phone's shared storage (when Terminal may read it).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/casaide/boldly/term/wasm"
)

const reset, dim, bold, green = "\033[0m", "\033[2m", "\033[1m", "\033[32m"

func main() {
	name := filepath.Base(os.Args[0])
	name = strings.TrimSuffix(strings.TrimPrefix(name, "lib"), ".so")
	if name == "boldlypkg" {
		name = "pkg"
	}
	args := os.Args[1:]
	if name != "pkg" {
		os.Exit(command(name, args))
	}
	switch first(args) {
	case "", "list":
		os.Exit(list())
	case "bench":
		os.Exit(bench())
	case "prepare":
		os.Exit(prepare())
	case "_step": // one timed step of the bench, in its own process
		os.Exit(step(args[1:]))
	case "help", "-h", "--help":
		fmt.Print(help)
		return
	}
	fmt.Fprintf(os.Stderr, "pkg: no %q here\n%s", args[0], help)
	os.Exit(2)
}

const help = "pkg          what's installed and what each may touch\n" +
	"pkg prepare  get them all ready to start quickly (Terminal does this after an update)\n" +
	"pkg bench    time them on this phone, then paste the result back\n"

func first(a []string) string {
	if len(a) == 0 {
		return ""
	}
	return a[0]
}

func root() string  { return os.Getenv("BOLDLY_PACKAGES") }
func cache() string { return os.Getenv("BOLDLY_WASM_CACHE") }

// run builds one command's run with this shell's folders and streams.
func run(name string, args []string) (wasm.Run, error) {
	p, err := wasm.Find(root(), name)
	if err != nil {
		return wasm.Run{}, err
	}
	cwd, _ := os.Getwd()
	var env []string
	for _, k := range []string{"HOME", "TERM", "LANG", "COLORTERM", "NO_COLOR", "COLUMNS", "LINES"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return wasm.Run{
		Package: p, Command: name, Args: args, Env: env,
		Places: wasm.Places{Cwd: cwd, Home: os.Getenv("HOME"), Phone: os.Getenv("BOLDLY_PHONE")},
		Cache:  cache(), Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
	}, nil
}

func command(name string, args []string) int {
	r, err := run(name, args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 127
	}
	if !r.Prepared() && tty(os.Stderr) {
		fmt.Fprintf(os.Stderr, "%sGetting %s ready, once after each update…%s\n", dim, name, reset)
	}
	// Ctrl-C ends this process, as it would a native program.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; os.Exit(130) }()
	code, err := r.Start(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
	}
	return code
}

func list() int {
	ps, err := wasm.All(root())
	if err != nil || len(ps) == 0 {
		fmt.Println("No packages yet.")
		return 0
	}
	for _, p := range ps {
		var cmds []string
		for c := range p.Commands {
			cmds = append(cmds, c)
		}
		sort.Strings(cmds)
		say("%s%s%s %s%s%s  %s", bold, strings.Join(cmds, ", "), reset, dim, p.Version, reset, p.Summary)
		say("  %s%s%s", dim, may(p), reset)
		for _, c := range p.Cant {
			say("  %scan't: %s%s", dim, c, reset)
		}
	}
	say("")
	say("%sWebAssembly: each sees only what's listed, and none has the network.%s", dim, reset)
	return 0
}

// may says in words what a package may touch.
func may(p *wasm.Package) string {
	words := map[string]string{".": "the folder you're in", "~": "your home", "phone": "your phone's files"}
	var read, write []string
	for _, place := range []string{".", "~", "phone"} {
		switch p.May.Files[place] {
		case "read":
			read = append(read, words[place])
		case "write":
			write = append(write, words[place])
		}
	}
	var s []string
	if len(read) > 0 {
		s = append(s, "can read "+strings.Join(read, " and "))
	}
	if len(write) > 0 {
		s = append(s, "can change "+strings.Join(write, " and "))
	}
	if len(s) == 0 {
		return "touches no files"
	}
	return strings.Join(s, ", ") + ". Nothing else."
}

// prepare compiles every package command into the cache, gently, so the first
// start after an update is quick. Terminal runs it in the background.
func prepare() int {
	syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10)
	ps, err := wasm.All(root())
	if err != nil {
		fmt.Fprintln(os.Stderr, "pkg prepare:", err)
		return 1
	}
	code := 0
	for _, p := range ps {
		done := map[string]bool{}
		for c, f := range p.Commands {
			if done[f] {
				continue
			}
			done[f] = true
			r, _ := run(c, nil)
			if r.Prepared() {
				continue
			}
			if tty(os.Stdout) {
				say("%sGetting %s ready…%s", dim, c, reset)
			}
			if err := r.Prepare(context.Background()); err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", c, err)
				code = 1
			}
		}
	}
	return code
}

func tty(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// say prints a line wrapped at words to the terminal's width.
func say(format string, a ...any) {
	for _, l := range wrap(fmt.Sprintf(format, a...), columns(1)) {
		fmt.Println(l)
	}
}
