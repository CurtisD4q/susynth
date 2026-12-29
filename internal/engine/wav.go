package engine

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/CurtisD4q/susynth/internal/pcm"
)

// WavWriter streams stereo 24-bit PCM to a WAV file (dithered from the
// engine's float output) and patches the header each second and on Close. 24 bits keep
// everything the engine makes: the floor sits ~144 dB down.
type WavWriter struct {
	f      wavFile
	path   string
	w      *bufio.Writer
	enc    *pcm.Encoder
	sr     int
	frames int64
	told   int64 // the frames that the header in the file was last told of
	buf    []byte
}

const (
	wavHeader        = 44
	wavBytesPerFrame = 6 // two 24-bit samples
)

// wavFile is the file a WavWriter writes: an *os.File, or in a test one
// on a disk that fills.
type wavFile interface {
	io.WriteCloser
	io.WriterAt
	Stat() (os.FileInfo, error)
	Truncate(size int64) error
}

// createWav makes the file; a test puts its own in place of it.
var createWav = func(path string) (wavFile, error) { return os.Create(path) }

// NewWavWriter creates path and writes a placeholder header. When it
// cannot, it leaves no file.
func NewWavWriter(path string, sr int) (*WavWriter, error) {
	f, err := createWav(path)
	if err != nil {
		return nil, err
	}
	w := &WavWriter{f: f, path: path, w: bufio.NewWriterSize(f, 1<<16), enc: pcm.NewEncoder(pcm.Int24), sr: sr}
	if _, err := f.Write(w.header()); err != nil {
		w.settle()
		f.Close()
		return nil, err
	}
	return w, nil
}

func (w *WavWriter) header() []byte {
	// A WAV's header has room for 4 GB: about 4 hours 8 minutes. A longer
	// one gives the largest number there is, which other programs take as
	// "to the end of the file" (ffmpeg), or play as far as it reaches.
	data, all := uint32(math.MaxUint32), uint32(math.MaxUint32)
	if n := w.frames * wavBytesPerFrame; n <= math.MaxUint32-(wavHeader-8) {
		data, all = uint32(n), uint32(n)+wavHeader-8
	}
	h := make([]byte, wavHeader)
	copy(h[0:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], all)
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1) // PCM
	binary.LittleEndian.PutUint16(h[22:], 2) // channels
	binary.LittleEndian.PutUint32(h[24:], uint32(w.sr))
	binary.LittleEndian.PutUint32(h[28:], uint32(w.sr*wavBytesPerFrame))
	binary.LittleEndian.PutUint16(h[32:], wavBytesPerFrame)
	binary.LittleEndian.PutUint16(h[34:], 24)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], data)
	return h
}

// Write appends interleaved stereo samples (full scale ±1).
func (w *WavWriter) Write(s []float32) error {
	w.buf = w.enc.Append(w.buf[:0], s)
	if _, err := w.w.Write(w.buf); err != nil {
		return err
	}
	w.frames += int64(len(s) / 2)
	if w.frames-w.told < int64(w.sr) {
		return nil
	}
	// Once a second the file is made whole as far as it is: were susynth or the computer to end now,
	// it would be played up to here.
	w.told = w.frames
	if err := w.w.Flush(); err != nil {
		return err
	}
	_, err := w.f.WriteAt(w.header(), 0)
	return err
}

// Frames returns the number of stereo frames written so far; after a
// Close that failed, those the file holds.
func (w *WavWriter) Frames() int64 { return w.frames }

// settle makes what is counted what the file holds, after a write that
// failed: what was still waiting to be written is not in it, and it may
// end inside a frame, which is cut off. A file that holds no frame at all
// is removed.
func (w *WavWriter) settle() {
	st, err := w.f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return
	}
	w.frames = max(st.Size()-wavHeader, 0) / wavBytesPerFrame
	if w.frames == 0 {
		os.Remove(w.path)
		return
	}
	_ = w.f.Truncate(wavHeader + w.frames*wavBytesPerFrame)
}

// Close patches the header and closes the file. When the end of the sound
// could not be written, the file is whole up to there and says so, or is
// removed if it holds none.
func (w *WavWriter) Close() error {
	err := w.w.Flush()
	if err != nil {
		w.settle()
	}
	if _, herr := w.f.WriteAt(w.header(), 0); err == nil {
		err = herr
	}
	if cerr := w.f.Close(); err == nil {
		err = cerr
	}
	return err
}

// StartNewRecording is StartRecording to a file that is not there yet:
// path, or path with -2, -3 and so on after its name when another
// recording has it. It gives the file it took. Two susynths that record in
// the same second would otherwise write over each other's sound.
func (e *Engine) StartNewRecording(path string) (string, error) {
	if e.ending() >= MostEnding {
		return "", errDiskBehind
	}
	base, ext := strings.TrimSuffix(path, filepath.Ext(path)), filepath.Ext(path)
	for n := 2; ; n++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			f.Close()
			break
		}
		if !errors.Is(err, fs.ErrExist) || n > 1000 {
			return "", err
		}
		path = fmt.Sprintf("%s-%d%s", base, n, ext)
	}
	return path, e.StartRecording(path)
}
