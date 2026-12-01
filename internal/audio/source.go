package audio

import (
	"errors"
	"time"

	"github.com/CurtisD4q/pmin-contracts/media"
)

// Source records sound: the input twin of Sink. It fills frames with
// interleaved stereo 48 kHz float32 samples, full scale ±1, and says how
// many samples it wrote. It is pmin-contracts media.Source.
type Source = media.Source

// ErrNoInput means live audio input is not available. It is not yet on any
// system: OpenInput is where each system's recorder will be added (PulseAudio
// or PipeWire on Linux, Core Audio on macOS, WASAPI on Windows).
var ErrNoInput = errors.New("live audio input is not supported yet")

// InputAvailable lists the input backends this machine has. None yet.
func InputAvailable() []string { return nil }

// OpenInput starts recording from an input backend by name, "auto" for
// the first that works, or "none" for a silent source that still paces
// whoever reads it.
func OpenInput(name string) (Source, error) {
	if name == "none" {
		return &silentSource{}, nil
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
