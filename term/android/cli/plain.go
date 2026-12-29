package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

// columns is the terminal's width, or 0 if it can't say.
func columns(fd int) int {
	var ws struct{ Row, Col, X, Y uint16 }
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws))); e != 0 {
		return 0
	}
	return int(ws.Col)
}

// wrap breaks a line at spaces so no word is cut by the terminal's edge;
// continuation lines keep the line's own indent.
func wrap(line string, width int) []string {
	if width < 20 || visible(line) <= width {
		return []string{line}
	}
	indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
	if len(indent) > width/2 {
		indent = ""
	}
	var out []string
	cur, n := "", 0
	for i, w := range strings.Split(line[len(indent):], " ") {
		vw := visible(w)
		if i > 0 && n+1+vw > width {
			out = append(out, cur)
			cur, n = indent+w, len(indent)+vw
			continue
		}
		if i == 0 {
			cur, n = indent+w, len(indent)+vw
		} else {
			cur, n = cur+" "+w, n+1+vw
		}
	}
	return append(out, cur)
}

func visible(s string) int { return utf8.RuneCountInString(escapes.ReplaceAllString(s, "")) }

// For scripts and pipes: colour only goes to a terminal (and never with
// NO_COLOR), --json prints the answer as JSON, and exit codes say what
// happened: 0 done, 1 failed, 75 away (as plugins say it), 77 not allowed.
var (
	realOut *os.File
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
	// Everything printed goes through one filter: the home folder shows as ~,
	// a terminal gets lines wrapped at words to its width, anything else plain text.
	realOut = os.Stdout
	st, err := os.Stdout.Stat()
	tty := err == nil && st.Mode()&os.ModeCharDevice != 0
	plainText := os.Getenv("NO_COLOR") != "" || !tty
	width := 0
	if tty {
		width = columns(int(realOut.Fd()))
	}
	home := os.Getenv("HOME")
	r, w, _ := os.Pipe()
	os.Stdout, piped = w, w
	go func() {
		s := bufio.NewScanner(r)
		s.Buffer(make([]byte, 1<<20), 8<<20)
		bw := bufio.NewWriter(realOut)
		for s.Scan() {
			line := s.Text()
			if home != "" {
				line = strings.ReplaceAll(line, home, "~")
			}
			if plainText {
				line = escapes.ReplaceAllString(line, "")
			}
			for _, l := range wrap(line, width) {
				bw.WriteString(l + "\n")
			}
		}
		bw.Flush()
		close(done)
	}()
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
