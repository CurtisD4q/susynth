package media

import (
	"encoding/binary"
	"fmt"
	"io"

	cm "github.com/CurtisD4q/min-contracts/media"
	"github.com/hajimehoshi/go-mp3"
)

// MP3 reads MPEG-1 and MPEG-2 layer III files with go-mp3, in pure Go.
// The decoder always gives stereo; a mono file comes out with both
// channels the same.
type MP3 struct {
	// Max is the most samples Decode gives, all channels counted (0: as
	// many as MaxBytes allows). A file with more is ErrTooLong.
	Max int
}

func (MP3) Name() string         { return "mp3" }
func (MP3) Extensions() []string { return []string{".mp3"} }

func openMP3(r io.ReadSeeker) (*mp3.Decoder, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	d, err := mp3.NewDecoder(r)
	if err != nil {
		return nil, fmt.Errorf("mp3: %w", err)
	}
	return d, nil
}

func mp3Format(d *mp3.Decoder) (cm.Format, error) {
	f := cm.Format{Rate: d.SampleRate(), Channels: 2, Sample: cm.Int16}
	return f, f.Check()
}

// Info reads the stream's rate and length. Finding the length means
// reading every frame header, but no sound is decoded.
func (MP3) Info(r io.ReadSeeker) (cm.Info, error) {
	d, err := openMP3(r)
	if err != nil {
		return cm.Info{}, err
	}
	f, err := mp3Format(d)
	if err != nil {
		return cm.Info{}, err
	}
	frames := int64(-1)
	if n := d.Length(); n > 0 {
		frames = n / 4
	}
	return cm.Info{Container: "mp3", Format: f, Frames: frames}, nil
}

// Decode reads the whole stream.
func (m MP3) Decode(r io.ReadSeeker) (cm.Clip, error) {
	d, err := openMP3(r)
	if err != nil {
		return cm.Clip{}, err
	}
	f, err := mp3Format(d)
	if err != nil {
		return cm.Clip{}, err
	}
	limit := int64(MaxBytes)
	if m.Max > 0 {
		limit = min(limit, 2*int64(m.Max)) // a sample is two bytes
	}
	b, err := io.ReadAll(io.LimitReader(d, limit+1))
	if err != nil && len(b) == 0 {
		return cm.Clip{}, fmt.Errorf("mp3: %w", err)
	}
	if int64(len(b)) > limit {
		return cm.Clip{}, fmt.Errorf("mp3: %w", ErrTooLong)
	}
	out := make([]float32, len(b)/4*2)
	for i := range out {
		out[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
	}
	return cm.Clip{Format: f, Samples: out}, nil
}
