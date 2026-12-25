package media

import (
	"errors"
	"fmt"
	"io"

	cm "github.com/CurtisD4q/min-contracts/media"
	"github.com/jfreymuth/oggvorbis"
)

// Ogg reads Ogg Vorbis files with oggvorbis, in pure Go.
type Ogg struct {
	// Max is the most samples Decode gives, all channels counted (0: as
	// many as MaxBytes allows). A file with more is ErrTooLong.
	Max int
}

func (Ogg) Name() string         { return "ogg" }
func (Ogg) Extensions() []string { return []string{".ogg", ".oga"} }

func openOgg(r io.ReadSeeker) (*oggvorbis.Reader, cm.Format, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, cm.Format{}, err
	}
	o, err := oggvorbis.NewReader(r)
	if err != nil {
		return nil, cm.Format{}, fmt.Errorf("ogg: %w", err)
	}
	f := cm.Format{Rate: o.SampleRate(), Channels: o.Channels(), Sample: cm.Float32}
	return o, f, f.Check()
}

// Info reads the headers and the stream's length.
func (Ogg) Info(r io.ReadSeeker) (cm.Info, error) {
	o, f, err := openOgg(r)
	if err != nil {
		return cm.Info{}, err
	}
	frames := o.Length()
	if frames <= 0 {
		frames = -1
	}
	return cm.Info{Container: "ogg", Format: f, Frames: frames}, nil
}

// Decode reads the whole stream. A stream cut short gives what is there.
func (d Ogg) Decode(r io.ReadSeeker) (cm.Clip, error) {
	o, f, err := openOgg(r)
	if err != nil {
		return cm.Clip{}, err
	}
	limit := MaxBytes / 4
	if d.Max > 0 {
		limit = min(limit, d.Max)
	}
	var out []float32
	buf := make([]float32, 8192*f.Channels)
	for {
		n, err := o.Read(buf)
		out = append(out, buf[:n]...)
		if len(out) > limit {
			return cm.Clip{}, fmt.Errorf("ogg: %w", ErrTooLong)
		}
		if errors.Is(err, io.EOF) || (err != nil && len(out) > 0) {
			break
		}
		if err != nil {
			return cm.Clip{}, fmt.Errorf("ogg: %w", err)
		}
	}
	out = out[:len(out)/f.Channels*f.Channels]
	return cm.Clip{Format: f, Samples: out}, nil
}
