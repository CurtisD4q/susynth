package live

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// A sample that is put in the samples folder as a set of a language of notes plays is there once the
// set is run again, though not a letter of it has changed; and a set that is run again with nothing new
// in the folder is not given to the language that plays it once more.
func TestASampleThatComesAsASetPlays(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	put := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("RIFF\x2c\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data\x08\x00\x00\x00\x00\x10\x00\x20\x00\x10\x00\x00"), 0o644); err != nil {
			t.Fatal(err)
		}
		hour := time.Now().Add(-time.Hour)
		if name == "other.wav" {
			os.Chtimes(dir, hour, hour)
		}
	}
	put("other.wav")
	was := synth.SamplesFolder()
	synth.LoadSamples(dir)
	t.Cleanup(func() { synth.LoadSamples(was) })

	var mu sync.Mutex
	var runs []lang.Run // those of a time that only the copy that is heard gets to
	open := func() (lang.NotePlayer, io.Closer, error) { return heardRuns{rounds.New(), &mu, &runs}, nil, nil }
	eng := engine.New()
	s := NewIn(ahead.Runner(rounds.New(), open, ahead.Options{Samples: synth.SampleNames, SamplesAre: synth.SamplesRead}), eng, testCache)
	defer s.Close()
	<-s.ready
	const set = "tempo 120\nlead:\n  hit tocka\n  rest 1\n"
	run := func() []lang.Run {
		s.Run(set, 0)
		for range 60 {
			eng.Render(480)
			time.Sleep(2 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(runs)
	}
	run()
	if again := run(); len(again) != 0 {
		t.Errorf("run again with nothing new it is given once more: %+v", again)
	}
	put("tocka.wav")
	if again := run(); len(again) != 1 || !slices.Contains(again[0].Samples, "tocka") {
		t.Errorf("with a new sample it is given %+v", again)
	}
}

type heardRuns struct {
	*rounds.Player
	mu   *sync.Mutex
	runs *[]lang.Run
}

func (h heardRuns) Run(r lang.Run) ([]lang.Mistake, error) {
	if h.mu.Lock(); r.At > 0.25 {
		*h.runs = append(*h.runs, r)
	}
	h.mu.Unlock()
	return h.Player.Run(r)
}
