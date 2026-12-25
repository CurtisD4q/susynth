package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	cm "github.com/CurtisD4q/min-contracts/media"
)

// WAV reads RIFF WAVE files: 8, 16, 24 and 32-bit integer PCM and 32 and
// 64-bit float, including the extensible header. Every channel is kept.
type WAV struct {
	// Max is the most samples Decode gives, all channels counted (0: as
	// many as MaxBytes allows). A file with more is ErrTooLong.
	Max int
}

func (WAV) Name() string         { return "wav" }
func (WAV) Extensions() []string { return []string{".wav", ".wave"} }

// wavFormat is what a fmt chunk says.
type wavFormat struct {
	tag, channels, rate, bits int
}

func (f wavFormat) sample() (cm.SampleType, error) {
	switch {
	case f.tag == 1 && f.bits == 8:
		return cm.Int8, nil
	case f.tag == 1 && f.bits == 16:
		return cm.Int16, nil
	case f.tag == 1 && f.bits == 24:
		return cm.Int24, nil
	case f.tag == 1 && f.bits == 32:
		return cm.Int32, nil
	case f.tag == 3 && f.bits == 32:
		return cm.Float32, nil
	case f.tag == 3 && f.bits == 64:
		return cm.Float64, nil
	}
	return cm.UnknownSample, fmt.Errorf("wav: %d-bit samples of type %d: %w", f.bits, f.tag, cm.ErrUnsupported)
}

// headLimit is how much of a file Info reads to find the data chunk.
const headLimit = 1 << 20

// walk reads chunks from the start of a WAV file until the data chunk,
// and returns the format, where the data starts and how long it says it
// is.
func walkWAV(r io.ReadSeeker) (wavFormat, int64, int64, error) {
	var f wavFormat
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return f, 0, 0, err
	}
	var head [12]byte
	if _, err := io.ReadFull(r, head[:]); err != nil || string(head[0:4]) != "RIFF" || string(head[8:12]) != "WAVE" {
		return f, 0, 0, errors.New("wav: not a WAV file")
	}
	pos := int64(12)
	for pos < headLimit*64 {
		var ch [8]byte
		if _, err := io.ReadFull(r, ch[:]); err != nil {
			return f, 0, 0, errors.New("wav: no data chunk")
		}
		id, size := string(ch[0:4]), int64(binary.LittleEndian.Uint32(ch[4:]))
		body := pos + 8
		switch id {
		case "fmt ":
			if size < 16 || size > 1024 {
				return f, 0, 0, errors.New("wav: bad fmt chunk")
			}
			b := make([]byte, size)
			if _, err := io.ReadFull(r, b); err != nil {
				return f, 0, 0, errors.New("wav: short fmt chunk")
			}
			f = wavFormat{tag: int(binary.LittleEndian.Uint16(b)), channels: int(binary.LittleEndian.Uint16(b[2:])),
				rate: int(binary.LittleEndian.Uint32(b[4:])), bits: int(binary.LittleEndian.Uint16(b[14:]))}
			if f.tag == 0xFFFE && size >= 26 { // extensible: the real type is in the GUID
				f.tag = int(binary.LittleEndian.Uint16(b[24:]))
			}
		case "data":
			if f.channels == 0 {
				return f, 0, 0, errors.New("wav: data before fmt")
			}
			return f, body, size, nil
		}
		pos = body + size + size&1
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			return f, 0, 0, err
		}
	}
	return f, 0, 0, errors.New("wav: no data chunk")
}

func (f wavFormat) check() (cm.Format, error) {
	st, err := f.sample()
	if err != nil {
		return cm.Format{}, err
	}
	out := cm.Format{Rate: f.rate, Channels: f.channels, Sample: st}
	return out, out.Check()
}

// Info reads the header. A file cut short says the length that is there.
func (w WAV) Info(r io.ReadSeeker) (cm.Info, error) {
	f, start, size, err := walkWAV(r)
	if err != nil {
		return cm.Info{}, err
	}
	format, err := f.check()
	if err != nil {
		return cm.Info{}, err
	}
	if end, err := r.Seek(0, io.SeekEnd); err == nil && start+size > end {
		size = end - start
	}
	return cm.Info{Container: "wav", Format: format, Frames: size / int64(f.channels*f.bits/8)}, nil
}

// open finds the sound of a file, and leaves r where it begins, with size
// bytes of it to read. A header that says more than the file holds (a
// cut-short download, a recorder that never wrote the length) gives what is
// there.
func (WAV) open(r io.ReadSeeker) (f wavFormat, format cm.Format, size int64, err error) {
	f, start, size, err := walkWAV(r)
	if err != nil {
		return f, format, 0, err
	}
	if format, err = f.check(); err != nil {
		return f, format, 0, err
	}
	if end, err := r.Seek(0, io.SeekEnd); err == nil && start+size > end {
		size = end - start
	}
	if size > MaxBytes {
		return f, format, 0, fmt.Errorf("wav: %w", ErrTooLong)
	}
	_, err = r.Seek(start, io.SeekStart)
	return f, format, size, err
}

// Decode reads the whole file. A file cut short gives what is there.
func (w WAV) Decode(r io.ReadSeeker) (cm.Clip, error) {
	f, format, size, err := w.open(r)
	if err != nil {
		return cm.Clip{}, err
	}
	bps := f.bits / 8
	if over(size/int64(bps), w.Max) {
		return cm.Clip{}, fmt.Errorf("wav: %w", ErrTooLong)
	}
	data, err := io.ReadAll(io.LimitReader(r, size))
	if err != nil {
		return cm.Clip{}, err
	}
	out := make([]float32, len(data)/bps/f.channels*f.channels)
	wavSamples(out, data, format.Sample, bps)
	return cm.Clip{Format: format, Samples: out}, nil
}

// wavSamples reads len(out) samples of bps bytes each.
func wavSamples(out []float32, data []byte, st cm.SampleType, bps int) {
	for i := range out {
		o := i * bps
		switch st {
		case cm.Int8:
			out[i] = (float32(data[o]) - 128) / 128
		case cm.Int16:
			out[i] = float32(int16(binary.LittleEndian.Uint16(data[o:]))) / 32768
		case cm.Int24:
			x := int32(data[o]) | int32(data[o+1])<<8 | int32(data[o+2])<<16
			if x&0x800000 != 0 {
				x |= ^0xFFFFFF
			}
			out[i] = float32(x) / 8388608
		case cm.Int32:
			out[i] = float32(float64(int32(binary.LittleEndian.Uint32(data[o:]))) / 2147483648)
		case cm.Float32:
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[o:]))
		case cm.Float64:
			out[i] = float32(math.Float64frombits(binary.LittleEndian.Uint64(data[o:])))
		}
	}
}
