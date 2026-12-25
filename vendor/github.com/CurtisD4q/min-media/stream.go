package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	cm "github.com/CurtisD4q/min-contracts/media"
	"github.com/CurtisD4q/min-media/flac"
)

// A Streamer is a decoder that can give a sound in pieces, so that a program
// need not hold more of it than it keeps. The decoders here are.
type Streamer interface {
	// Stream gives each the samples of the file one piece after another,
	// interleaved as in a Clip: whole frames, and the same samples Decode
	// gives. A piece is each's only until it returns. An error of each ends
	// the reading, and is returned as it is. The format is the file's, for a
	// file with no sound in it too.
	//
	// A decoder's Max is not looked at: each says when it has enough.
	Stream(r io.ReadSeeker, each func(f cm.Format, samples []float32) error) (cm.Format, error)
}

// Stream is d's Stream, or, for a decoder that has none, its Decode given
// as one piece.
func Stream(d cm.Decoder, r io.ReadSeeker, each func(f cm.Format, samples []float32) error) (cm.Format, error) {
	if s, ok := d.(Streamer); ok {
		return s.Stream(r, each)
	}
	c, err := d.Decode(r)
	if err != nil {
		return cm.Format{}, err
	}
	if len(c.Samples) == 0 {
		return c.Format, nil
	}
	return c.Format, each(c.Format, c.Samples)
}

// pieceFrames is how many frames a piece has, but for the last.
const pieceFrames = 16384

// streamPCM reads size bytes of r in pieces, each sample bps bytes.
func streamPCM(r io.Reader, f cm.Format, bps int, size int64, convert func(out []float32, data []byte), each func(cm.Format, []float32) error) error {
	frame := bps * f.Channels
	data := make([]byte, pieceFrames*frame)
	out := make([]float32, pieceFrames*f.Channels)
	r = io.LimitReader(r, size)
	for {
		n, err := io.ReadFull(r, data)
		if n -= n % frame; n > 0 {
			convert(out[:n/bps], data[:n])
			if err := each(f, out[:n/bps]); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Stream reads the file in pieces.
func (w WAV) Stream(r io.ReadSeeker, each func(cm.Format, []float32) error) (cm.Format, error) {
	f, format, size, err := w.open(r)
	if err != nil {
		return cm.Format{}, err
	}
	return format, streamPCM(r, format, f.bits/8, size, func(out []float32, data []byte) { wavSamples(out, data, format.Sample, f.bits/8) }, each)
}

// Stream reads the file in pieces.
func (a AIFF) Stream(r io.ReadSeeker, each func(cm.Format, []float32) error) (cm.Format, error) {
	f, format, bps, size, err := a.open(r)
	if err != nil {
		return cm.Format{}, err
	}
	return format, streamPCM(r, format, bps, size, func(out []float32, data []byte) { aiffSamples(out, data, format.Sample, bps, f.comp == "sowt") }, each)
}

// Stream reads the file a FLAC frame at a time.
func (d FLAC) Stream(r io.ReadSeeker, each func(cm.Format, []float32) error) (cm.Format, error) {
	b, err := readFLAC(r)
	if err != nil {
		return cm.Format{}, err
	}
	in, err := flac.ReadInfo(b)
	if err != nil {
		return cm.Format{}, err
	}
	f := cm.Format{Rate: in.Rate, Channels: in.Channels, Sample: flacType(in.Bits)}
	if err := f.Check(); err != nil {
		return cm.Format{}, err
	}
	scale := flacScale(in.Bits)
	var out []float32
	err = flac.Frames(b, func(ch [][]int32) error {
		n := len(ch[0])
		if cap(out) < n*len(ch) {
			out = make([]float32, n*len(ch))
		}
		out = out[:n*len(ch)]
		for c := range ch {
			for i, x := range ch[c] {
				out[i*len(ch)+c] = float32(x) * scale
			}
		}
		return each(f, out)
	})
	if err != nil {
		return cm.Format{}, err
	}
	return f, nil
}

// Stream reads the stream in pieces.
func (m MP3) Stream(r io.ReadSeeker, each func(cm.Format, []float32) error) (cm.Format, error) {
	d, err := openMP3(r)
	if err != nil {
		return cm.Format{}, err
	}
	f, err := mp3Format(d)
	if err != nil {
		return cm.Format{}, err
	}
	data := make([]byte, 4*pieceFrames)
	out := make([]float32, 2*pieceFrames)
	for first := true; ; first = false {
		n, err := io.ReadFull(d, data)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && first && n == 0 {
			return cm.Format{}, fmt.Errorf("mp3: %w", err)
		}
		if n -= n % 4; n > 0 {
			for i := range out[:n/2] {
				out[i] = float32(int16(binary.LittleEndian.Uint16(data[2*i:]))) / 32768
			}
			if err := each(f, out[:n/2]); err != nil {
				return cm.Format{}, err
			}
		}
		if err != nil { // the end, or damage after sound: what there is, is given
			return f, nil
		}
	}
}

// Stream reads the stream in pieces. A stream cut short gives what is there.
func (d Ogg) Stream(r io.ReadSeeker, each func(cm.Format, []float32) error) (cm.Format, error) {
	o, f, err := openOgg(r)
	if err != nil {
		return cm.Format{}, err
	}
	buf := make([]float32, 8192*f.Channels)
	had := 0 // of buf, samples of a frame that is not whole yet
	for given := false; ; {
		n, err := o.Read(buf[had:])
		given = given || n > 0
		n += had
		whole := n - n%f.Channels
		if whole > 0 {
			if err := each(f, buf[:whole]); err != nil {
				return cm.Format{}, err
			}
		}
		had = copy(buf, buf[whole:n])
		if errors.Is(err, io.EOF) || err != nil && given {
			return f, nil
		}
		if err != nil {
			return cm.Format{}, fmt.Errorf("ogg: %w", err)
		}
	}
}
