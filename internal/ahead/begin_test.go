package ahead_test

import (
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/ahead/aheadtest"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// slowly is rounds, which takes its time over each set and its first notes.
type slowly struct {
	*rounds.Player
	run, until time.Duration
	asked      atomic.Bool
}

func (s *slowly) Run(r lang.Run) ([]lang.Mistake, error) {
	time.Sleep(s.run)
	return s.Player.Run(r)
}

func (s *slowly) Until(to float64, most int) (lang.Given, error) {
	if !s.asked.Swap(true) {
		time.Sleep(s.until)
	}
	return s.Player.Until(to, most)
}

// starts plays code from silence, a hundredth of a second at a time, as it is
// heard. It gives the block its first note is in, how many blocks have a note
// from there on, and the height of the sound on the first note's frame.
func starts(t *testing.T, p lang.Player, code string, blocks int) (first, notes int, high float32) {
	t.Helper()
	if err := p.Update(code); err != nil {
		t.Fatal(err)
	}
	first = -1
	for n := range blocks {
		began := time.Now()
		blk, err := p.Render(480)
		if err != nil {
			t.Fatal(err)
		}
		if len(blk.Notes) > 0 && first < 0 {
			first = n
			if blk.Notes[0].Frame != 0 {
				t.Errorf("the first note is at frame %d", blk.Notes[0].Frame)
			}
			if len(blk.Sound) > 0 {
				high = blk.Sound[0][0]
			}
		}
		if first >= 0 {
			notes += len(blk.Notes)
		}
		time.Sleep(10*time.Millisecond - time.Since(began))
	}
	return first, notes, high
}

// A set started from silence loses no note, however slow the language is to take
// it, nor the beginning of its first sound; and one that is taken at once is not
// held back. After a stop and after an emptied set it is the same.
func TestASetFromSilenceLosesNoNote(t *testing.T) {
	const beat = "tempo 300\n\nlead:\n  play 60 for 0.05 level 0.5 on bell\n  rest 0.5\n" // a note each tenth of a second
	for name, c := range map[string]struct {
		run, until, voices time.Duration
		most               int // blocks before it begins, on a computer that has other work
	}{
		"at once":              {0, 0, 0, 12},
		"slow to take the set": {200 * time.Millisecond, 0, 0, 50},
		"slow with its notes":  {0, 200 * time.Millisecond, 0, 50},
		"slow with its sound":  {0, 0, 200 * time.Millisecond, 50},
	} {
		t.Run(name, func(t *testing.T) {
			src := &aheadtest.Steps{Voices: []string{"bell"}}
			o := ahead.Options{Parts: func(string) []string { return []string{"lead"} }}
			voiced := c.voices > 0
			if voiced {
				opened := 0
				o.Sound = func(o lang.Options) (ahead.Source, error) {
					if opened++; opened == 1 { // the trial's
						return &aheadtest.Steps{Voices: src.Voices}, nil
					}
					return src, nil
				}
			}
			e := ahead.Engine(func() (lang.NotePlayer, io.Closer, error) {
				return &slowly{Player: rounds.New(), run: c.run, until: c.until}, nil, nil
			}, o)
			trial, err := e.Start(lang.Options{SampleRate: aheadtest.Rate})
			if err != nil {
				t.Fatal(err)
			}
			defer trial.Close()
			if err := trial.Update(beat); err != nil { // as the sequencer does
				t.Fatal(err)
			}
			x, err := e.Start(lang.Options{SampleRate: aheadtest.Rate})
			if err != nil {
				t.Fatal(err)
			}
			defer x.Close()
			p := x.(*ahead.Player)
			for _, from := range []string{"the start", "a stop", "nothing"} {
				switch from {
				case "a stop":
					p.Restart()
				case "nothing":
					p.Update("")
					for range 30 {
						p.Render(480)
					}
				}
				if voiced {
					src.Hang(true)
					time.AfterFunc(c.voices, func() { src.Hang(false) })
				}
				first, notes, high := starts(t, p, beat, 100)
				if first < 0 || first > c.most {
					t.Fatalf("from %s its first note is in block %d", from, first)
				}
				// one that starts with the block after the last may be a frame early
				if want := (100 - first + 9) / 10; notes != want && (notes != want+1 || first%10 != 0) {
					t.Errorf("from %s it has %d notes from block %d on, want %d", from, notes, first, want)
				}
				if voiced && high != 0.5 {
					t.Errorf("from %s its first sound begins at %g", from, high)
				}
			}
			if got := p.Counts(); got.LeftOut != 0 || got.Late != 0 || got.Silent != 0 {
				t.Errorf("%+v", got)
			}
		})
	}
}

// A voice that never makes its sound does not hold a set for ever.
func TestASetIsNotHeldForEver(t *testing.T) {
	src := &aheadtest.Steps{Voices: []string{"bell"}}
	src.Hang(true)
	e := ahead.Engine(func() (lang.NotePlayer, io.Closer, error) { return rounds.New(), nil, nil },
		ahead.Options{Limit: 100 * time.Millisecond, Sound: src.Open, Parts: func(string) []string { return []string{"lead"} }})
	p, err := e.Start(lang.Options{SampleRate: aheadtest.Rate})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	first, _, _ := starts(t, p, "tempo 300\n\nlead:\n  play 60 for 0.05 on bell\n  rest 0.5\n", 60)
	if first < 10 || first > 45 {
		t.Errorf("its first note is in block %d, want it 0.2 s on", first)
	}
}
