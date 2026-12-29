//go:build linux || freebsd

package audio

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jfreymuth/pulse"
	"github.com/jfreymuth/pulse/proto"
)

// The lowlatency output plays through PulseAudio (or PipeWire's PulseAudio
// server) over its own protocol, asking for a small buffer (40 ms unless
// set otherwise) where the other outputs keep 60 to 120 ms. With it the engine renders close to what is
// heard, so live input comes back out soon enough to play along to. A busy
// machine is likelier to click with it than with the others. The
// pulseaudio output is the same with the usual buffers.

const lowLatencyName = "lowlatency"

// pulseSink plays through PulseAudio (or PipeWire's PulseAudio server)
// over its own protocol. As the lowlatency output it keeps that buffer
// with the server and drops the oldest sound past pulseOutMax, so it never falls
// behind; as the pulseaudio output it keeps 60 ms, and Write waits while
// pulseAhead is queued, as the other players do. Either way it asks the
// server where playback has got to (Heard), so the playhead follows the
// sound and not a guess at the server's delay.
type pulseSink struct {
	c    *pulse.Client
	play *pulse.PlaybackStream
	name string
	low  bool          // lowlatency: drop the oldest, never wait
	lat  time.Duration // the buffer asked of the server
	most int           // lowlatency: the most kept unplayed (samples), past which the oldest goes

	mu     sync.Mutex
	more   *sync.Cond // Write waits on it while pulseAhead is queued
	buf    []float32
	closed bool
	lost   error // the server is gone, and why it is thought so: Write says it
	stop   chan struct{}
	track  playTrack
}

const (
	// pulseOutMax is the least the lowlatency output keeps unplayed
	// before the oldest goes (three times its buffer, if more), so sound
	// never falls behind when the clocks drift
	pulseOutMax = 48000 * 60 / 1000 * 2

	pulseLatency = 60 * time.Millisecond // the pulseaudio output's buffer with the server
	// the most it keeps queued here before Write waits. The engine keeps
	// its own look-ahead (100 ms) in front of what the server has taken,
	// so this is only met if something has gone wrong
	pulseAhead = 250 * time.Millisecond
	pulseAsk   = 50 * time.Millisecond // how often it asks where playback is
)

func lowLatencyWorks() bool { return systemInputWorks() }

func openLowLatency() (Sink, error) { return openPulse(lowLatencyName, true) }

// openPulseOut is the pulseaudio output over the server's protocol.
func openPulseOut() (Sink, error) { return openPulse("pulseaudio", false) }

func openPulse(name string, low bool) (Sink, error) {
	c, err := pulse.NewClient(pulse.ClientApplicationName("susynth"), pulse.ClientTimeout(2*time.Second))
	if err != nil { // once more: a server can turn away one try and take the next
		c, err = pulse.NewClient(pulse.ClientApplicationName("susynth"), pulse.ClientTimeout(2*time.Second))
	}
	if err != nil {
		return nil, err
	}
	s := &pulseSink{c: c, name: name, low: low, stop: make(chan struct{})}
	s.more = sync.NewCond(&s.mu)
	lat := pulseLatency
	if low {
		lat = LowLatencyBuffer()
		s.most = max(pulseOutMax, int(3*lat.Seconds()*48000)*2)
	}
	s.lat = lat
	play, err := c.NewPlayback(pulse.Float32Reader(s.read), pulse.PlaybackStereo, pulse.PlaybackSampleRate(48000),
		pulse.PlaybackLatency(lat.Seconds()), pulse.PlaybackMediaName("susynth"))
	if err != nil {
		c.Close()
		return nil, err
	}
	s.play = play
	play.Start()
	go s.ask()
	return s, nil
}

// read is called by the server's thread for the next sound to play: what
// the engine has written, and silence where it has not kept up.
func (s *pulseSink) read(p []float32) (int, error) {
	s.mu.Lock()
	n := copy(p, s.buf)
	s.buf = append(s.buf[:0], s.buf[n:]...)
	s.more.Broadcast()
	s.mu.Unlock()
	clear(p[n:])
	s.track.gave(len(p)/2, (len(p)-n)/2)
	return len(p), nil
}

// ask asks the server, every pulseAsk, which frame is leaving the
// speakers: what it has read of the stream, less the sink's own delay.
func (s *pulseSink) ask() {
	t := time.NewTicker(pulseAsk)
	defer t.Stop()
	var dryFor, playedFor uint64
	var no refusals
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		var r proto.GetPlaybackLatencyReply
		sent := time.Now()
		if err := s.c.RawRequest(&proto.GetPlaybackLatency{StreamIndex: s.play.StreamIndex(), Time: protoTime(sent)}, &r); err != nil {
			if no.gone(err) {
				s.lose(err)
				return
			}
			continue
		}
		no = 0
		back := time.Now()
		if back.Sub(sent) > 20*time.Millisecond {
			continue // too slow an answer to say when it was true
		}
		// The server's own buffer running dry is a gap in the sound that
		// nothing here would see: it says for how long it has been dry,
		// and for how long it has played since it last was.
		switch {
		case r.UnderrunFor > dryFor:
			s.track.ranDry(int64(r.UnderrunFor-dryFor)/8 + 1)
		case r.PlayingFor < playedFor && r.Running:
			s.track.ranDry(1) // dry and going again between two looks
		}
		dryFor, playedFor = r.UnderrunFor, r.PlayingFor
		at := sent.Add(back.Sub(sent) / 2)
		frame := r.ReadIndex/8 - int64(r.Latency)*48000/1_000_000
		s.track.report(frame, at)
	}
}

// refusals counts the times in a row that the server did not say where
// playback is.
type refusals int

// gone reports whether the server is gone, as err is what came of one more
// question. A connection that has ended does not come back. A server that is there
// can be too busy to answer once, or say that it does not know the stream as
// it moves it: three times in a row it has none, or has stopped.
func (n *refusals) gone(err error) bool {
	*n++
	var said proto.Error
	return *n >= 3 || !errors.Is(err, context.DeadlineExceeded) && !errors.As(err, &said)
}

// lose has Write say that the server is gone.
func (s *pulseSink) lose(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lost == nil && !s.closed {
		s.lost = fmt.Errorf("%w (%w)", ErrServerGone, err)
	}
	s.more.Broadcast()
}

func protoTime(t time.Time) proto.Time {
	return proto.Time{Seconds: uint32(t.Unix()), Microseconds: uint32(t.Nanosecond() / 1000)}
}

func (s *pulseSink) Name() string { return s.name }

// Latency is the guess until the server has said where playback is; the
// engine then follows Heard.
func (s *pulseSink) Latency() time.Duration {
	if s.low {
		return s.lat
	}
	return pulseLatency + pulseAhead/2
}

func (s *pulseSink) Heard() (int64, time.Time, bool) { return s.track.Heard() }

func (s *pulseSink) Pulled() (frames, short, later int64, at time.Time, ok bool) {
	frames, short, later, at, ok = s.track.Pulled()
	if s.low {
		later = 0 // it leaves out what is over, to stay in time
	}
	return frames, short, later, at, ok
}

func (s *pulseSink) Write(frames []float32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.low {
		most := int(pulseAhead.Seconds()*48000) * 2
		for len(s.buf) > most && !s.closed && s.lost == nil {
			s.more.Wait()
		}
	}
	if s.closed {
		return errors.New("audio output closed")
	}
	if s.lost != nil {
		return s.lost
	}
	s.buf = append(s.buf, frames...)
	if s.low {
		if over := len(s.buf) - s.most; over > 0 {
			over += over & 1
			s.buf = append(s.buf[:0], s.buf[over:]...)
			s.track.dropped(over / 2)
		}
	}
	return nil
}

func (s *pulseSink) Close() error {
	s.mu.Lock()
	s.closed = true
	s.more.Broadcast()
	s.mu.Unlock()
	close(s.stop)
	s.play.Stop()
	s.play.Close()
	s.c.Close()
	return nil
}
