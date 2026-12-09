package rubyvm

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
)

// The embedded Ruby's memset (wasi-libc's, compiled to a loop that stores
// a word at a time) is, in the module wazero compiles, replaced by
// WebAssembly's own memory.fill, which does the same thing in one
// instruction. It matters most at the start: Ruby 4.0 takes 256 MB for its
// table of object shapes with mmap, which wasi-libc emulates with malloc and
// a memset of all of it, and the loop took over two seconds.
//
// The function is known by its place and the hash of its body in this
// build of Ruby (LICENSES/README.md): in any other build nothing is
// changed.
const (
	memsetIndex = 429 // in the function index space, imports first
	memsetHash  = "32a340076e6db01fc1662a9c8640682097564c2d57cae4ec07aa06332ff173f0"
)

// memsetBody is memset(dst, c, n) -> dst as one memory.fill: no locals;
// local.get 0, 1, 2; memory.fill 0; local.get 0; end.
var memsetBody = []byte{0x00, 0x20, 0x00, 0x20, 0x01, 0x20, 0x02, 0xfc, 0x0b, 0x00, 0x20, 0x00, 0x0b}

// fastMemset returns the module with memset as memory.fill, or the module
// as it was if its memset is not the one expected.
func fastMemset(wasm []byte) []byte {
	if len(wasm) < 8 || !bytes.Equal(wasm[:4], []byte("\x00asm")) {
		return wasm
	}
	imports := -1
	i := 8
	for i < len(wasm) {
		id := wasm[i]
		n, j, ok := uleb(wasm, i+1)
		if !ok || j+int(n) > len(wasm) {
			return wasm
		}
		sec := wasm[j : j+int(n)]
		switch id {
		case 2:
			c, ok := countFuncImports(sec)
			if !ok {
				return wasm
			}
			imports = c
		case 10:
			if imports < 0 || memsetIndex < imports {
				return wasm
			}
			code, ok := replaceBody(sec, memsetIndex-imports)
			if !ok {
				return wasm
			}
			out := make([]byte, 0, len(wasm))
			out = append(out, wasm[:i+1]...)
			out = binary.AppendUvarint(out, uint64(len(code)))
			out = append(out, code...)
			return append(out, wasm[j+int(n):]...)
		}
		i = j + int(n)
	}
	return wasm
}

// replaceBody rebuilds the code section with body k as memsetBody, if body
// k is the memset expected.
func replaceBody(sec []byte, k int) ([]byte, bool) {
	count, p, ok := uleb(sec, 0)
	if !ok || k >= int(count) {
		return nil, false
	}
	for f := 0; f < int(count); f++ {
		size, q, ok := uleb(sec, p)
		if !ok || q+int(size) > len(sec) {
			return nil, false
		}
		if f == k {
			sum := sha256.Sum256(sec[q : q+int(size)])
			if hex.EncodeToString(sum[:]) != memsetHash {
				return nil, false
			}
			out := make([]byte, 0, len(sec))
			out = append(out, sec[:p]...)
			out = binary.AppendUvarint(out, uint64(len(memsetBody)))
			out = append(out, memsetBody...)
			return append(out, sec[q+int(size):]...), true
		}
		p = q + int(size)
	}
	return nil, false
}

// countFuncImports counts the functions in the import section.
func countFuncImports(sec []byte) (int, bool) {
	count, p, ok := uleb(sec, 0)
	if !ok {
		return 0, false
	}
	funcs := 0
	limits := func(p int) (int, bool) { // flags, min, and max if flagged
		if p >= len(sec) {
			return 0, false
		}
		fl := sec[p]
		_, p, ok := uleb(sec, p+1)
		if ok && fl&1 != 0 {
			_, p, ok = uleb(sec, p)
		}
		return p, ok
	}
	for c := 0; c < int(count); c++ {
		for range 2 { // module and field names
			l, q, ok := uleb(sec, p)
			if !ok {
				return 0, false
			}
			p = q + int(l)
		}
		if p >= len(sec) {
			return 0, false
		}
		kind := sec[p]
		p++
		switch kind {
		case 0: // a function: its type
			_, p, ok = uleb(sec, p)
			funcs++
		case 1: // a table: its element type, then limits
			p, ok = limits(p + 1)
		case 2: // a memory
			p, ok = limits(p)
		case 3: // a global: type and mutability
			p += 2
		default:
			return 0, false
		}
		if !ok {
			return 0, false
		}
	}
	return funcs, true
}

// uleb reads an unsigned LEB128 number at b[i].
func uleb(b []byte, i int) (uint64, int, bool) {
	var v uint64
	for s := uint(0); i < len(b) && s < 64; s += 7 {
		c := b[i]
		i++
		v |= uint64(c&0x7f) << s
		if c&0x80 == 0 {
			return v, i, true
		}
	}
	return 0, i, false
}
