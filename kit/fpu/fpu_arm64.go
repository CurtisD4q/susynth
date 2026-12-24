package fpu

// Supported says whether this processor can be told to flush denormals.
const Supported = true

func getFPCR() uint64
func setFPCR(v uint64)

// FZ (bit 24): flush-to-zero mode.
const flushBits = 1 << 24

func flushOn() uint64 {
	old := getFPCR()
	setFPCR(old | flushBits)
	return old
}

func flushSet(v uint64) { setFPCR(v) }
