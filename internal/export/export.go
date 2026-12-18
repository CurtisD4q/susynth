// Package export writes the program's sound to a file in the format the
// file's name asks for: WAV and FLAC, which keep every bit (FLAC in about
// half the room), and MP3, for sending. WAV and FLAC are written here; MP3
// is made by ffmpeg or lame, whichever the computer has.
package export

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/flacenc"
	"github.com/susynth/susynth-glicol/internal/pcm"
	"github.com/susynth/susynth-glicol/internal/plughost"
)

// Formats are the endings a file to write may have, the first the one
// offered.
var Formats = []string{".flac", ".mp3", ".wav"}

// MP3Kbps is the bit rate of an MP3 written.
const MP3Kbps = 192

// FormatOf is the format the file at path is written in, by its ending:
// ".wav", ".flac" or ".mp3".
func FormatOf(path string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".wav", ".flac", ".mp3":
		return ext, nil
	case "":
		return "", fmt.Errorf("%s has no ending to say its format: .flac, .mp3 or .wav", filepath.Base(path))
	}
	return "", fmt.Errorf("sound is written as .flac, .mp3 or .wav, not %s", ext)
}

// Writer takes sound as the engine gives it (stereo, interleaved, full
// scale ±1) and, closed, leaves the file whole.
type Writer interface {
	Write(samples []float32) error
	Close() error
}

// Create begins the file at path, in the format its ending asks for. A
// file that is there is written over. An MP3 needs ffmpeg or lame, and is
// refused here, before anything is rendered, when the computer has neither.
func Create(path string) (Writer, error) {
	format, err := FormatOf(path)
	if err != nil {
		return nil, err
	}
	switch format {
	case ".flac":
		return newFLAC(path)
	case ".mp3":
		return newMP3(path)
	}
	return engine.NewWavWriter(path, engine.SampleRate)
}

// flacWriter writes 24-bit FLAC: the samples a WAV of the same sound has.
type flacWriter struct {
	f    *os.File
	w    *bufio.Writer
	enc  *flacenc.Encoder
	pcm  *pcm.Encoder
	raw  []byte
	ints []int32
}

// seeker is a buffered file that can be gone back in: what is buffered is
// written out first.
type seeker struct {
	f *os.File
	w *bufio.Writer
}

func (s seeker) Write(p []byte) (int, error) { return s.w.Write(p) }
func (s seeker) Seek(off int64, whence int) (int64, error) {
	if err := s.w.Flush(); err != nil {
		return 0, err
	}
	return s.f.Seek(off, whence)
}

func newFLAC(path string) (Writer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := &flacWriter{f: f, w: bufio.NewWriterSize(f, 1<<16), pcm: pcm.NewEncoder(pcm.Int24)}
	if w.enc, err = flacenc.New(seeker{f, w.w}, engine.SampleRate, 2, 24); err != nil {
		f.Close()
		os.Remove(path)
		return nil, err
	}
	return w, nil
}

func (w *flacWriter) Write(s []float32) error {
	w.raw = w.pcm.Append(w.raw[:0], s) // dithered to 24 bits, as a WAV is
	w.ints = w.ints[:0]
	for i := 0; i+2 < len(w.raw); i += 3 {
		w.ints = append(w.ints, int32(w.raw[i])|int32(w.raw[i+1])<<8|int32(int8(w.raw[i+2]))<<16)
	}
	return w.enc.Write(w.ints)
}

func (w *flacWriter) Close() error {
	err := w.enc.Close()
	if ferr := w.w.Flush(); err == nil {
		err = ferr
	}
	if cerr := w.f.Close(); err == nil {
		err = cerr
	}
	return err
}

// MP3Tool is the program that makes MP3s on this computer, and how it is
// run to make out from the WAV file in: ffmpeg, or else lame. Not ok when
// neither is installed.
func MP3Tool() (name string, args func(in, out string) []string, ok bool) {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p, func(in, out string) []string {
			return []string{"-v", "error", "-nostdin", "-y", "-i", in, "-vn", "-f", "mp3", "-b:a", fmt.Sprintf("%dk", MP3Kbps), out}
		}, true
	}
	if p, err := exec.LookPath("lame"); err == nil {
		return p, func(in, out string) []string {
			return []string{"--quiet", "-b", fmt.Sprint(MP3Kbps), in, out}
		}, true
	}
	return "", nil, false
}

// ErrNoMP3 is what Create gives for an MP3 on a computer with nothing to
// make one.
var ErrNoMP3 = errors.New("an MP3 is made by ffmpeg or lame, and neither is installed on this computer: install one (ffmpeg.org), or export .flac or .wav, which need nothing")

// mp3Writer writes the sound as a WAV beside where the MP3 will be, and
// has the tool make the MP3 from it at the end.
type mp3Writer struct {
	wav      *engine.WavWriter
	tmp, out string
	tool     string
	args     []string
}

func newMP3(path string) (Writer, error) {
	tool, args, ok := MP3Tool()
	if !ok {
		return nil, ErrNoMP3
	}
	out, err := filepath.Abs(path) // a whole path: no name of ours is read as an option
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(out), ".export-*.wav")
	if err != nil {
		return nil, err
	}
	tmp := f.Name()
	f.Close()
	wav, err := engine.NewWavWriter(tmp, engine.SampleRate)
	if err != nil {
		os.Remove(tmp)
		return nil, err
	}
	return &mp3Writer{wav: wav, tmp: tmp, out: out, tool: tool, args: args(tmp, out)}, nil
}

func (w *mp3Writer) Write(s []float32) error { return w.wav.Write(s) }

func (w *mp3Writer) Close() error {
	defer os.Remove(w.tmp)
	if err := w.wav.Close(); err != nil {
		return err
	}
	if said, err := exec.Command(w.tool, w.args...).CombinedOutput(); err != nil {
		os.Remove(w.out)
		why := strings.TrimSpace(string(said))
		if i := strings.IndexByte(why, '\n'); i >= 0 {
			why = why[:i]
		}
		return fmt.Errorf("%s did not make the MP3: %v %s", filepath.Base(w.tool), err, why)
	}
	return nil
}

// Plugins gives an engine that renders offline the plug-ins its chains
// play, with the sounds saved for them, waiting for each block of theirs
// as a render can. The caller calls what it returns when the render is
// done. Without plug-ins (no helper beside the program, or a system they
// do not run on) it is an error, and Glicol's own sound plays.
func Plugins(e *engine.Engine, saved map[string]plughost.Saved, warn func(string)) (done func(), err error) {
	s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true,
		Log: func(text string, isWarn bool) {
			if isWarn && warn != nil {
				warn(text)
			}
		}})
	if err != nil {
		return func() {}, err
	}
	s.Keep(saved)
	e.SetPlugins(s)
	return func() {
		e.SetPlugins(nil)
		s.Close()
	}, nil
}
