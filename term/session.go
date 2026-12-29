package term

import (
	"io"
	"os"
	"sync/atomic"
)

// Session is one program in a pseudo terminal with its screen.
type Session struct {
	Screen Screen
	pty    *os.File
	proc   *os.Process
	gen    atomic.Uint64 // bumps on every change, so hosts redraw only then
	done   atomic.Bool
	notify func()
}

// Open starts argv with a fresh screen. notify is called (from another
// goroutine) whenever the screen changed; it should be cheap.
func Open(scr Screen, argv, env []string, dir string, notify func()) (*Session, error) {
	cols, rows := scr.Size()
	m, p, err := Start(argv, env, dir, cols, rows)
	if err != nil {
		return nil, err
	}
	s := &Session{Screen: scr, pty: m, proc: p, notify: notify}
	go s.read()
	go io.Copy(m, scr.Replies())
	return s, nil
}

func (s *Session) read() {
	buf := make([]byte, 64<<10)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			s.Screen.Write(buf[:n])
			s.gen.Add(1)
			s.notify()
		}
		if err != nil {
			s.done.Store(true)
			s.gen.Add(1)
			s.notify()
			s.proc.Wait()
			return
		}
	}
}

// Input sends keys or pasted text to the program.
func (s *Session) Input(p []byte) { s.pty.Write(p) }

func (s *Session) Resize(cols, rows int) {
	s.Screen.Resize(cols, rows)
	Resize(s.pty, cols, rows)
	s.gen.Add(1)
}

// Gen is the change counter; Done says the program has exited.
func (s *Session) Gen() uint64 { return s.gen.Load() }
func (s *Session) Done() bool  { return s.done.Load() }

func (s *Session) Close() {
	s.proc.Kill()
	s.pty.Close()
}
