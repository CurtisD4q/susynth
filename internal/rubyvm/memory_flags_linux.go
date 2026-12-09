//go:build linux && (amd64 || arm64)

package rubyvm

import "syscall"

// mapNoReserve: reserving addresses takes no swap until they are used.
const mapNoReserve = syscall.MAP_NORESERVE
