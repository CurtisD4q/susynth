//go:build !((linux || darwin) && (amd64 || arm64))

package rubyvm

import "github.com/tetratelabs/wazero/experimental"

// Elsewhere Ruby's memory is wazero's own: a slice in Go's heap.
func memoryAllocator() experimental.MemoryAllocator { return nil }
