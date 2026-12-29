package live

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/ahead/aheadtest"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// A language that gives its notes ahead of time, and no sound (the kit's
// example, rounds), as the sequencer plays one.

const roundsSong = "tempo 120\n\nlead:\n  play 60 for 0.25 level 0.8\n  rest 0.5\n  play 67 for 0.25\n  rest 0.5\n\nkick:\n  hit test_kick\n  rest 1\n"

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
	if kick := loud("tempo 120\n\nkick:\n  hit test_kick\n  rest 1\n"); kick < 0.05 {
		t.Errorf("the drum's loudest sample is %g", kick)
	}
	if none := loud("tempo 120\n\nkick:\n  hit nosuchdrum\n  rest 1\n"); none != 0 {
		t.Errorf("a drum there is no sample for sounds: %g", none)
	}
}

// struck is rounds, whose samples have a pitch, as a sample in a language may.
type struck struct{ *rounds.Player }

func (s struck) Until(to float64, most int) (lang.Given, error) {
	g, err := s.Player.Until(to, most)
	for i := range g.Events {
		if g.Events[i].Drum != "" {
			g.Events[i].Pitch = 60
		}
	}
	return g, err
}

// The tone that notes play for want of a voice does not play for a sample: where
// there is no such sample it is silent, and that is said, also by a check.
func TestTheToneIsNotForASample(t *testing.T) {
	in := func() runner.Runner {
		return ahead.Runner(rounds.New(), func() (lang.NotePlayer, io.Closer, error) { return struck{rounds.New()}, nil, nil },
			ahead.Options{Samples: func() []string { return []string{"another"} }})
	}
	loud := func(code string) (peak float64, notes []Note) {
		notes, err := renderNotes(NewIn(in(), engine.New(), testCache), code, 1, func(b []float32) error {
			for _, x := range b {
				peak = max(peak, math.Abs(float64(x)))
			}
			return nil
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return peak, notes
	}
	told := func(notes []Note) bool {
		return slices.ContainsFunc(notes, func(n Note) bool { return n.Warn && n.Line == 4 && n.Text == "there is no sample called nosuchdrum" })
	}
	const code = "tempo 120\n\nkick:\n  hit nosuchdrum\n  rest 1\n"
	if peak, notes := loud(code); peak != 0 || !told(notes) {
		t.Errorf("a sample there is none of is at %g, and it says %+v", peak, notes)
	}
	if peak, _ := loud("tempo 120\n\nkick:\n  play 60\n  rest 1\n"); peak < 0.05 {
		t.Errorf("a note is at %g", peak)
	}
	s := NewIn(in(), engine.New(), testCache)
	defer s.Close()
	if notes := s.Check(code); !told(notes) {
		t.Errorf("checked, it says %+v", notes)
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

// diesAt is rounds until so many seconds of it have been asked for; then its
// helper is gone.
type diesAt struct {
	*rounds.Player
	at float64
}

func (d diesAt) Until(to float64, most int) (lang.Given, error) {
	if to > d.at {
		return lang.Given{}, errors.New("the helper is gone")
	}
	return d.Player.Until(to, most)
}

// A language that stops answering as its set is made for a file ends the
// file, and the reason is given with its place: what is heard goes on
// without it, and a file would have a hole that nobody is told of.
func TestALanguageThatStopsEndsARender(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	open := func() (lang.NotePlayer, io.Closer, error) { return diesAt{rounds.New(), 2}, nil, nil }
	frames := 0
	_, err := RenderIn(ahead.Runner(rounds.New(), open, ahead.Options{}), engine.New(), testCache, roundsSong, 4,
		func(b []float32) error { frames += len(b) / 2; return nil })
	if err == nil || !strings.Contains(err.Error(), "the helper is gone, ") || frames < engine.SampleRate || frames > 3*engine.SampleRate {
		t.Errorf("after %d frames: %v", frames, err)
	}
	var hang atomic.Bool
	free := make(chan struct{})
	defer close(free)
	slow := func() (lang.NotePlayer, io.Closer, error) { return hangs{rounds.New(), &hang, free}, nil, nil }
	frames = 0
	_, err = RenderIn(ahead.Runner(rounds.New(), slow, ahead.Options{Limit: 200 * time.Millisecond}), engine.New(), testCache, roundsSong, 4,
		func(b []float32) error {
			if frames += len(b) / 2; frames > engine.SampleRate {
				hang.Store(true)
			}
			return nil
		})
	if err == nil || !strings.Contains(err.Error(), "the language did not answer, ") {
		t.Errorf("one that does not answer: %v", err)
	}
}

// What a set says as it is rendered is told with the render, each thing once,
// and what went wrong before the rest.
func TestARenderTellsWhatTheSetSaid(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	notes, err := RenderIn(ahead.Runner(rounds.New(), openRounds, ahead.Options{}), engine.New(), testCache,
		"lead:\n  say here we go\n  rest 1\n", 3, func([]float32) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if n := len(slices.DeleteFunc(notes, func(n Note) bool { return n.Text != "here we go" })); n != 1 {
		t.Errorf("said %d times", n)
	}
	var said []lang.Event
	for i := range 60 {
		said = append(said, lang.Event{Kind: lang.EventSaid, Text: fmt.Sprint(i)}, lang.Event{Kind: lang.EventSaid, Text: "again"})
	}
	said = append(said, lang.Event{Kind: lang.EventMistake, Line: 3, Text: "no such thing"})
	got := saidOnce(said)
	if len(got) != mostSaid+1 || !got[0].Warn || got[0].Line != 3 || got[mostSaid].Text != "(and 22 more things the set said)" {
		t.Errorf("%d told, the first %+v and the last %+v", len(got), got[0], got[len(got)-1])
	}
}

// lacking is rounds with a sound that is not there.
type lacking struct{ *rounds.Player }

func (lacking) Mistakes(string) []lang.Mistake {
	return []lang.Mistake{{Line: 2, Text: "there is no sample called gong", Warning: true},
		{Line: 3, Text: "the voice bell is left out here", Warning: true, Absent: true}}
}
func (lacking) Hints(string) []lang.Mistake   { return nil }
func (lacking) Aimless(string) []lang.Mistake { return nil }

// A sound a set names that is not there is an error to whoever checks the
// set, marked as one it plays with; and a render goes on without it, and says
// so.
func TestASoundThatIsNotThereIsAnErrorThatASetPlaysWith(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	in := ahead.Runner(lacking{rounds.New()}, openRounds, ahead.Options{})
	s := NewIn(in, engine.New(), testCache)
	defer s.Close()
	const set = "lead:\n  hit gong\n  play 60\n  rest 1\n"
	want := Note{Kind: "err", Line: 2, Text: "there is no sample called gong", Warn: true}
	if got := s.Check(set); !slices.Contains(got, want) {
		t.Errorf("checked: %+v", got)
	}
	// one of the language's own that is left out is a warning
	if left := (Note{Kind: "log", Line: 3, Text: "the voice bell is left out here", Warn: true}); !slices.Contains(s.Check(set), left) {
		t.Errorf("checked: %+v", s.Check(set))
	}
	frames := 0
	got, err := RenderIn(in, engine.New(), testCache, set, 1, func(b []float32) error { frames += len(b) / 2; return nil })
	want.Kind = "log"
	if err != nil || frames != engine.SampleRate || !slices.Contains(got, want) {
		t.Errorf("rendered %d frames: %v, %+v", frames, err, got)
	}
}

// told is a language that says what is left out as it takes a set, and not when it is asked of its text: only
// then does it know what the program can play.
type told struct{ lang.NotePlayer }

func (p told) Run(r lang.Run) ([]lang.Mistake, error) {
	m, err := p.NotePlayer.Run(r)
	return append(m, lang.Mistake{Line: 2, Text: "the sample gong is left out here", Warning: true, Absent: true}), err
}

// A set that names a sound the language leaves out passes, and the sound is named, also where that is said as the set is taken.
func TestASoundLeftOutThatIsToldAsASetIsTaken(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	in := ahead.Runner(rounds.New(), func() (lang.NotePlayer, io.Closer, error) {
		p, c, err := openRounds()
		return told{p}, c, err
	}, ahead.Options{})
	s := NewIn(in, engine.New(), testCache)
	defer s.Close()
	got := s.Check("lead:\n  hit gong\n  play 60\n  rest 1\n")
	if !slices.Contains(got, Note{Kind: "log", Line: 2, Text: "the sample gong is left out here", Warn: true}) {
		t.Errorf("checked: %+v", got)
	}
	for _, n := range got {
		if n.Kind == "err" {
			t.Errorf("it does not pass: %+v", n)
		}
	}
}

// A language that brings its own voices: its notes sound as the voices make
// them, at the level Glicol's own sound has, and nothing of the program's is
// heard under or beside them: not the tone, nor a sample twice. The person's
// own sample is played by the sampler on the same track, at its own level, and
// one that nobody has is silent.
func TestALanguageWithVoicesOfItsOwn(t *testing.T) {
	dir := ownFolders(t)
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "mine.wav"), toneWAV(), 0o644); err != nil {
		t.Fatal(err)
	}
	synth.LoadSamples(dir)
	var opened []*aheadtest.Steps // one for each engine: what is heard, and the trial
	open := func(o lang.Options) (ahead.Source, error) {
		opened = append(opened, &aheadtest.Steps{Voices: []string{"bell"}, Samples: []string{"thud", "mine"}})
		return opened[len(opened)-1], nil
	}
	in := ahead.Runner(rounds.New(), openRounds, ahead.Options{Sound: open, Samples: synth.SampleNames})
	play := func(code string) (sound []float32, e *engine.Engine) {
		t.Helper()
		e = engine.New()
		notes, err := RenderIn(in, e, testCache, code, 0.5, func(b []float32) error { sound = append(sound, b...); return nil })
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range notes {
			if n.Kind == "err" {
				t.Errorf("%+v", n)
			}
		}
		return sound, e
	}
	high := func(sound []float32, from, to int) (lo, hi float32) {
		lo = 9
		for f := from; f < to; f++ {
			lo, hi = min(lo, sound[2*f]), max(hi, sound[2*f])
		}
		return lo, hi
	}
	// a voice, and a sample the module has: a step each, and nothing else
	for _, line := range []string{"play 60 for 0.5 level 0.5", "hit thud for 0.5 level 0.5"} {
		sound, _ := play("tempo 120\n\nlead:\n  " + line + "\n  rest 4\n")
		if lo, hi := high(sound, 2400, 9600); math.Abs(float64(lo)-0.5) > 0.002 || math.Abs(float64(hi)-0.5) > 0.002 {
			t.Errorf("%s: from %v to %v, and it is 0.5 all through", line, lo, hi)
		}
		if lo, hi := high(sound, 14400, 23000); lo != 0 && math.Abs(float64(lo)) > 1e-3 || hi > 1e-3 {
			t.Errorf("%s: after it, %v to %v", line, lo, hi)
		}
	}
	// the person's own of that name: the sampler plays theirs
	opened = nil
	own, _ := play("tempo 120\n\nlead:\n  hit mine for 0.5\n  rest 4\n")
	if _, hi := high(own, 0, 9600); hi < 0.05 {
		t.Errorf("the person's own sample is at %v", hi)
	}
	if n := len(opened[len(opened)-1].Given()) + len(opened[len(opened)-2].Given()); n != 0 {
		t.Errorf("the source was given %d notes that are not its", n)
	}
	// both on one part, and the soft note does not turn the voice down
	both, _ := play("tempo 120\n\nlead:\n  play 60 for 0.8 level 0.5\n  hit mine level 0.01\n  rest 4\n")
	if lo, _ := high(both, 9600, 18000); lo < 0.4 {
		t.Errorf("the voice is at %v beside a soft sample", lo)
	}
	none, _ := play("tempo 120\n\nlead:\n  hit nobodys\n  play 60 on nobodys\n  rest 4\n")
	if _, hi := high(none, 0, 24000); hi != 0 {
		t.Errorf("sounds that nothing has are at %v", hi)
	}
	// what the set gives an instrument plays that
	tone, _ := play("tempo 120\n\n# lead plays tone sine\nlead:\n  play 60 for 0.5 level 0.5\n  rest 4\n")
	if lo, hi := high(tone, 2400, 9600); lo > -0.01 || hi < 0.01 {
		t.Errorf("a part given an instrument is from %v to %v", lo, hi)
	}
}

// A set in a language of notes is played at the tempo that its bars are counted by: a bpm line's, and the code's own where it
// names one; in any time, and in a section with a tempo line too, which does nothing.
func TestTheTempoAndTheBarsOfALanguageOfNotesAgree(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	in := ahead.Runner(rounds.New(), openRounds, ahead.Options{})
	const lead = "lead:\n  play 60 for 0.1\n  rest 1\n"
	for set, bpm := range map[string]float64{
		"# bpm 90\n" + lead:             90,
		"# bpm 90\n# time 3/4\n" + lead: 90,
		"tempo 60\n# bpm 90\n" + lead:   60,
		"# section a 1 bars: lead\n# section b 1 bars: lead\n# b tempo 180\n# bpm 90\n" + lead: 90,
	} {
		e := engine.New()
		var at []float64
		if _, err := RenderNotesIn(in, e, testCache, set, 6, func([]float32) error { return nil }, func(block int64, ns []engine.ChainNote) {
			for _, n := range ns {
				at = append(at, float64(block+int64(n.Frame))/engine.SampleRate)
			}
		}); err != nil {
			t.Fatal(err)
		}
		if e.BPM() != bpm {
			t.Errorf("the bars go at %v, and not %v, of\n%s", e.BPM(), bpm, set)
		}
		for i := 1; i < len(at); i++ {
			if d := at[i] - at[i-1] - 60/bpm; d < -0.001 || d > 0.001 {
				t.Errorf("notes at %v, and not %v apart, of\n%s", at, 60/bpm, set)
				break
			}
		}
		if len(at) < 6 {
			t.Errorf("%d notes, of\n%s", len(at), set)
		}
	}
}
