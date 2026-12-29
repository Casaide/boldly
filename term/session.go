package term

import (
	"io"
	"os"
	"sync/atomic"
)

// Conn is what a session talks to: a program in a local pseudo terminal,
// or a shell on another computer.
type Conn interface {
	io.ReadWriter
	Resize(cols, rows int) error
	Close() error
	Wait()
}

// Session is one program with its screen.
type Session struct {
	Screen Screen
	conn   Conn
	gen    atomic.Uint64 // bumps on every change, so hosts redraw only then
	done   atomic.Bool
	notify func()
}

// local is a program on this device in a pseudo terminal.
type local struct {
	*os.File
	proc *os.Process
}

func (l local) Resize(cols, rows int) error { return Resize(l.File, cols, rows) }
func (l local) Close() error                { l.proc.Kill(); return l.File.Close() }
func (l local) Wait()                       { l.proc.Wait() }

// Open starts argv with a fresh screen. notify is called (from another
// goroutine) whenever the screen changed; it should be cheap.
func Open(scr Screen, argv, env []string, dir string, notify func()) (*Session, error) {
	cols, rows := scr.Size()
	m, p, err := Start(argv, env, dir, cols, rows)
	if err != nil {
		return nil, err
	}
	return Attach(scr, local{m, p}, notify), nil
}

// Attach runs a session over any connection.
func Attach(scr Screen, c Conn, notify func()) *Session {
	s := &Session{Screen: scr, conn: c, notify: notify}
	go s.read()
	go io.Copy(c, scr.Replies())
	return s
}

func (s *Session) read() {
	buf := make([]byte, 64<<10)
	for {
		n, err := s.conn.Read(buf)
		if n > 0 {
			s.Screen.Write(buf[:n])
			s.gen.Add(1)
			s.notify()
		}
		if err != nil {
			s.done.Store(true)
			s.gen.Add(1)
			s.notify()
			s.conn.Wait()
			return
		}
	}
}

// Input sends keys or pasted text to the program.
func (s *Session) Input(p []byte) { s.conn.Write(p) }

func (s *Session) Resize(cols, rows int) {
	s.Screen.Resize(cols, rows)
	s.conn.Resize(cols, rows)
	s.gen.Add(1)
}

// Gen is the change counter; Done says the program has exited.
func (s *Session) Gen() uint64 { return s.gen.Load() }
func (s *Session) Done() bool  { return s.done.Load() }

func (s *Session) Close() { s.conn.Close() }
