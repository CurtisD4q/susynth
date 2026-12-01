//go:build linux || freebsd

package audio

import (
	"sync"
	"time"

	"github.com/jfreymuth/pulse"
)

// The lowlatency output plays through PulseAudio (or PipeWire's PulseAudio
// server) over its own protocol, asking for a 10 ms buffer where the other
// outputs keep 60 to 120 ms. With it the engine renders close to what is
// heard, so live input comes back out soon enough to play along to. A busy
// machine is likelier to click with it than with the others.

const lowLatencyName = "lowlatency"

type pulseSink struct {
	c    *pulse.Client
	play *pulse.PlaybackStream

	mu  sync.Mutex
	buf []float32
}

const (
	pulseOutLatency = 10 * time.Millisecond
	// pulseOutMax is the most it keeps unplayed; past it the oldest goes,
	// so sound never falls behind when the clocks drift
	pulseOutMax = 48000 * 60 / 1000 * 2
)

func lowLatencyWorks() bool { return systemInputWorks() }

func openLowLatency() (Sink, error) {
	c, err := pulse.NewClient(pulse.ClientApplicationName("susynth"), pulse.ClientTimeout(2*time.Second))
	if err != nil {
		return nil, err
	}
	s := &pulseSink{c: c}
	play, err := c.NewPlayback(pulse.Float32Reader(s.read), pulse.PlaybackStereo, pulse.PlaybackSampleRate(48000),
		pulse.PlaybackLatency(pulseOutLatency.Seconds()), pulse.PlaybackMediaName("susynth"))
	if err != nil {
		c.Close()
		return nil, err
	}
	s.play = play
	play.Start()
	return s, nil
}

// read is called by the server's thread for the next sound to play: what
// the engine has written, and silence where it has not kept up.
func (s *pulseSink) read(p []float32) (int, error) {
	s.mu.Lock()
	n := copy(p, s.buf)
	s.buf = append(s.buf[:0], s.buf[n:]...)
	s.mu.Unlock()
	clear(p[n:])
	return len(p), nil
}

func (s *pulseSink) Name() string           { return lowLatencyName }
func (s *pulseSink) Latency() time.Duration { return pulseOutLatency }

func (s *pulseSink) Write(frames []float32) error {
	s.mu.Lock()
	s.buf = append(s.buf, frames...)
	if over := len(s.buf) - pulseOutMax; over > 0 {
		over += over & 1
		s.buf = append(s.buf[:0], s.buf[over:]...)
	}
	s.mu.Unlock()
	return nil
}

func (s *pulseSink) Close() error {
	s.play.Stop()
	s.play.Close()
	s.c.Close()
	return nil
}
