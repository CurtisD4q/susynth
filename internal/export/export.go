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
func Create(path string) (Writer, error) { return CreateTagged(path, Tags{}) }

// Tags say what a file of sound is: its title, who made it, and what it
// is part of. A FLAC and an MP3 carry them; a WAV has nowhere players
// agree to look, and is written without.
type Tags struct {
	Title, Artist, Album string
}

// clean is a tag as a file can carry it: one line, of a length a player
// shows.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

// each gives the tags that are said, by the names FLAC has for them.
func (t Tags) each(fn func(name, value string)) {
	for _, kv := range [][2]string{{"TITLE", t.Title}, {"ARTIST", t.Artist}, {"ALBUM", t.Album}} {
		if v := clean(kv[1]); v != "" {
			fn(kv[0], v)
		}
	}
}

// CreateTagged is Create for a file that says what it is.
func CreateTagged(path string, tags Tags) (Writer, error) {
	format, err := FormatOf(path)
	if err != nil {
		return nil, err
	}
	switch format {
	case ".flac":
		return newFLAC(path, tags)
	case ".mp3":
		return newMP3(path, tags)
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

func newFLAC(path string, tags Tags) (Writer, error) {
	var comments []string
	tags.each(func(name, value string) { comments = append(comments, name+"="+value) })
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := &flacWriter{f: f, w: bufio.NewWriterSize(f, 1<<16), pcm: pcm.NewEncoder(pcm.Int24)}
	if w.enc, err = flacenc.NewTagged(seeker{f, w.w}, engine.SampleRate, 2, 24, comments); err != nil {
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
func MP3Tool() (name string, args func(in, out string, tags Tags) []string, ok bool) {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p, func(in, out string, tags Tags) []string {
			a := []string{"-v", "error", "-nostdin", "-y", "-i", in, "-vn", "-f", "mp3", "-b:a", fmt.Sprintf("%dk", MP3Kbps)}
			tags.each(func(name, value string) { a = append(a, "-metadata", strings.ToLower(name)+"="+value) })
			return append(a, out)
		}, true
	}
	if p, err := exec.LookPath("lame"); err == nil {
		return p, func(in, out string, tags Tags) []string {
			a := []string{"--quiet", "-b", fmt.Sprint(MP3Kbps)}
			flag := map[string]string{"TITLE": "--tt", "ARTIST": "--ta", "ALBUM": "--tl"}
			tags.each(func(name, value string) { a = append(a, flag[name], value) })
			return append(a, in, out)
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

func newMP3(path string, tags Tags) (Writer, error) {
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
	return &mp3Writer{wav: wav, tmp: tmp, out: out, tool: tool, args: args(tmp, out, tags)}, nil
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
		return fmt.Errorf("%s did not make the MP3: %w %s", filepath.Base(w.tool), err, why)
	}
	return nil
}

// Plugins gives an engine that renders offline the plug-ins its chains
// play, with the sounds saved for them, waiting for each block of theirs
// as a render can. The caller calls what it returns when the render is
// done. Without plug-ins (no helper beside the program, or a system they
// do not run on) it is an error, and Glicol's own sound plays.
//
// What it returns says, as it closes them, what each plug-in did (PluginReport).
func Plugins(e *engine.Engine, saved map[string]plughost.Saved, warn func(string)) (done func() []PlugReport, err error) {
	s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true,
		Log: func(text string, isWarn bool) {
			if isWarn && warn != nil {
				warn(text)
			}
		}})
	if err != nil {
		return func() []PlugReport { return nil }, err
	}
	s.Keep(saved)
	e.SetPlugins(s)
	return func() []PlugReport {
		r := PluginReport(s.Plugs(), e.PluginUsers())
		e.SetPlugins(nil)
		s.Close()
		return r
	}, nil
}

// PlugReport is a line on what a plug-in did in a render. Warn is set
// when it did not do all it was asked: it would not load, crashed, or was
// late, so the render is not all it should be.
type PlugReport struct {
	Text string
	Warn bool
	// what the words say, for a program: it did not load, it made samples
	// that were not sound, or (an instrument) it made no sound at all
	NotLoaded, Broken, Silent bool
}

// PluginReport says what each plug-in did: "Nekobi (bass): played 412 notes".
// users are the chains and buses each is on, by name.
func PluginReport(views []plughost.PlugView, users map[string][]string) []PlugReport {
	var out []PlugReport
	for _, v := range views {
		r := PlugReport{Text: v.Name}
		if u := users[v.Name]; len(u) > 0 {
			r.Text += " (" + strings.Join(u, ", ") + ")"
		}
		instead := "Glicol's own synth played in its place"
		if v.Effect {
			instead = "the sound went through it unchanged"
		}
		switch v.State {
		case "stand-in":
			why := ""
			if v.Why != "" {
				why = ": " + v.Why
			}
			r.Text += ": did not load" + why + "; " + instead
			r.Warn, r.NotLoaded = true, true
		case "loading":
			r.Text += ": never finished loading; " + instead
			r.Warn, r.NotLoaded = true, true
		default:
			switch {
			case v.Effect:
				r.Text += fmt.Sprintf(": ran %d blocks", v.Blocks)
			case v.Notes == 0:
				r.Text += ": loaded, but was given no notes"
			default:
				r.Text += fmt.Sprintf(": played %d notes", v.Notes)
			}
			if v.Late > 0 {
				r.Text += fmt.Sprintf(", %d blocks too late to be heard", v.Late)
				r.Warn = true
			}
			if v.Bad > 0 {
				r.Text += fmt.Sprintf(", made %d samples that were not sound (not numbers, or far past full scale), which were made silent: its output cannot be trusted, so use another plug-in", v.Bad)
				r.Warn, r.Broken = true, true
			} else if v.Silent {
				r.Text += ", but it made no sound: check its controls (its volume, or a sample it needs)"
				r.Warn, r.Silent = true, true
			}
			if v.Crashes > 0 {
				r.Text += fmt.Sprintf(", crashed %d time(s) and was started again", v.Crashes)
				r.Warn = true
			}
		}
		out = append(out, r)
	}
	return out
}
