//go:build strange && wasip1

package main

import (
	"unsafe"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// The three functions susynth calls, as modguest has them.

var (
	held   = map[uint32][]byte{}
	served = language{rounds.New()}
)

//go:wasmexport susynth_alloc
func alloc(size uint32) uint32 {
	b := make([]byte, max(size, 1))
	p := uint32(uintptr(unsafe.Pointer(&b[0])))
	held[p] = b
	return p
}

//go:wasmexport susynth_free
func free(p uint32) { delete(held, p) }

//go:wasmexport susynth_call
func call(p, size uint32) uint64 {
	out := more(modwire.Reply(served, more(held[p][:size])))
	delete(held, p)
	at := alloc(uint32(len(out)))
	copy(held[at], out)
	return uint64(at)<<32 | uint64(len(out))
}

func main() {}
