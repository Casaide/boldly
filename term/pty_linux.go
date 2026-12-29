package term

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// Start runs argv in a new pseudo terminal and returns its master side and
// the child's process. dir and env are the child's working folder and
// environment. Works on Linux and Android (no exec from app data needed:
// argv[0] is normally /system/bin/sh or a library the app ships).
func Start(argv, env []string, dir string, cols, rows int) (*os.File, *os.Process, error) {
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	var unlock int32
	if err := ioctl(m.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		m.Close()
		return nil, nil, err
	}
	var n uint32
	if err := ioctl(m.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))); err != nil {
		m.Close()
		return nil, nil, err
	}
	s, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		m.Close()
		return nil, nil, err
	}
	defer s.Close()
	Resize(m, cols, rows)
	p, err := os.StartProcess(argv[0], argv, &os.ProcAttr{
		Dir: dir, Env: env, Files: []*os.File{s, s, s},
		Sys: &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0},
	})
	if err != nil {
		m.Close()
		return nil, nil, err
	}
	return m, p, nil
}

// Resize tells the program its new window size.
func Resize(m *os.File, cols, rows int) error {
	ws := [4]uint16{uint16(rows), uint16(cols), 0, 0}
	return ioctl(m.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
}

func ioctl(fd, req, arg uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); e != 0 {
		return e
	}
	return nil
}
