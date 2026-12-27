package modhost

import (
	"context"

	"github.com/tetratelabs/wazero/experimental"
)

// A module's memory grows as it asks for more. As wazero gives it, growing
// makes a larger piece and copies all of the old into it: for a module with
// 200 MB that asks for a little more at every step, each asking is a pause,
// and one that gives notes ahead of time is then late with them (1.1 s for
// one step of a Ruby, where the worst of 24,000 was 12 ms without the
// copying: docs/design/notes-engine.md).
//
// inPlace has the module's memory stay where it is: all that it may ever
// have (maxPages) is set aside as addresses when it starts, which costs no
// memory, and what it asks for is made usable there. Where the system has
// no such thing, or will not give it, the memory is wazero's own, as before.
func inPlace(ctx context.Context) context.Context {
	if a := grower(); a != nil {
		return experimental.WithMemoryAllocator(ctx, a)
	}
	return ctx
}

// moved is memory that is copied as it grows, as wazero's own is: what a
// module has where its addresses could not be set aside.
type moved struct{ b []byte }

func (m *moved) Reallocate(size uint64) []byte {
	if size > uint64(cap(m.b)) {
		m.b = append(m.b[:cap(m.b)], make([]byte, size-uint64(cap(m.b)))...)
	}
	m.b = m.b[:size]
	return m.b
}

func (m *moved) Free() { m.b = nil }
