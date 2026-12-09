//go:build (linux || darwin) && (amd64 || arm64)

package rubyvm

import (
	"testing"
	"unsafe"
)

// Ruby's memory grows in place: nothing it holds moves or is copied, and
// what was written stays.
func TestMemoryGrowsInPlace(t *testing.T) {
	a := memoryAllocator()
	if a == nil {
		t.Skip("wazero's own memory here")
	}
	m := a.Allocate(0, 1<<20*64)
	defer m.Free()
	b := m.Reallocate(64 << 10)
	if len(b) != 64<<10 {
		t.Fatalf("len %d", len(b))
	}
	b[100], b[len(b)-1] = 7, 9
	at := unsafe.SliceData(b)
	b = m.Reallocate(1 << 20 * 8)
	if len(b) != 8<<20 || b[100] != 7 || b[64<<10-1] != 9 {
		t.Fatalf("grown: len %d, kept %d %d", len(b), b[100], b[64<<10-1])
	}
	if _, moved := m.(*reservedMemory); moved && unsafe.SliceData(b) != at {
		t.Error("the memory moved as it grew")
	}
	b[len(b)-1] = 1 // usable to its end
	if m.Reallocate(1<<20*65) != nil {
		t.Error("grew past its most")
	}
}

// Pages of zeros are given back, and what was written stays: the pages
// given back read as zeros and can be written again.
func TestZeroPagesAreGivenBack(t *testing.T) {
	a := memoryAllocator()
	if a == nil {
		t.Skip("wazero's own memory here")
	}
	lm := a.Allocate(0, 64<<20)
	defer lm.Free()
	m, ok := lm.(*reservedMemory)
	if !ok {
		t.Skip("no reservation here")
	}
	const size = 4 << 20
	b := m.Reallocate(size)
	for i := range b {
		b[i] = 0 // written, as Ruby's start writes them
	}
	b[100] = 1     // chunk 0
	b[3<<20+5] = 2 // chunk 48
	b[size-1] = 3  // the last chunk
	if freed := m.giveBack(b); freed != size-3*(64<<10) {
		t.Fatalf("gave back %d bytes; want %d", freed, size-3*(64<<10))
	}
	if b[100] != 1 || b[3<<20+5] != 2 || b[size-1] != 3 {
		t.Fatal("what was written did not stay")
	}
	for _, i := range []int{64 << 10, 1 << 20, 2<<20 + 7} {
		if b[i] != 0 {
			t.Fatalf("byte %d of a page given back reads %d", i, b[i])
		}
		b[i] = 9
		if b[i] != 9 {
			t.Fatalf("byte %d cannot be written again", i)
		}
	}
}
