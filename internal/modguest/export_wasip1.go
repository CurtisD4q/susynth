package modguest

import (
	"unsafe"

	"github.com/CurtisD4q/susynth/internal/modwire"
)

// held are the buffers susynth has been given a place in: kept here so
// that they stay until it has done with them.
var held = map[uint32][]byte{}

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
	q, ok := held[p]
	if !ok || int(size) > len(q) {
		q, size = nil, 0
	}
	var out []byte
	if Served() == nil {
		out = []byte(`{"error":"this module serves no reader"}`)
	} else {
		out = modwire.Reply(Served(), q[:size])
	}
	delete(held, p)
	at := alloc(uint32(len(out)))
	copy(held[at], out)
	return uint64(at)<<32 | uint64(len(out))
}
