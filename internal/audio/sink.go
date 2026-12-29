// Package audio sends rendered PCM to the system. Where a PulseAudio or
// PipeWire server answers, "auto" plays to it over its own protocol, which
// says where playback has got to; otherwise the "native" backend uses oto
// (no external programs, no cgo), and if it cannot open a device, the
// engine falls back to piping raw PCM into pw-cat, paplay or aplay.
package audio

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/min-contracts/media"
	"github.com/CurtisD4q/susynth/internal/pcm"
)

// Sink consumes interleaved stereo 48 kHz float32 frames, full scale ±1.
// It is min-contracts media.Sink: Name, Write, Close, and Latency, the
// player's own buffering, used to line up the playhead.
type Sink = media.Sink

type backend struct {
	name    string
	bin     string
	args    []string
	latency time.Duration
	format  pcm.Format
}

// PipeWire and PulseAudio take float and convert for the device themselves.
// aplay gets dithered 16-bit: not every ALSA device takes float.
var backends = []backend{
	{"pipewire", "pw-cat", []string{"-p", "--rate", "48000", "--channels", "2", "--format", "f32", "--latency", "60ms", "-"}, 90 * time.Millisecond, pcm.Float32},
	{"pulseaudio", "paplay", []string{"--raw", "--format=float32le", "--rate=48000", "--channels=2", "--latency-msec=60"}, 90 * time.Millisecond, pcm.Float32},
	{"alsa", "aplay", []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", "48000", "-c", "2", "-B", "60000"}, 90 * time.Millisecond, pcm.Int16},
}

// Available lists the backend names whose player binary is installed.
func Available() []string {
	out := []string{"native"}
	for _, b := range backends {
		if _, err := exec.LookPath(b.bin); err == nil || (b.name == "pulseaudio" && lowLatencyWorks()) {
			out = append(out, b.name)
		}
	}
	if lowLatencyWorks() {
		out = append(out, lowLatencyName)
	}
	return out
}

// ErrServerGone is why an output's Write fails when the sound server it plays
// through has stopped, or been started again: Rejoin has it play once more.
var ErrServerGone = errors.New("the sound server has stopped")

// Rejoin opens the output called name (a Sink's Name) again after
// ErrServerGone. It fails while the server is not there, and opens no other
// output in its place.
func Rejoin(name string) (Sink, error) {
	if name == lowLatencyName {
		return openLowLatency()
	}
	return openPulseOut()
}

// Open starts a sink. name is "auto" (first available), a backend name, or
// "none". "none" returns a silent sink that still paces the engine.
func Open(name string) (Sink, error) {
	if name == "none" {
		return &nullSink{}, nil
	}
	if name == lowLatencyName {
		s, err := openLowLatency()
		if err != nil {
			return nil, fmt.Errorf("lowlatency audio: %w", err)
		}
		return s, nil
	}
	if name == "auto" {
		// a PulseAudio or PipeWire server: play to it over its own
		// protocol, which says where playback has got to, so the playhead
		// meets the sound (the native output can only guess)
		if s, err := openPulseOut(); err == nil {
			return s, nil
		}
	}
	var nativeErr error
	if name == "auto" || name == "native" {
		s, err := openNative()
		if err == nil {
			return s, nil
		}
		nativeErr = err
		if name == "native" {
			return nil, fmt.Errorf("native audio: %w", err)
		}
	}
	for _, b := range backends {
		if name != "auto" && name != b.name {
			continue
		}
		if b.name == "pulseaudio" {
			// over the server's own protocol: it says where playback has
			// got to (paplay starts a second or more late, by a different
			// amount each time); paplay if that fails
			if s, err := openPulseOut(); err == nil {
				return s, nil
			}
		}
		path, err := exec.LookPath(b.bin)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, b.args...)
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("%s: %w", b.bin, err)
		}
		return &pipeSink{name: b.name, cmd: cmd, in: in, latency: b.latency, enc: pcm.NewEncoder(b.format)}, nil
	}
	if name == "auto" {
		return nil, fmt.Errorf("no audio output: native: %w; no pw-cat/paplay/aplay found either", nativeErr)
	}
	return nil, fmt.Errorf("audio backend %q not available", name)
}

type pipeSink struct {
	name    string
	cmd     *exec.Cmd
	in      io.WriteCloser
	latency time.Duration
	buf     []byte
	enc     *pcm.Encoder
}

func (s *pipeSink) Name() string           { return s.name }
func (s *pipeSink) Latency() time.Duration { return s.latency }

func (s *pipeSink) Write(frames []float32) error {
	s.buf = s.enc.Append(s.buf[:0], frames)
	_, err := s.in.Write(s.buf)
	return err
}

func (s *pipeSink) Close() error {
	s.in.Close()
	done := make(chan struct{})
	go func() { s.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
		s.cmd.Process.Kill()
		<-done
	}
	return nil
}

type nullSink struct{}

func (*nullSink) Name() string           { return "silent" }
func (*nullSink) Write([]float32) error  { return nil }
func (*nullSink) Close() error           { return nil }
func (*nullSink) Latency() time.Duration { return 0 }

// DefaultLowLatencyBuffer is the buffer the lowlatency output asks the
// server for unless set otherwise.
// Soaked on two machines (a 2-core x86-64 Ubuntu 24.04 machine and the one
// it was written on), at ordinary priority and real-time: 10 ms, what it
// was, dropped out about once a second; 20 ms every few seconds; 30 ms
// now and then; 40 ms once in about five minutes of runs. Sound is then
// heard about 120 ms after it is made, half the usual outputs' 240.
const DefaultLowLatencyBuffer = 40 * time.Millisecond

var lowBuffer atomic.Int64 // the lowlatency output's buffer, in ns; 0 is the default

// SetLowLatencyBuffer sets the buffer the lowlatency output asks the
// server for, from the next time it opens. 0 is the default.
func SetLowLatencyBuffer(d time.Duration) { lowBuffer.Store(int64(max(d, 0))) }

// LowLatencyBuffer is the buffer the lowlatency output asks for.
func LowLatencyBuffer() time.Duration {
	if d := time.Duration(lowBuffer.Load()); d > 0 {
		return d
	}
	return DefaultLowLatencyBuffer
}

// Quickest is the output with the least delay between the engine and the
// ear, and whether this computer has it: the lowlatency output, where the
// sound server is one it can talk to.
func Quickest() (string, bool) { return lowLatencyName, lowLatencyWorks() }

// LowLatency says whether a sink is the quick one, which the engine can
// render close behind.
func LowLatency(s Sink) bool { return s != nil && s.Name() == lowLatencyName }
