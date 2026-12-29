//go:build unix

package wasm

import (
	"syscall"

	"github.com/tetratelabs/wazero/experimental"
)

// mmapped gives each program its memory from the kernel instead of Go's heap:
// the whole most it may use is reserved up front (address space only), and
// pages become real when touched. Growing never copies, nothing sits in Go's
// heap waiting for a collection, and the memory goes back the moment the
// program ends.
var mmapped = experimental.MemoryAllocatorFunc(func(cap, max uint64) experimental.LinearMemory {
	if max == 0 {
		max = cap
	}
	b, err := syscall.Mmap(-1, 0, int(max), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANON|syscall.MAP_NORESERVE)
	if err != nil {
		return nil // wazero falls back to its own
	}
	return &reserved{buf: b}
})

type reserved struct{ buf []byte }

func (r *reserved) Reallocate(size uint64) []byte {
	if size > uint64(len(r.buf)) {
		return nil
	}
	return r.buf[:size]
}

func (r *reserved) Free() { syscall.Munmap(r.buf) }
