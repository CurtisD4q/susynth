//go:build linux || freebsd

package audio

import (
	"errors"
	"sync"
	"time"

	"github.com/jfreymuth/pulse"
)

// pulseSource records from PulseAudio, or PipeWire's PulseAudio server,
// over its own protocol (no C library, no other program).
type pulseSource struct {
	c   *pulse.Client
	rec *pulse.RecordStream

	mu     sync.Mutex
	more   *sync.Cond
	buf    []float32 // what has come in and not yet been read
	closed bool
}

// pulseQueue is the most it keeps unread: half a second. Older sound is
// dropped, so a reader that stalls catches up instead of falling behind.
const pulseQueue = 48000 / 2 * 2

func systemInputName() string { return "pulseaudio" }

func systemInputWorks() bool {
	c, err := pulse.NewClient(pulse.ClientApplicationName("susynth-sonicpi"), pulse.ClientTimeout(500*time.Millisecond))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func openSystemInput() (Source, error) {
	c, err := pulse.NewClient(pulse.ClientApplicationName("susynth-sonicpi"), pulse.ClientTimeout(2*time.Second))
	if err != nil {
		return nil, err
	}
	s := &pulseSource{c: c}
	s.more = sync.NewCond(&s.mu)
	rec, err := c.NewRecord(pulse.Float32Writer(s.write), pulse.RecordStereo, pulse.RecordSampleRate(48000),
		pulse.RecordLatency(0.005), pulse.RecordMediaName("susynth-sonicpi live input"))
	if err != nil {
		c.Close()
		return nil, err
	}
	if rec.SampleRate() != 48000 || rec.Channels() != 2 {
		rec.Close()
		c.Close()
		return nil, errors.New("the server would not record stereo at 48 kHz")
	}
	s.rec = rec
	rec.Start()
	return s, nil
}

func (s *pulseSource) write(p []float32) (int, error) {
	s.mu.Lock()
	s.buf = append(s.buf, p...)
	if over := len(s.buf) - pulseQueue; over > 0 {
		over += over & 1
		s.buf = append(s.buf[:0], s.buf[over:]...)
	}
	s.mu.Unlock()
	s.more.Broadcast()
	return len(p), nil
}

func (s *pulseSource) Name() string           { return "pulseaudio" }
func (s *pulseSource) Latency() time.Duration { return 5 * time.Millisecond }

// Read waits for sound, then gives as much as fits, in whole frames.
func (s *pulseSource) Read(frames []float32) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.buf) < 2 && !s.closed {
		if s.rec.Closed() {
			s.closed = true
			break
		}
		s.more.Wait()
	}
	if s.closed && len(s.buf) == 0 {
		return 0, errors.New("the input stream ended")
	}
	n := copy(frames[:len(frames)&^1], s.buf)
	n &^= 1
	s.buf = append(s.buf[:0], s.buf[n:]...)
	return n, nil
}

func (s *pulseSource) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.more.Broadcast()
	s.rec.Close()
	s.c.Close()
	return nil
}
