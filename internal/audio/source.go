package audio

import (
	"errors"
	"fmt"
	"time"

	"github.com/CurtisD4q/pmin-contracts/media"
)

// Source records sound: the input twin of Sink. It fills frames with
// interleaved stereo 48 kHz float32 samples, full scale ±1, and says how
// many samples it wrote. It is pmin-contracts media.Source.
type Source = media.Source

// ErrNoInput means live audio input is not available here: on Linux, no
// PulseAudio or PipeWire server answered; on macOS and Windows, the system
// would not open an input (no device, or no permission to record).
var ErrNoInput = errors.New("live audio input is not available here")

// InputAvailable lists the input backends this machine has.
func InputAvailable() []string {
	if systemInputWorks() {
		return []string{systemInputName()}
	}
	return nil
}

// OpenInput starts recording from an input backend by name: "auto" for
// this system's (PulseAudio or PipeWire on Linux, Core Audio on macOS,
// the wave-in device on Windows), that backend's own name, or "none" for a
// silent source that still paces whoever reads it. It records stereo at
// 48 kHz from the system's default input.
func OpenInput(name string) (Source, error) {
	switch name {
	case "none":
		return &silentSource{}, nil
	case "auto", systemInputName():
		s, err := openSystemInput()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNoInput, err)
		}
		return s, nil
	}
	return nil, ErrNoInput
}

// silentSource gives silence at the speed sound would arrive.
type silentSource struct {
	start time.Time
	read  int64 // stereo frames given so far
}

func (*silentSource) Name() string           { return "silent" }
func (*silentSource) Close() error           { return nil }
func (*silentSource) Latency() time.Duration { return 0 }

func (s *silentSource) Read(frames []float32) (int, error) {
	if s.start.IsZero() {
		s.start = time.Now()
	}
	n := len(frames) &^ 1
	clear(frames[:n])
	s.read += int64(n / 2)
	due := s.start.Add(time.Duration(s.read) * time.Second / 48000)
	if d := time.Until(due); d > 0 {
		time.Sleep(d)
	}
	return n, nil
}
