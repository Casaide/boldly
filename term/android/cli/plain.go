package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"regexp"
)

// For scripts and pipes: colour only goes to a terminal (and never with
// NO_COLOR), --json prints the answer as JSON, and exit codes say what
// happened: 0 done, 1 failed, 75 away (as plugins say it), 77 not allowed.
var (
	asJSON  bool
	done    = make(chan struct{})
	piped   *os.File
	escapes = regexp.MustCompile("\033\\[[0-9;]*[A-Za-z]|\033\\][^\007]*\007")
)

func setup(args []string) []string {
	out := args[:0:0]
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		} else {
			out = append(out, a)
		}
	}
	st, err := os.Stdout.Stat()
	if os.Getenv("NO_COLOR") != "" || (err == nil && st.Mode()&os.ModeCharDevice == 0) {
		real := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout, piped = w, w
		go func() {
			s := bufio.NewScanner(r)
			s.Buffer(make([]byte, 1<<20), 8<<20)
			bw := bufio.NewWriter(real)
			for s.Scan() {
				bw.WriteString(escapes.ReplaceAllString(s.Text(), "") + "\n")
			}
			bw.Flush()
			close(done)
		}()
	} else {
		close(done)
	}
	return out
}

func exit(code int) {
	if piped != nil {
		piped.Close()
	}
	<-done
	os.Exit(code)
}

// stdinParams reads a JSON object from stdin when something is piped in:
// echo '{"on": true}' | boldly torch.set
func stdinParams(params map[string]any) {
	st, err := os.Stdin.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice != 0 || st.Mode()&(os.ModeNamedPipe) == 0 && st.Size() == 0 {
		return
	}
	b, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	var in map[string]any
	if len(b) > 0 && json.Unmarshal(b, &in) == nil {
		for k, v := range in {
			if _, set := params[k]; !set {
				params[k] = v
			}
		}
	}
}
