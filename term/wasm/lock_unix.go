//go:build unix

package wasm

import (
	"os"
	"path/filepath"
	"syscall"
)

// lock holds an exclusive lock on a file until the returned func is called.
// If the file can't be made, it doesn't lock: compiling twice is only slower.
func lock(path string) func() {
	os.MkdirAll(filepath.Dir(path), 0o700)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }
}
