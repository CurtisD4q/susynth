package live

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// A language that gives its notes ahead of time, and no sound (the kit's
// example, rounds), as the sequencer plays one.

const roundsSong = "tempo 120\n\nlead:\n  play 60 for 0.25 level 0.8\n  rest 0.5\n  play 67 for 0.25\n  rest 0.5\n\nkick:\n  hit 808bd\n  rest 1\n"

func openRounds() (lang.NotePlayer, io.Closer, error) { return rounds.New(), nil, nil }

// The notes are heard: a part plays the tone, a drum its sample, each on
// a track of the part's own; and each note starts on its own frame.
func TestALanguageOfNotesIsHeard(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	var times []string
	var sound []float32
	eng := engine.New()
	said, err := renderNotes(NewIn(ahead.Runner(rounds.New(), openRounds, ahead.Options{}), eng, testCache), roundsSong, 4,
		func(b []float32) error { sound = append(sound, b...); return nil },
		func(at int64, ns []engine.ChainNote) {
			for _, n := range ns {
				if at+int64(n.Frame) >= 4*engine.SampleRate {
					continue // the last block goes a little past the four seconds
				}
				times = append(times, fmt.Sprintf("%s %g %s %.3f", n.Chain, n.Note, n.Drum, float64(at+int64(n.Frame))/engine.SampleRate))
			}
		})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range said {
		if n.Kind == "err" || n.Warn {
			t.Errorf("said: %+v", n)
		}
	}
	// what the language itself gives for those four seconds
	direct := rounds.New()
	direct.Run(lang.Run{Code: roundsSong, Tempo: 120})
	given, _ := direct.Until(4, 0)
	var want []string
	for _, ev := range given.Events {
		if ev.Kind == lang.EventNote {
			want = append(want, fmt.Sprintf("%s %g %s %.3f", ev.Part, ev.Pitch, ev.Drum, ev.At))
		}
	}
	slices.Sort(times)
	slices.Sort(want)
	if len(want) < 20 || !slices.Equal(times, want) {
		t.Errorf("%d notes, want %d\n got %v\nwant %v", len(times), len(want), times, want)
	}
	// the tone in the first quarter second, on the left; the drum is louder than the tone alone
	loudest := func(from, to float64) (peak float64) {
		for _, x := range sound[2*int(from*engine.SampleRate) : 2*int(to*engine.SampleRate)] {
			peak = max(peak, math.Abs(float64(x)))
		}
		return peak
	}
	if all, gap := loudest(0, 4), loudest(0.8, 0.95); all < 0.05 {
		t.Errorf("the loudest sample is %g: nothing is heard (and %g between the notes)", all, gap)
	}
	names := trackNames(eng)
	if !slices.Contains(names, "lead") || !slices.Contains(names, "kick") {
		t.Errorf("the tracks are %v: want one for each part", names)
	}
}

// A note that names a drum plays the sample of that name, and a part the
// set gives another tone plays that one.
func TestADrumPlaysItsSample(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	loud := func(code string) (peak float64) {
		_, err := renderNotes(NewIn(ahead.Runner(rounds.New(), openRounds, ahead.Options{}), engine.New(), testCache), code, 1,
			func(b []float32) error {
				for _, x := range b {
					peak = max(peak, math.Abs(float64(x)))
				}
				return nil
			}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return peak
	}
	if kick := loud("tempo 120\n\nkick:\n  hit 808bd\n  rest 1\n"); kick < 0.05 {
		t.Errorf("the drum's loudest sample is %g", kick)
	}
	if none := loud("tempo 120\n\nkick:\n  hit nosuchdrum\n  rest 1\n"); none != 0 {
		t.Errorf("a drum there is no sample for sounds: %g", none)
	}
}

// hangs is rounds until it is told to hang; then Until does not answer.
type hangs struct {
	*rounds.Player
	hang *atomic.Bool
	free chan struct{}
}

func (h hangs) Until(to float64, most int) (lang.Given, error) {
	if h.hang.Load() {
		<-h.free
	}
	return h.Player.Until(to, most)
}

// A language that stops answering does not touch the rest of the sound:
// every block is made in its time, the notes it had given play, and what
// sounds goes on sounding. The person is told, and running the set again
// starts it afresh.
func TestALanguageThatHangsDoesNotTouchTheSound(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	var hang atomic.Bool
	free := make(chan struct{})
	defer close(free)
	opened := 0
	open := func() (lang.NotePlayer, io.Closer, error) {
		opened++
		return hangs{rounds.New(), &hang, free}, nil, nil
	}
	s := NewIn(ahead.Runner(rounds.New(), open, ahead.Options{Limit: 100 * time.Millisecond}), engine.New(), testCache)
	defer s.Close()
	if <-s.Ready(); s.Err() != nil {
		t.Fatal(s.Err())
	}
	s.Eng.SetSFZWait(true)
	notes := 0
	s.feed.mu.Lock()
	s.feed.record = func(_ int64, ns []engine.ChainNote) { notes += len(ns) }
	s.feed.mu.Unlock()
	s.Run("tempo 120\n\nlead:\n  play 60 for 4\n  rest 0.25\n", 0)
	// as it is heard: a block of a hundredth of a second, each hundredth
	var longest time.Duration
	block := func() (peak float64) {
		began := time.Now()
		s.tick()
		for _, x := range s.Eng.Render(480) {
			peak = max(peak, math.Abs(float64(x)))
		}
		longest = max(longest, time.Since(began))
		time.Sleep(10*time.Millisecond - time.Since(began))
		return peak
	}
	for range 50 {
		block()
	}
	before := notes
	if before == 0 {
		t.Fatal("no notes before it hung")
	}
	hang.Store(true)
	longest = 0
	quiet := 0
	for i := range 120 { // 1.2 s: it is found hung three times, and left stopped
		// the last note it gave dies away in 0.9 s: for half a second it is well heard
		if block() < 0.001 && i < 50 {
			quiet++
		}
	}
	if longest > 60*time.Millisecond {
		t.Errorf("a block took %v while the language hung: the sound waited for it", longest)
	}
	if quiet > 0 {
		t.Errorf("%d of the first 50 blocks were silent: the note it had given was cut", quiet)
	}
	var told bool
	for _, n := range s.Notes() {
		told = told || (n.Warn && strings.Contains(n.Text, "did not answer"))
	}
	if !told {
		t.Errorf("the person was not told: %+v", s.Notes())
	}
	// run again, it is started afresh and plays
	hang.Store(false)
	at := notes
	s.Run("tempo 120\n\nlead:\n  play 72 for 0.1\n  rest 0.25\n", 0)
	for range 60 {
		block()
	}
	if notes-at < 3 || opened < 3 {
		t.Errorf("run again: %d notes more, opened %d times", notes-at, opened)
	}
}
