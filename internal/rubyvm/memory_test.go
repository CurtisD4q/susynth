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
