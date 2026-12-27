//go:build !unix

package modhost

import "github.com/tetratelabs/wazero/experimental"

// grower gives memory that grows in place: not on this system, where a
// module's memory is wazero's own.
func grower() experimental.MemoryAllocator { return nil }
