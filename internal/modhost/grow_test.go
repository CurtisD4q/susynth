package modhost

import (
	"context"
	"testing"
	"time"
	"unsafe"

	"github.com/tetratelabs/wazero"
)

// growing is a module with one page of memory that may have 4,096, and a
// function g that asks for more pages and says how many there were:
//
//	(module (memory (export "m") 1 4096)
//	  (func (export "g") (param i32) (result i32) local.get 0 memory.grow))
var growing = []byte{
	0, 'a', 's', 'm', 1, 0, 0, 0,
	1, 6, 1, 0x60, 1, 0x7f, 1, 0x7f, // one type: i32 to i32
	3, 2, 1, 0, // one function of it
	5, 5, 1, 1, 1, 0x80, 0x20, // memory: 1 page, 4,096 at most
	7, 9, 2, 1, 'm', 2, 0, 1, 'g', 0, 0, // exports
	10, 8, 1, 6, 0, 0x20, 0, 0x40, 0, 0x0b, // the function
}

// A module's memory stays where it is as it grows, with what was in it;
// what is new is zero; and past what it may have, it is told there is no
// more. The time one asking takes does not grow with the memory.
func TestAModulesMemoryGrowsInPlace(t *testing.T) {
	if grower() == nil {
		t.Skip("not on this system")
	}
	ctx := inPlace(context.Background())
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(maxPages))
	defer rt.Close(ctx)
	m, err := rt.Instantiate(ctx, growing)
	if err != nil {
		t.Fatal(err)
	}
	mem, g := m.Memory(), m.ExportedFunction("g")
	at := func() *byte {
		b, _ := mem.Read(0, 1)
		return unsafe.SliceData(b)
	}
	first := at()
	mem.WriteUint32Le(100, 0xfeedbee5)
	var worst time.Duration
	for pages := uint32(1); pages < 4096; pages += 5 { // to 256 MB
		began := time.Now()
		was, err := g.Call(ctx, 5)
		if took := time.Since(began); took > worst {
			worst = took
		}
		if err != nil || uint32(was[0]) != pages {
			t.Fatalf("at %d pages: it had %v, %v", pages, was, err)
		}
		end := (pages + 5) * 65536
		if !mem.WriteUint32Le(end-4, pages) { // the new memory can be used, to its last byte
			t.Fatalf("at %d pages: the last bytes cannot be written", pages+5)
		}
		if v, _ := mem.ReadUint32Le(end - 8); v != 0 {
			t.Fatalf("at %d pages: new memory is not zero", pages+5)
		}
	}
	if at() != first {
		t.Error("the memory has moved")
	}
	if v, _ := mem.ReadUint32Le(100); v != 0xfeedbee5 {
		t.Errorf("what was written at first is %#x", v)
	}
	if v, _ := mem.ReadUint32Le(6*65536 - 4); v != 1 {
		t.Errorf("what was written on the way is %d", v)
	}
	if was, err := g.Call(ctx, 5); err != nil || int32(was[0]) != -1 {
		t.Errorf("past what it may have: %v %v", was, err)
	}
	t.Logf("the longest of 819 askings, up to 256 MB: %v", worst)
	if worst > 100*time.Millisecond {
		t.Errorf("one asking took %v", worst)
	}
}

// Copied as it grows, as before: what one asking costs then, to compare.
func TestAModulesMemoryCopiedAsItGrows(t *testing.T) {
	if testing.Short() {
		t.Skip("a second and a half, to compare")
	}
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(maxPages))
	defer rt.Close(ctx)
	m, err := rt.Instantiate(ctx, growing)
	if err != nil {
		t.Fatal(err)
	}
	var worst time.Duration
	for pages := uint32(1); pages < 4096; pages += 5 {
		began := time.Now()
		if _, err := m.ExportedFunction("g").Call(ctx, 5); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(began); took > worst {
			worst = took
		}
	}
	t.Logf("copied, the longest of 819 askings, up to 256 MB: %v", worst)
}

// Where its addresses cannot be set aside, a module's memory is copied as
// it grows, and is as good.
func TestMemoryThatIsMovedKeepsWhatWasInIt(t *testing.T) {
	m := &moved{b: make([]byte, 0, 4)}
	b := m.Reallocate(4)
	copy(b, "abcd")
	b = m.Reallocate(1 << 20)
	if len(b) != 1<<20 || string(b[:4]) != "abcd" || b[4] != 0 || b[1<<20-1] != 0 {
		t.Errorf("grown: %d bytes, beginning %q", len(b), b[:4])
	}
	if b = m.Reallocate(8); len(b) != 8 || string(b[:4]) != "abcd" {
		t.Errorf("asked for less: %d bytes", len(b))
	}
	m.Free()
}
