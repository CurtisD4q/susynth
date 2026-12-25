package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	cm "github.com/CurtisD4q/min-contracts/media"
)

// AIFF reads AIFF and AIFF-C files: 8, 16, 24 and 32-bit integer PCM
// (big-endian, or little-endian "sowt"), and 32 and 64-bit float. Every
// channel is kept.
type AIFF struct {
	// Max is the most samples Decode gives, all channels counted (0: as
	// many as MaxBytes allows). A file with more is ErrTooLong.
	Max int
}

func (AIFF) Name() string         { return "aiff" }
func (AIFF) Extensions() []string { return []string{".aiff", ".aif", ".aifc"} }

type aiffFormat struct {
	channels, bits int
	frames         int64
	rate           float64
	comp           string // "NONE", "sowt", "fl32", "fl64"
}

// extended reads an 80-bit IEEE 754 extended float, as AIFF writes its
// sample rate.
func extended(b []byte) float64 {
	exp := int(binary.BigEndian.Uint16(b[0:2]))
	mant := binary.BigEndian.Uint64(b[2:10])
	sign := 1.0
	if exp&0x8000 != 0 {
		sign = -1
		exp &= 0x7fff
	}
	if exp == 0 && mant == 0 {
		return 0
	}
	return sign * float64(mant) * math.Pow(2, float64(exp-16383-63))
}

// walkAIFF reads chunks up to the sound data, and returns the format,
// where the samples start and how many bytes the chunk says they take.
func walkAIFF(r io.ReadSeeker) (aiffFormat, int64, int64, error) {
	var f aiffFormat
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return f, 0, 0, err
	}
	var head [12]byte
	if _, err := io.ReadFull(r, head[:]); err != nil || string(head[0:4]) != "FORM" || (string(head[8:12]) != "AIFF" && string(head[8:12]) != "AIFC") {
		return f, 0, 0, errors.New("aiff: not an AIFF file")
	}
	aifc := string(head[8:12]) == "AIFC"
	f.comp = "NONE"
	haveComm := false
	pos := int64(12)
	for i := 0; i < 4096; i++ {
		var ch [8]byte
		if _, err := io.ReadFull(r, ch[:]); err != nil {
			return f, 0, 0, errors.New("aiff: no sound data")
		}
		id, size := string(ch[0:4]), int64(binary.BigEndian.Uint32(ch[4:]))
		body := pos + 8
		switch id {
		case "COMM":
			if size < 18 || size > 4096 {
				return f, 0, 0, errors.New("aiff: bad COMM chunk")
			}
			b := make([]byte, size)
			if _, err := io.ReadFull(r, b); err != nil {
				return f, 0, 0, errors.New("aiff: short COMM chunk")
			}
			f.channels = int(binary.BigEndian.Uint16(b[0:]))
			f.frames = int64(binary.BigEndian.Uint32(b[2:]))
			f.bits = int(binary.BigEndian.Uint16(b[6:]))
			f.rate = extended(b[8:18])
			if aifc && size >= 22 {
				f.comp = string(b[18:22])
			}
			haveComm = true
		case "SSND":
			if !haveComm {
				return f, 0, 0, errors.New("aiff: sound before COMM")
			}
			var off [8]byte
			if _, err := io.ReadFull(r, off[:]); err != nil {
				return f, 0, 0, errors.New("aiff: short SSND chunk")
			}
			skip := int64(binary.BigEndian.Uint32(off[0:]))
			return f, body + 8 + skip, size - 8 - skip, nil
		}
		pos = body + size + size&1
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			return f, 0, 0, err
		}
	}
	return f, 0, 0, errors.New("aiff: no sound data")
}

func (f aiffFormat) check() (cm.Format, int, error) {
	var st cm.SampleType
	bytesPer := (f.bits + 7) / 8
	switch {
	case (f.comp == "NONE" || f.comp == "twos" || f.comp == "sowt") && f.bits >= 1 && f.bits <= 32:
		st = map[int]cm.SampleType{1: cm.Int8, 2: cm.Int16, 3: cm.Int24, 4: cm.Int32}[bytesPer]
	case (f.comp == "fl32" || f.comp == "FL32") && f.bits == 32:
		st = cm.Float32
	case (f.comp == "fl64" || f.comp == "FL64") && f.bits == 64:
		st = cm.Float64
		bytesPer = 8
	default:
		return cm.Format{}, 0, fmt.Errorf("aiff: %d-bit %q samples: %w", f.bits, f.comp, cm.ErrUnsupported)
	}
	out := cm.Format{Rate: int(math.Round(f.rate)), Channels: f.channels, Sample: st}
	return out, bytesPer, out.Check()
}

// Info reads the header. A file cut short says the length that is there.
func (AIFF) Info(r io.ReadSeeker) (cm.Info, error) {
	f, start, size, err := walkAIFF(r)
	if err != nil {
		return cm.Info{}, err
	}
	format, bps, err := f.check()
	if err != nil {
		return cm.Info{}, err
	}
	if end, err := r.Seek(0, io.SeekEnd); err == nil && start+size > end {
		size = end - start
	}
	frames := f.frames
	if have := size / int64(bps*f.channels); have < frames {
		frames = have
	}
	return cm.Info{Container: "aiff", Format: format, Frames: frames}, nil
}

// open finds the sound of a file, and leaves r where it begins, with size
// bytes of it to read, bps to a sample. A file cut short gives what is there.
func (AIFF) open(r io.ReadSeeker) (f aiffFormat, format cm.Format, bps int, size int64, err error) {
	f, start, size, err := walkAIFF(r)
	if err != nil {
		return f, format, 0, 0, err
	}
	if format, bps, err = f.check(); err != nil {
		return f, format, 0, 0, err
	}
	if end, err := r.Seek(0, io.SeekEnd); err == nil && start+size > end {
		size = end - start
	}
	size = max(0, min(size, f.frames*int64(bps*f.channels)))
	if size > MaxBytes {
		return f, format, 0, 0, fmt.Errorf("aiff: %w", ErrTooLong)
	}
	_, err = r.Seek(start, io.SeekStart)
	return f, format, bps, size, err
}

// Decode reads the whole file. A file cut short gives what is there.
func (a AIFF) Decode(r io.ReadSeeker) (cm.Clip, error) {
	f, format, bps, size, err := a.open(r)
	if err != nil {
		return cm.Clip{}, err
	}
	if over(size/int64(bps), a.Max) {
		return cm.Clip{}, fmt.Errorf("aiff: %w", ErrTooLong)
	}
	data, err := io.ReadAll(io.LimitReader(r, size))
	if err != nil {
		return cm.Clip{}, err
	}
	out := make([]float32, len(data)/bps/f.channels*f.channels)
	aiffSamples(out, data, format.Sample, bps, f.comp == "sowt")
	return cm.Clip{Format: format, Samples: out}, nil
}

// aiffSamples reads len(out) samples of bps bytes each, whole numbers
// little-endian if le.
func aiffSamples(out []float32, data []byte, st cm.SampleType, bps int, le bool) {
	for i := range out {
		b := data[i*bps : i*bps+bps]
		switch st {
		case cm.Float32:
			out[i] = math.Float32frombits(binary.BigEndian.Uint32(b))
		case cm.Float64:
			out[i] = float32(math.Float64frombits(binary.BigEndian.Uint64(b)))
		default:
			var x int64
			if le {
				for k := bps - 1; k >= 0; k-- {
					x = x<<8 | int64(b[k])
				}
			} else {
				for k := 0; k < bps; k++ {
					x = x<<8 | int64(b[k])
				}
			}
			shift := uint(64 - 8*bps)
			x = x << shift >> shift // sign-extend
			out[i] = float32(float64(x) / float64(int64(1)<<(8*bps-1)))
		}
	}
}
