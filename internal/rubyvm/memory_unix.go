//go:build (linux || darwin) && (amd64 || arm64)

package rubyvm

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/sys/unix"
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
		m := &reservedMemory{all: b}
		reserved.Store(unsafe.SliceData(b), m)
		return m
	})
}

// reserved are the reservations made, by their first byte.
var reserved sync.Map

// giveBackZeros returns to the system the pages of Ruby's memory that hold
// nothing but zeros, as fresh pages that read as zeros: Ruby cannot tell,
// and the machine has them back. Ruby 4.0 fills 256 MB with zeros as it
// starts (its table of object shapes: wasi-libc's mmap is malloc and
// memset), and nearly all of it stays unused. It must be called while
// nothing runs in Ruby.
func giveBackZeros(mem api.Memory) (freed int) {
	b, ok := mem.Read(0, mem.Size())
	if !ok || len(b) == 0 {
		return 0
	}
	v, ok := reserved.Load(unsafe.SliceData(b))
	if !ok {
		return 0 // wazero's own memory: not ours to remap
	}
	return v.(*reservedMemory).giveBack(b)
}

// giveBack remaps the runs of all-zero 64 KiB in b, the start of m.
func (m *reservedMemory) giveBack(b []byte) (freed int) {
	const chunk = 64 << 10 // whole pages on every system this runs on
	end := min(len(b), m.used) / chunk * chunk
	run := -1 // where a run of zero chunks began
	flush := func(to int) {
		if run >= 0 && to > run {
			_, err := unix.MmapPtr(-1, 0, unsafe.Pointer(&b[run]), uintptr(to-run),
				unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON|unix.MAP_FIXED|mapNoReserve)
			if err == nil {
				freed += to - run
			}
		}
		run = -1
	}
	for at := 0; at < end; at += chunk {
		if zeros(b[at : at+chunk]) {
			if run < 0 {
				run = at
			}
		} else {
			flush(at)
		}
	}
	flush(end)
	return freed
}

// zeros reports whether b, a whole number of words, is all zeros.
func zeros(b []byte) bool {
	w := unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(b))), len(b)/8)
	for _, x := range w {
		if x != 0 {
			return false
		}
	}
	return true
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
		reserved.Delete(unsafe.SliceData(m.all))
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
