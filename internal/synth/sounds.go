package synth

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	cm "github.com/CurtisD4q/min-contracts/media"
	pmedia "github.com/CurtisD4q/min-media"
)

// sounds reads every sound file susynth loads: the sample folder, an
// SFZ instrument's samples and Glicol's built-in samples. It is min-media's engine
// (WAV and FLAC today), so a format added there with Use, such as mp3 or
// ogg, becomes a sample format here with no other change.
var sounds = pmedia.New()

// isSoundFile says whether a file name has an ending susynth can read.
func isSoundFile(name string) bool {
	_, ok := sounds.For(name)
	return ok
}

// soundEndings lists the readable endings for messages: ".wav, .wave or .flac".
func soundEndings() string {
	ext := sounds.Extensions()
	if len(ext) < 2 {
		return strings.Join(ext, "")
	}
	return strings.Join(ext[:len(ext)-1], ", ") + " or " + ext[len(ext)-1]
}

// decodeSound reads a whole sound file, named name (only its ending is
// used), into an unprepared Sample at rate, or at the file's own (0). It is
// read in pieces, each laid out and brought to the rate as it comes, so that
// what is held is what is kept, and a file too long to hold is refused as
// soon as that much of it is read.
func decodeSound(name string, r io.ReadSeeker, rate int) (*Sample, error) {
	d, ok := sounds.For(name)
	if !ok {
		return nil, fmt.Errorf("only %s files can be loaded", soundEndings())
	}
	l := layer{rate: rate}
	f, err := pmedia.Stream(d, r, l.add)
	if err != nil {
		return nil, err
	}
	return l.sample(f)
}

var errTooLong = errors.New("too long to load")

// layer lays decoded sound out as a Sample: mono stays mono, a stereo file
// whose two channels are the same becomes mono, other stereo keeps both, and
// more channels are mixed to mono.
type layer struct {
	rate        int       // to bring it to; 0: the file's own
	of          cm.Format // the first piece's, which every piece is to have
	frames      int64
	left, right *resampler // right: nil while the two are the same
	l, r        []float32  // the piece, one channel each
}

func (y *layer) begin(f cm.Format) error {
	if f.Channels < 1 || f.Channels > 8 || f.Rate < 1000 || f.Rate > maxSampleRate {
		return fmt.Errorf("unsupported sound (%d Hz, %d channels)", f.Rate, f.Channels)
	}
	if y.rate == 0 {
		y.rate = f.Rate
	}
	y.of = f
	y.left = newResampler(f.Rate, y.rate)
	return nil
}

func (y *layer) add(f cm.Format, in []float32) error {
	if y.left == nil {
		if err := y.begin(f); err != nil {
			return err
		}
	}
	if f.Channels != y.of.Channels || f.Rate != y.of.Rate {
		// what was laid out so far was laid out for the first piece's: the
		// decoders here give one format for a whole file, and one that is
		// added (pmedia.Use) may not
		return fmt.Errorf("unsupported sound: it goes from %d Hz and %d channels to %d Hz and %d", y.of.Rate, y.of.Channels, f.Rate, f.Channels)
	}
	ch := f.Channels
	n := len(in) / ch
	y.frames += int64(n)
	switch ch {
	case 1:
		y.l = in
	case 2:
		y.l, y.r = room(y.l, n), room(y.r, n)
		same := y.right == nil
		for i := range n {
			y.l[i], y.r[i] = in[2*i], in[2*i+1]
			same = same && y.l[i] == y.r[i]
		}
		if !same && y.right == nil {
			y.right = y.left.clone() // the same as far as here
		}
	default:
		y.l = room(y.l, n)
		for i := range n {
			var sum float32
			for k := range ch {
				sum += in[i*ch+k]
			}
			y.l[i] = sum / float32(ch)
		}
	}
	if preparedFloats(y.frames, f.Rate, y.right != nil) > maxSampleTotal {
		return errTooLong
	}
	y.left.add(y.l)
	if y.right != nil {
		y.right.add(y.r)
	}
	return nil
}

func (y *layer) sample(f cm.Format) (*Sample, error) {
	if y.left == nil { // there is no sound in it
		if err := y.begin(f); err != nil {
			return nil, err
		}
	}
	s := &Sample{Rate: y.rate, Data: y.left.end()}
	if y.right != nil {
		s.Right = y.right.end()
	}
	return s, nil
}

func room(b []float32, n int) []float32 {
	if cap(b) < n {
		return make([]float32, n)
	}
	return b[:n]
}

var errTooBig = errors.New("the file is too big")

// openRegular opens a file to be read, and nothing that is not a file.
func openRegular(path string) (*os.File, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", filepath.Base(path))
	}
	return os.Open(path)
}

// readRegular reads a whole file of at most limit bytes (else errTooBig).
func readRegular(path string, limit int64) ([]byte, error) {
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errTooBig
	}
	return b, err
}

// readAudio reads and prepares a sound file.
func readAudio(path string) (*Sample, error) {
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s, err := decodeSound(path, f, PlayRate)
	if err != nil {
		return nil, err
	}
	s.prepare()
	return s, nil
}

// audioHeader reads a file's sample rate and length without decoding it.
func audioHeader(path string) (rate int, frames int64, err error) {
	rate, frames, _, err = soundHeader(path)
	return rate, frames, err
}

// soundHeader is audioHeader, with how many sides the sound has: 1 or 2.
func soundHeader(path string) (rate int, frames int64, sides int, err error) {
	in, err := sounds.Info(path)
	if err != nil {
		return 0, 0, 0, err
	}
	if in.Format.Rate < 1000 || in.Format.Rate > maxSampleRate {
		return 0, 0, 0, fmt.Errorf("unsupported sound (%d Hz)", in.Format.Rate)
	}
	if in.Frames < 0 {
		in.Frames = 0 // unknown until it is read
	}
	sides = 2
	if in.Format.Channels == 1 {
		sides = 1
	}
	return in.Format.Rate, in.Frames, sides, nil
}

// ParseWAV decodes WAV data (8, 16, 24 and 32-bit PCM, 32 and 64-bit
// float) at the file's own rate, laid out as layer does. The
// sample is not yet prepared. The input is untrusted: a damaged file is an
// error, never a panic, and a data length longer than the file gives what
// is there.
func ParseWAV(b []byte) (*Sample, error) {
	return decodeSound(".wav", bytes.NewReader(b), 0)
}

// sampleFromFLAC decodes FLAC data into a prepared Sample, laid out the
// way ParseWAV lays out WAV.
func sampleFromFLAC(b []byte) (*Sample, error) {
	s, err := decodeSound(".flac", bytes.NewReader(b), PlayRate)
	if err != nil {
		return nil, err
	}
	s.prepare()
	return s, nil
}

// SoundKind is the ending of the kind of sound file b is, by how it
// begins (".wav", ".flac"), and whether it is one that can be loaded and
// reads as sound: what comes from elsewhere is checked before it is kept.
func SoundKind(b []byte) (ext string, err error) {
	switch {
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		ext = ".wav"
	case len(b) >= 4 && string(b[:4]) == "fLaC":
		ext = ".flac"
	default:
		return "", fmt.Errorf("it is not a sound file that can be loaded (%s)", soundEndings())
	}
	// at its own rate: it is read to see that it is sound, and what is read is not kept
	if _, err := decodeSound("x"+ext, bytes.NewReader(b), 0); err != nil {
		return "", err
	}
	return ext, nil
}

// MaxSampleFile is the most bytes a sample's file may be.
const MaxSampleFile = maxSampleFile
