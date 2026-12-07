package fpu

// Supported says whether this processor can be told to flush denormals.
const Supported = true

func getMXCSR() uint32
func setMXCSR(v uint32)

// FTZ (bit 15): results that would be denormal become zero. DAZ (bit 6):
// denormal inputs are read as zero.
const flushBits = 1<<15 | 1<<6

func flushOn() uint64 {
	old := getMXCSR()
	setMXCSR(old | flushBits)
	return uint64(old)
}

func flushSet(v uint64) { setMXCSR(uint32(v)) }
