package media

import (
	"errors"
	"fmt"
	"io"

	cm "github.com/CurtisD4q/min-contracts/media"
	"github.com/CurtisD4q/min-media/flac"
)

// FLAC reads FLAC files with the decoder in the flac package.
type FLAC struct {
	// Max is the most samples Decode gives, all channels counted (0: as
	// many as MaxBytes allows). A file with more is ErrTooLong.
	Max int
}

func (FLAC) Name() string         { return "flac" }
func (FLAC) Extensions() []string { return []string{".flac"} }

func flacType(bits int) cm.SampleType {
	switch {
	case bits <= 8:
		return cm.Int8
	case bits <= 16:
		return cm.Int16
	case bits <= 24:
		return cm.Int24
	}
	return cm.Int32
}

// Info reads STREAMINFO. Frames is -1 when the file does not say.
func (FLAC) Info(r io.ReadSeeker) (cm.Info, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return cm.Info{}, err
	}
	head, err := io.ReadAll(io.LimitReader(r, headLimit))
	if err != nil {
		return cm.Info{}, err
	}
	in, err := flac.ReadInfo(head)
	if err != nil {
		return cm.Info{}, err
	}
	f := cm.Format{Rate: in.Rate, Channels: in.Channels, Sample: flacType(in.Bits)}
	if err := f.Check(); err != nil {
		return cm.Info{}, err
	}
	frames := in.Frames
	if frames == 0 {
		frames = -1
	}
	return cm.Info{Container: "flac", Format: f, Frames: frames}, nil
}

// readFLAC reads the file as it is, not decoded.
func readFLAC(r io.ReadSeeker) ([]byte, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err == nil && len(b) > MaxBytes {
		err = fmt.Errorf("flac: the file is more than %d bytes", MaxBytes)
	}
	return b, err
}

// flacScale brings whole numbers of so many bits to ±1.
func flacScale(bits int) float32 { return 1 / float32(int64(1)<<(bits-1)) }

// Decode reads the whole file.
func (d FLAC) Decode(r io.ReadSeeker) (cm.Clip, error) {
	b, err := readFLAC(r)
	if err != nil {
		return cm.Clip{}, err
	}
	st, err := flac.DecodeMax(b, d.Max)
	if errors.Is(err, flac.ErrTooLong) {
		return cm.Clip{}, fmt.Errorf("flac: %w", ErrTooLong)
	}
	if err != nil {
		return cm.Clip{}, err
	}
	f := cm.Format{Rate: st.Rate, Channels: st.Channels, Sample: flacType(st.Bits)}
	if err := f.Check(); err != nil {
		return cm.Clip{}, err
	}
	frames := len(st.Samples[0])
	for _, c := range st.Samples {
		if len(c) < frames {
			frames = len(c)
		}
	}
	scale := flacScale(st.Bits)
	out := make([]float32, frames*st.Channels)
	for i := 0; i < frames; i++ {
		for c := 0; c < st.Channels; c++ {
			out[i*st.Channels+c] = float32(st.Samples[c][i]) * scale
		}
	}
	return cm.Clip{Format: f, Samples: out}, nil
}
