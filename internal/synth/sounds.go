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
//
// A file may have twice as many samples in it as susynth holds, for one at
// twice the rate, or of the same sound on both sides, takes half the room.
var sounds = pmedia.NewMax(maxSound)

// maxSound is the most samples read of one file, all channels counted. (A
// variable so that a test need not read that many.)
var maxSound = 2 * maxSampleTotal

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
// used), into an unprepared Sample.
func decodeSound(name string, r io.ReadSeeker) (*Sample, error) {
	d, ok := sounds.For(name)
	if !ok {
		return nil, fmt.Errorf("only %s files can be loaded", soundEndings())
	}
	if in, err := d.Info(r); err == nil { // else Decode says what is wrong with it
		if held, ok := pmedia.NewMax(mostSamples(in.Format)).For(name); ok {
			d = held // not a format that was added: that one is as it is
		}
	}
	c, err := d.Decode(r)
	if err != nil {
		return nil, err
	}
	return sampleFromClip(c)
}

// mostSamples is how many samples, all channels counted, a file of this
// format may have and still be held once it is prepared (prepareLoaded):
// a longer one is refused as it is read, and not after. A stereo file is
// given the length of one whose two channels are the same.
func mostSamples(f cm.Format) int {
	if f.Channels < 1 || f.Rate < 1 {
		return maxSound
	}
	frames := maxSampleTotal/preparedCopies*float64(f.Rate)/PlayRate + 1
	return int(min(float64(maxSound), frames*float64(f.Channels)))
}

// sampleFromClip lays decoded sound out as a Sample: mono stays mono, a
// stereo file whose two channels are the same becomes mono, other stereo
// keeps both, and more channels are mixed to mono.
func sampleFromClip(c cm.Clip) (*Sample, error) {
	ch, rate := c.Format.Channels, c.Format.Rate
	if ch < 1 || ch > 8 || rate < 1000 || rate > maxSampleRate {
		return nil, fmt.Errorf("unsupported sound (%d Hz, %d channels)", rate, ch)
	}
	frames := c.Frames()
	in := c.Samples
	s := &Sample{Rate: rate}
	switch ch {
	case 1:
		s.Data = in[:frames:frames]
	case 2:
		l, r := make([]float32, frames), make([]float32, frames)
		same := true
		for i := 0; i < frames; i++ {
			l[i], r[i] = in[2*i], in[2*i+1]
			same = same && l[i] == r[i]
		}
		s.Data = l
		if !same {
			s.Right = r
		}
	default:
		out := make([]float32, frames)
		for i := 0; i < frames; i++ {
			var sum float32
			for k := 0; k < ch; k++ {
				sum += in[i*ch+k]
			}
			out[i] = sum / float32(ch)
		}
		s.Data = out
	}
	return s, nil
}

// prepareLoaded refuses a sample too long to hold and resamples the rest.
func prepareLoaded(s *Sample) (*Sample, error) {
	if s.prepared() > maxSampleTotal {
		return nil, errors.New("too long to load")
	}
	s.prepare()
	return s, nil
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
	s, err := decodeSound(path, f)
	if err != nil {
		return nil, err
	}
	return prepareLoaded(s)
}

// audioHeader reads a file's sample rate and length without decoding it.
func audioHeader(path string) (rate int, frames int64, err error) {
	in, err := sounds.Info(path)
	if err != nil {
		return 0, 0, err
	}
	if in.Format.Rate < 1000 || in.Format.Rate > maxSampleRate {
		return 0, 0, fmt.Errorf("unsupported sound (%d Hz)", in.Format.Rate)
	}
	if in.Frames < 0 {
		in.Frames = 0 // unknown until it is read
	}
	return in.Format.Rate, in.Frames, nil
}

// ParseWAV decodes WAV data (8, 16, 24 and 32-bit PCM, 32 and 64-bit
// float) at the file's own rate, laid out as sampleFromClip says. The
// sample is not yet prepared. The input is untrusted: a damaged file is an
// error, never a panic, and a data length longer than the file gives what
// is there.
func ParseWAV(b []byte) (*Sample, error) {
	return decodeSound(".wav", bytes.NewReader(b))
}

// sampleFromFLAC decodes FLAC data into a prepared Sample, laid out the
// way ParseWAV lays out WAV.
func sampleFromFLAC(b []byte) (*Sample, error) {
	s, err := decodeSound(".flac", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return prepareLoaded(s)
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
	if _, err := decodeSound("x"+ext, bytes.NewReader(b)); err != nil {
		return "", err
	}
	return ext, nil
}

// MaxSampleFile is the most bytes a sample's file may be.
const MaxSampleFile = maxSampleFile
