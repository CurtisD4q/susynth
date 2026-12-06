//go:build !(linux || freebsd)

package audio

import "errors"

const lowLatencyName = "lowlatency"

func lowLatencyWorks() bool { return false }

func openLowLatency() (Sink, error) {
	return nil, errors.New("the lowlatency output needs PulseAudio or PipeWire (Linux)")
}

func openPulseOut() (Sink, error) {
	return nil, errors.New("PulseAudio's own protocol is used on Linux only")
}
