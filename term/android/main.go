// Command android builds libboldlyterm.so, the terminal core of the Boldly
// Terminal app: sessions and screens from package term, called over JNI
// (see jni.c). Build with -buildmode=c-shared for each Android ABI.
package main

/*
#include <stdint.h>
#include <stdlib.h>
// In jni.c: asks Android's keystore to sign; returns the DER length, or -1.
extern int bt_sign(const char *data, int n, char *out, int cap);
*/
import "C"

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/casaide/boldly/term"
	"golang.org/x/crypto/ssh"
)

func main() {}

var (
	mu       sync.Mutex
	sessions = map[int32]*term.Session{}
	next     int32
	cells    []term.Cell
	extras   []string
)

func get(h C.int32_t) *term.Session {
	mu.Lock()
	defer mu.Unlock()
	return sessions[int32(h)]
}

//export btOpen
func btOpen(cols, rows C.int32_t, argv, env, dir *C.char) C.int32_t {
	scr := term.NewCVT(int(cols), int(rows), 5000)
	s, err := term.Open(scr, strings.Split(C.GoString(argv), "\n"), strings.Split(C.GoString(env), "\n"), C.GoString(dir), func() {})
	if err != nil {
		return -1
	}
	mu.Lock()
	defer mu.Unlock()
	next++
	sessions[next] = s
	return C.int32_t(next)
}

var lastErr string

// btOpenSSH opens a shell (or command) on another computer with the phone's
// key. pub is the key's authorized_keys line; hostKey the trusted
// fingerprint or "". Returns a handle, or -1 with btError set; a new
// computer's error is "unknown <fingerprint>".
//
//export btOpenSSH
func btOpenSSH(cols, rows C.int32_t, host *C.char, port C.int32_t, user, pub, hostKey, command *C.char) C.int32_t {
	p, ok := place(host, port, user, pub, hostKey)
	if !ok {
		return -1
	}
	c, err := term.Dial(p, int(cols), int(rows), C.GoString(command))
	if err != nil {
		var u term.UnknownHost
		if errors.As(err, &u) {
			lastErr = "unknown " + u.Fingerprint
		} else {
			lastErr = err.Error()
		}
		return -1
	}
	s := term.Attach(term.NewCVT(int(cols), int(rows), 5000), c, func() {})
	mu.Lock()
	defer mu.Unlock()
	next++
	sessions[next] = s
	return C.int32_t(next)
}

// place reads a computer's details and wraps the phone's keystore key.
func place(host *C.char, port C.int32_t, user, pub, hostKey *C.char) (term.Place, bool) {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(C.GoString(pub)))
	if err != nil {
		lastErr = "the phone's key is unreadable"
		return term.Place{}, false
	}
	signer := term.KeystoreSigner{Pub: k, SignDER: func(d []byte) ([]byte, error) {
		out := make([]byte, 256)
		cd := C.CBytes(d)
		defer C.free(cd)
		n := C.bt_sign((*C.char)(cd), C.int(len(d)), (*C.char)(unsafe.Pointer(&out[0])), C.int(len(out)))
		if n < 0 {
			return nil, errors.New("the phone's keystore wouldn't sign")
		}
		return out[:n], nil
	}}
	return term.Place{Host: C.GoString(host), Port: int(port), User: C.GoString(user), Key: signer, HostKey: C.GoString(hostKey), Banner: func(m string) {
		bmu.Lock()
		banner = m
		bmu.Unlock()
	}}, true
}

var (
	bmu    sync.Mutex
	banner string
)

// btBanner gives what a computer last said before letting the phone in (once).
//
//export btBanner
func btBanner() *C.char {
	bmu.Lock()
	defer bmu.Unlock()
	b := banner
	banner = ""
	return C.CString(b)
}

// btRunSSH runs one command with no terminal. It returns the exit code, a
// newline, then the output (at most 1 MB), in *n bytes; or NULL with btError.
//
//export btRunSSH
func btRunSSH(host *C.char, port C.int32_t, user, pub, hostKey, command *C.char, n *C.int) *C.char {
	p, ok := place(host, port, user, pub, hostKey)
	if !ok {
		return nil
	}
	out, code, err := term.Run(p, C.GoString(command), 1<<20)
	if err != nil {
		var u term.UnknownHost
		if errors.As(err, &u) {
			lastErr = "unknown " + u.Fingerprint
		} else {
			lastErr = err.Error()
		}
		return nil
	}
	b := append([]byte(strconv.Itoa(code)+"\n"), out...)
	*n = C.int(len(b))
	return (*C.char)(C.CBytes(b))
}

//export btError
func btError() *C.char { return C.CString(lastErr) }

//export btInput
func btInput(h C.int32_t, p *C.char, n C.int32_t) {
	if s := get(h); s != nil {
		s.Input(C.GoBytes(unsafe.Pointer(p), C.int(n)))
	}
}

//export btResize
func btResize(h, cols, rows C.int32_t) {
	if s := get(h); s != nil {
		s.Resize(int(cols), int(rows))
	}
}

//export btGen
func btGen(h C.int32_t) C.int64_t {
	if s := get(h); s != nil {
		g := int64(s.Gen())
		if s.Done() {
			g = -g - 1
		}
		return C.int64_t(g)
	}
	return -1
}

// btState writes lines, cols, rows, cursor x, cursor y, cursor visible, alt screen.
//
//export btState
func btState(h C.int32_t, out *C.int32_t) {
	s := get(h)
	if s == nil {
		return
	}
	o := unsafe.Slice((*int32)(unsafe.Pointer(out)), 7)
	c, r := s.Screen.Size()
	x, y, v := s.Screen.Cursor()
	o[0], o[1], o[2], o[3], o[4] = int32(s.Screen.Lines()), int32(c), int32(r), int32(x), int32(y)
	o[5], o[6] = b2i(v), b2i(s.Screen.AltScreen())
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// btRows fills out with count rows from row from, cols cells each, 4 ints a
// cell: code point (or -1-i for extra string i, see btExtra), fg, bg,
// attrs | width<<8. Returns the number of cells written.
//
//export btRows
func btRows(h, from, count C.int32_t, out *C.int32_t, capacity C.int32_t) C.int32_t {
	s := get(h)
	if s == nil {
		return 0
	}
	o := unsafe.Slice((*int32)(unsafe.Pointer(out)), int(capacity))
	extras = extras[:0]
	n := 0
	for y := int(from); y < int(from+count); y++ {
		cells = s.Screen.Row(y, cells)
		for _, c := range cells {
			if n+4 > len(o) {
				return C.int32_t(n / 4)
			}
			cp := int32(0)
			if c.Text != "" {
				r := []rune(c.Text)
				if len(r) == 1 {
					cp = r[0]
				} else {
					extras = append(extras, c.Text)
					cp = int32(-len(extras))
				}
			}
			o[n], o[n+1], o[n+2], o[n+3] = cp, int32(c.Fg), int32(c.Bg), int32(c.Attrs)|int32(c.Width)<<8
			n += 4
		}
	}
	return C.int32_t(n / 4)
}

// btExtra returns extra string i from the last btRows call (caller frees).
//
//export btExtra
func btExtra(i C.int32_t) *C.char {
	if int(i) >= len(extras) {
		return C.CString("")
	}
	return C.CString(extras[i])
}

//export btTitle
func btTitle(h C.int32_t) *C.char {
	if s := get(h); s != nil {
		return C.CString(s.Screen.Title())
	}
	return C.CString("")
}

//export btClose
func btClose(h C.int32_t) {
	mu.Lock()
	s := sessions[int32(h)]
	delete(sessions, int32(h))
	mu.Unlock()
	if s != nil {
		s.Close()
	}
}
