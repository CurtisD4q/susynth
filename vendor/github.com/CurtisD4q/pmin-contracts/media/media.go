// Package media is the shape of sound: the format of a stream of samples,
// a clip of decoded sound, what a sound file holds, the Decoder that reads
// one, and the Sink and Source that play and record. Decoding is
// pmin-media's; finding sound devices is pmin-sys/sound's. A program
// plugs the real ones in.
//
// Samples are always float32, full scale ±1, with channels interleaved
// (left, right, left, right for stereo), whatever the file or device
// stores. SampleType says only what a file or device holds.
package media

import (
	"errors"
	"fmt"
	"io"
	"time"
)

// SampleType is how one sample is stored in a file or by a device.
type SampleType int

const (
	UnknownSample SampleType = iota
	Int8
	Int16
	Int24
	Int32
	Float32
	Float64
)

// Bits is the size of one stored sample, 0 when unknown.
func (t SampleType) Bits() int {
	switch t {
	case Int8:
		return 8
	case Int16:
		return 16
	case Int24:
		return 24
	case Int32, Float32:
		return 32
	case Float64:
		return 64
	}
	return 0
}

// String says it the way a person reads it: "24-bit", "32-bit float".
func (t SampleType) String() string {
	switch t {
	case Float32, Float64:
		return fmt.Sprintf("%d-bit float", t.Bits())
	case UnknownSample:
		return "unknown"
	}
	return fmt.Sprintf("%d-bit", t.Bits())
}

// Format is the shape of a stream of samples.
type Format struct {
	Rate     int        `json:"rate"`     // frames per second: 44100, 48000
	Channels int        `json:"channels"` // 1 mono, 2 stereo
	Sample   SampleType `json:"sample,omitempty"`
}

// The most rates and channels a format may say; more is a broken file.
const (
	MaxRate     = 768000
	MaxChannels = 64
)

// Check says what is wrong with f, or nil.
func (f Format) Check() error {
	switch {
	case f.Rate <= 0 || f.Rate > MaxRate:
		return fmt.Errorf("sample rate %d is not usable", f.Rate)
	case f.Channels <= 0 || f.Channels > MaxChannels:
		return fmt.Errorf("%d channels is not usable", f.Channels)
	}
	return nil
}

// String says it in words: "48000 Hz, stereo, 24-bit".
func (f Format) String() string {
	ch := fmt.Sprintf("%d channels", f.Channels)
	switch f.Channels {
	case 1:
		ch = "mono"
	case 2:
		ch = "stereo"
	}
	s := fmt.Sprintf("%d Hz, %s", f.Rate, ch)
	if f.Sample != UnknownSample {
		s += ", " + f.Sample.String()
	}
	return s
}

// Clip is decoded sound held in memory.
type Clip struct {
	Format Format
	// Samples are interleaved, full scale ±1.
	Samples []float32
}

// Frames is the number of sample frames (one sample per channel).
func (c Clip) Frames() int {
	if c.Format.Channels <= 0 {
		return 0
	}
	return len(c.Samples) / c.Format.Channels
}

// Duration is how long the clip plays at its own rate.
func (c Clip) Duration() time.Duration {
	return framesToDuration(int64(c.Frames()), c.Format.Rate)
}

// Info is what a sound file holds, read without decoding all of it.
type Info struct {
	// Container is the kind of file: "wav", "flac".
	Container string `json:"container"`
	Format    Format `json:"format"`
	// Frames is the length in sample frames, -1 when the file does not say.
	Frames int64 `json:"frames"`
}

// Duration is how long the file plays, 0 when its length is unknown.
func (i Info) Duration() time.Duration {
	return framesToDuration(i.Frames, i.Format.Rate)
}

func framesToDuration(frames int64, rate int) time.Duration {
	if frames <= 0 || rate <= 0 {
		return 0
	}
	return time.Duration(frames) * time.Second / time.Duration(rate)
}

// ErrUnsupported is returned (wrapped) when no decoder takes a file, or a
// decoder meets a variant of its format it does not read.
var ErrUnsupported = errors.New("sound format not supported")

// Decoder reads one kind of sound file.
type Decoder interface {
	// Name is the kind of file: "wav", "flac".
	Name() string
	// Extensions are the file name endings it takes, lower case with the
	// dot: ".wav", ".wave".
	Extensions() []string
	// Info reads the header only.
	Info(r io.ReadSeeker) (Info, error)
	// Decode reads the whole file.
	Decode(r io.ReadSeeker) (Clip, error)
}

// Engine reads sound files with whichever decoders it has. pmin-media is
// one; a program plugs it into a module that shows or plays sound.
type Engine interface {
	// Decoders lists what it reads, in the order it tries them.
	Decoders() []Decoder
	// For finds the decoder for a file name by its ending.
	For(name string) (Decoder, bool)
	// Info reads a file's header.
	Info(path string) (Info, error)
	// Load decodes a whole file.
	Load(path string) (Clip, error)
}

// Sink plays sound: interleaved frames in the format agreed when it was
// opened.
type Sink interface {
	// Name is what a person reads: "pipewire", "silent".
	Name() string
	Write(frames []float32) error
	Close() error
	// Latency is the device's own buffering, used to line up what is
	// shown with what is heard.
	Latency() time.Duration
}

// Source records sound: it fills frames, interleaved in the format agreed
// when it was opened, and says how many samples it wrote.
type Source interface {
	Name() string
	Read(frames []float32) (int, error)
	Close() error
	// Latency is how long ago the first sample of a Read was heard by the
	// device, used to line a recording up with what was playing.
	Latency() time.Duration
}

// DeviceKind is what a device carries.
type DeviceKind string

const (
	Audio DeviceKind = "audio"
	MIDI  DeviceKind = "midi"
)

// Device is one sound or MIDI device the system has.
type Device struct {
	Kind DeviceKind `json:"kind"`
	// ID is what a program opens it by: "hw:1,0", "/dev/snd/midiC1D0".
	ID string `json:"id"`
	// Name is what a person reads: "Scarlett 2i2 USB".
	Name     string `json:"name"`
	Card     int    `json:"card"`
	Device   int    `json:"device"`
	Playback bool   `json:"playback,omitempty"` // sound out, or MIDI out
	Capture  bool   `json:"capture,omitempty"`  // sound in, or MIDI in
	// Path is the device file, when there is one.
	Path string `json:"path,omitempty"`
}

// Directions says which ways a device works, in words: "in and out".
func (d Device) Directions() string {
	switch {
	case d.Playback && d.Capture:
		return "in and out"
	case d.Playback:
		return "out"
	case d.Capture:
		return "in"
	}
	return "none"
}
