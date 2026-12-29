package main

import (
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

// The same wrapping as the boldly command (term/android/cli/plain.go).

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
			cur, n = indent+"  "+w, len(indent)+2+vw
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

var escapes = regexp.MustCompile("\033\\[[0-9;]*[A-Za-z]|\033\\][^\007]*\007")

func visible(s string) int { return utf8.RuneCountInString(escapes.ReplaceAllString(s, "")) }
