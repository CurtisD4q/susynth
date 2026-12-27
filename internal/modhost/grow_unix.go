//go:build unix

package modhost

import (
	"syscall"

	"github.com/tetratelabs/wazero/experimental"
)

// grower gives memory that grows in place.
func grower() experimental.MemoryAllocator {
	return experimental.MemoryAllocatorFunc(func(cap, max uint64) experimental.LinearMemory {
		// addresses for all it may ever have, none of them usable yet: they
		// are no memory, and count for nothing until they are used
		all, err := syscall.Mmap(-1, 0, int(max), syscall.PROT_NONE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
		if err != nil || max == 0 {
			return &moved{b: make([]byte, 0, cap)}
		}
		return &placed{all: all}
	})
}

// placed is a module's memory at one place for as long as it runs: all is
// every address it may have, and the first usable bytes of it can be read
// and written.
type placed struct {
	all    []byte
	usable uint64
}

// Reallocate makes the memory size bytes long, where it is. What was in it
// stays, and what is new is zero. nil: it cannot be that long, and the
// module is told that there is no more.
func (p *placed) Reallocate(size uint64) []byte {
	if size > uint64(len(p.all)) {
		return nil
	}
	if size > p.usable {
		// sizes are whole pages of 64 KiB, which are whole pages of the
		// system's too
		if err := syscall.Mprotect(p.all[p.usable:size], syscall.PROT_READ|syscall.PROT_WRITE); err != nil {
			return nil
		}
		p.usable = size
	}
	return p.all[:size]
}

// Free gives the addresses back, and the memory with them.
func (p *placed) Free() {
	if p.all != nil {
		syscall.Munmap(p.all)
		p.all, p.usable = nil, 0
	}
}
