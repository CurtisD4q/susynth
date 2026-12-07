//go:build !amd64 && !arm64

package fpu

// Supported says whether this processor can be told to flush denormals.
const Supported = false

func flushOn() uint64 { return 0 }
func flushSet(uint64) {}
