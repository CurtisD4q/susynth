package synth

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	cm "github.com/CurtisD4q/min-contracts/media"
	pmedia "github.com/CurtisD4q/min-media"
)

func TestSoundEndings(t *testing.T) {
	for _, n := range []string{"a.wav", "B.WAV", "c.wave", "d.flac", "e.aiff", "f.aif", "g.mp3", "h.ogg"} {
		if !isSoundFile(n) {
			t.Error(n)
		}
	}
	for _, n := range []string{"a.opus", "readme.txt", "wav"} {
		if isSoundFile(n) {
			t.Error(n)
		}
	}
	if got := soundEndings(); got != ".wav, .wave, .flac, .aiff, .aif, .aifc, .mp3, .ogg or .oga" {
		t.Fatal(got)
	}
}

// fakeTone is a made-up format: one second of a constant at 8 kHz, mono.
type fakeTone struct{}

func (fakeTone) Name() string         { return "tone" }
func (fakeTone) Extensions() []string { return []string{".tone"} }
func (fakeTone) Info(io.ReadSeeker) (cm.Info, error) {
	return cm.Info{Container: "tone", Format: cm.Format{Rate: 8000, Channels: 1}, Frames: 8000}, nil
}
func (fakeTone) Decode(io.ReadSeeker) (cm.Clip, error) {
	c := cm.Clip{Format: cm.Format{Rate: 8000, Channels: 1}, Samples: make([]float32, 8000)}
	for i := range c.Samples {
		c.Samples[i] = 0.25
	}
	return c, nil
}

// A format added to min-media's engine is a sample format with no other
// change: the folder lists it, it loads, and its length is known.
func TestAddedFormatLoads(t *testing.T) {
	// on an engine of its own: the format is the test's, and the package's
	// own engine, which other tests read, is as it was after
	was := sounds
	sounds = pmedia.New()
	t.Cleanup(func() { sounds = was })
	if s := sounds.Use(fakeTone{}); len(s) != 0 {
		t.Fatal(s)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "hum.tone")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !isSoundFile(p) {
		t.Fatal("not taken")
	}
	rate, frames, err := audioHeader(p)
	if err != nil || rate != 8000 || frames != 8000 {
		t.Fatal(rate, frames, err)
	}
	// loaded samples are resampled to the play rate, as WAV and FLAC are
	s, err := readAudio(p)
	if err != nil {
		t.Fatal(err)
	}
	if s.Rate != 48000 || len(s.Data) != 48000 || s.Right != nil || s.Data[24000] < 0.249 || s.Data[24000] > 0.251 {
		t.Fatalf("rate %d, %d frames, middle %v", s.Rate, len(s.Data), s.Data[24000])
	}
}

// The new formats load as samples, through the folder.
func TestNewFormatsInTheFolder(t *testing.T) {
	src := "testdata" // 0.1 s tones made with ffmpeg, as in min-media's tests
	for _, name := range []string{"tone.mp3", "tone.ogg", "tone16.aiff"} {
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), name)
		os.WriteFile(p, b, 0o644)
		rate, frames, err := audioHeader(p)
		if err != nil || rate != 44100 || frames < 4000 {
			t.Errorf("%s: %d Hz, %d frames, %v", name, rate, frames, err)
		}
		s, err := readAudio(p)
		if err != nil || s.Right == nil || len(s.Data) < 4000 {
			t.Errorf("%s: %v", name, err)
		}
	}
}
