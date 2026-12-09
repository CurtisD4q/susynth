//go:build (linux || darwin) && (amd64 || arm64)

package rubyvm

import (
	"syscall"

	"github.com/tetratelabs/wazero/experimental"
)

// reservedMemory is Ruby's memory, kept outside Go's: the whole of what it
// may ever use is reserved at the start, as addresses only, and grown into
// a page at a time. Left to wazero, each growth allocated a bigger slice in
// Go's heap and copied everything Ruby had into it: a new fiber's stack
// could cost hundreds of milliseconds of copying (as long as half a second
// on a busy machine, enough for notes to come late), and Go's collector
// carried all of Ruby's memory on every cycle.
type reservedMemory struct {
	all  []byte // reserved: nothing behind it until made usable
	used int    // how much of it is usable
}

// memoryAllocator gives Ruby reserved memory, or nil where addresses
// cannot be reserved (wazero's own way is used then).
func memoryAllocator() experimental.MemoryAllocator {
	return experimental.MemoryAllocatorFunc(func(_, max uint64) experimental.LinearMemory {
		const most = 4 << 30 // a 32-bit WebAssembly memory's limit
		if max == 0 || max > most {
			max = most
		}
		b, err := syscall.Mmap(-1, 0, int(max), syscall.PROT_NONE, syscall.MAP_PRIVATE|syscall.MAP_ANON|mapNoReserve)
		if err != nil {
			return &sliceMemory{} // no addresses to spare: a slice, as wazero's own
		}
		return &reservedMemory{all: b}
	})
}

// Reallocate makes the first size bytes usable; what was there stays put.
func (m *reservedMemory) Reallocate(size uint64) []byte {
	if size > uint64(len(m.all)) {
		return nil
	}
	if int(size) > m.used {
		// whole pages: mprotect works in them, and wasm grows in 64 KiB ones
		if err := syscall.Mprotect(m.all[m.used:size], syscall.PROT_READ|syscall.PROT_WRITE); err != nil {
			return nil
		}
		m.used = int(size)
	}
	return m.all[:size:size]
}

// Free gives the reservation back.
func (m *reservedMemory) Free() {
	if m.all != nil {
		syscall.Munmap(m.all)
		m.all = nil
	}
}

// sliceMemory is memory in Go's heap, grown by copying, as wazero's own is.
type sliceMemory struct{ b []byte }

func (m *sliceMemory) Reallocate(size uint64) []byte {
	if int(size) > cap(m.b) {
		m.b = append(m.b[:cap(m.b)], make([]byte, int(size)-cap(m.b))...)
	}
	m.b = m.b[:size]
	return m.b
}

func (m *sliceMemory) Free() { m.b = nil }
