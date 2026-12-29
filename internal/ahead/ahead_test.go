package ahead

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

const rate = 48000

const song = `tempo 120

lead:
  play 60 for 0.5 level 0.8
  rest 0.5
  pick 64 67 71 on piano
  rest 0.25

kick:
  hit bd
  rest 1
`

func start(t *testing.T, open Open, o Options) *Player {
	t.Helper()
	p, err := Engine(open, o).Start(lang.Options{SampleRate: rate})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p.(*Player)
}

func theRounds() (lang.NotePlayer, io.Closer, error) { return rounds.New(), nil, nil }

// at is when each note starts, in frames from the start, with what it is.
func played(t *testing.T, p *Player, seconds float64, block int) []string {
	t.Helper()
	var out []string
	for clock := 0; clock < int(seconds*rate); clock += block {
		blk, err := p.Render(block)
		if err != nil {
			t.Fatal(err)
		}
		if len(blk.Parts) != 0 || len(blk.Sound) != 0 {
			t.Fatal("a language of notes gives no sound")
		}
		for _, n := range blk.Notes {
			out = append(out, fmt.Sprintf("%d %s %g %s %s %g %g", clock+n.Frame, n.Part, n.Pitch, n.Voice, n.Drum, n.Length, n.Level))
		}
	}
	return out
}

// The notes a language gives start on their own frames, and are the same
// whatever the size of the blocks they are asked for in.
func TestTheNotesStartOnTheirFrames(t *testing.T) {
	direct := rounds.New()
	if wrong, err := direct.Run(lang.Run{Code: song, Tempo: 120}); err != nil || len(wrong) != 0 {
		t.Fatal(wrong, err)
	}
	given, err := direct.Until(8, 0)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, ev := range given.Events {
		if ev.Kind == lang.EventNote {
			want = append(want, fmt.Sprintf("%d %s %g %s %s %g %g", int(math.Round(ev.At*rate)), ev.Part, ev.Pitch, ev.Voice, ev.Drum, ev.Length, ev.Level))
		}
	}
	if len(want) < 30 {
		t.Fatalf("the song gives %d notes in 8 seconds", len(want))
	}
	for _, block := range []int{64, 480, 1024, 48000} {
		p := start(t, theRounds, Options{Wait: 5 * time.Second})
		p.SetTempo(120)
		if err := p.Update(song); err != nil {
			t.Fatal(err)
		}
		got := played(t, p, 8, block)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("in blocks of %d: %d notes, want %d\n got %v\nwant %v", block, len(got), len(want), got[:min(6, len(got))], want[:6])
		}
		if c := p.Counts(); c != (Counts{}) {
			t.Errorf("in blocks of %d: %+v", block, c)
		}
		if p.OwnTempo() != 120 && block == 64 {
			t.Logf("the set's own tempo is said as %g", p.OwnTempo())
		}
	}
}

// A set with a mistake in it is refused, with the line, and what plays goes on.
func TestASetWithAMistakeIsRefused(t *testing.T) {
	p := start(t, theRounds, Options{Wait: 5 * time.Second})
	if err := p.Update(song); err != nil {
		t.Fatal(err)
	}
	before := len(played(t, p, 1, 480))
	var refused *Refused
	if err := p.Update("lead:\n  play sixty\n"); !errors.As(err, &refused) || refused.Mistakes[0].Line != 2 {
		t.Fatalf("a mistake on line 2: %v", err)
	}
	if err := p.Update("lead:\n  play sixty\n  nothing such\n  play 60 and so on\n"); err == nil || !strings.HasPrefix(err.Error(), "line 2: ") || !strings.HasSuffix(err.Error(), " (and 2 more)") {
		t.Errorf("three mistakes: %v", err)
	}
	two := &Refused{Mistakes: []lang.Mistake{{Line: 1, Text: "it may be wrong", Warning: true}, {Line: 3, Text: "it is wrong"}}}
	if two.Error() != "line 3: it is wrong (and 1 more)" {
		t.Errorf("what it was refused for comes after a warning: %v", two)
	}
	if after := len(played(t, p, 1, 480)); after == 0 || before == 0 {
		t.Errorf("%d notes in the second before, %d in the one after: what played has stopped", before, after)
	}
}

// stub is a language that does as a test says.
type stub struct {
	mu    sync.Mutex
	until func(to float64, most int) (lang.Given, error)
	runs  []lang.Run
}

func (s *stub) Run(r lang.Run) ([]lang.Mistake, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append(s.runs, r)
	return nil, nil
}
func (s *stub) Until(to float64, most int) (lang.Given, error) { return s.until(to, most) }
func (s *stub) Came(lang.Came) error                           { return nil }
func (s *stub) Stop(float64, string) error                     { return nil }

// A language that does not answer does not hold the sound up: every block
// is made in its time. It is started again and given its set, which
// begins when its first notes are there.
func TestALanguageThatHangsDoesNotHoldTheSoundUp(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	var opened atomic.Int32
	var second *stub
	open := func() (lang.NotePlayer, io.Closer, error) {
		if opened.Add(1) == 1 {
			return &stub{until: func(float64, int) (lang.Given, error) { <-hang; return lang.Given{}, nil }}, nil, nil
		}
		next := 0.0
		s := &stub{}
		s.until = func(to float64, most int) (lang.Given, error) {
			var g lang.Given
			s.mu.Lock()
			from := s.runs[len(s.runs)-1].At
			s.mu.Unlock()
			for next = max(next, math.Ceil(from*10)/10); next < to; next += 0.1 {
				g.Events = append(g.Events, lang.Event{At: next, Kind: lang.EventNote, Part: "a", Pitch: 60})
			}
			g.UpTo = to
			return g, nil
		}
		second = s
		return s, nil, nil
	}
	p := start(t, open, Options{Wait: 2 * time.Millisecond, Limit: 150 * time.Millisecond})
	if err := p.Update("anything"); err != nil {
		t.Fatal(err)
	}
	const block = 480 // a hundredth of a second
	var longest time.Duration
	notes, first := 0, -1
	for n := 0; n < 150; n++ { // a second and a half of sound, at the speed it is heard
		began := time.Now()
		blk, err := p.Render(block)
		if err != nil {
			t.Fatal(err)
		}
		if took := time.Since(began); took > longest {
			longest = took
		}
		if len(blk.Notes) > 0 && first < 0 {
			first = n
		}
		notes += len(blk.Notes)
		time.Sleep(10*time.Millisecond - time.Since(began))
	}
	// it waits 2 ms for notes at most; the language is given 150 ms to answer. A block
	// that took nearly that long waited for it (a busy machine is allowed 60)
	if longest > 60*time.Millisecond {
		t.Errorf("a block took %v: the sound waited for the language", longest)
	}
	t.Logf("the longest block took %v", longest)
	c := p.Counts()
	if c.Hung != 1 || c.Stopped || opened.Load() != 2 {
		t.Errorf("%+v, opened %d times: want hung once, and started again", c, opened.Load())
	}
	if notes < 5 {
		t.Errorf("%d notes after it was started again (the first in block %d)", notes, first)
	}
	if second == nil || len(second.runs) != 1 || second.runs[0].Code != "anything" || second.runs[0].At != 0 {
		t.Errorf("started again, it was given %+v: want its set, from its start, as nothing of it had been heard", second)
	}
}

// One that never answers is left stopped after three times, and that is said.
func TestALanguageThatNeverAnswersIsStopped(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	open := func() (lang.NotePlayer, io.Closer, error) {
		return &stub{until: func(float64, int) (lang.Given, error) { <-hang; return lang.Given{}, nil }}, nil, nil
	}
	p := start(t, open, Options{Limit: 30 * time.Millisecond})
	p.Update("anything")
	for n := 0; n < 100 && !p.Counts().Stopped; n++ {
		p.Render(480)
		time.Sleep(10 * time.Millisecond)
	}
	c := p.Counts()
	if !c.Stopped || c.Hung != Hangs {
		t.Fatalf("%+v", c)
	}
	said := p.Said() // each new start is said, and then that it is stopped
	if len(said) != Hangs || said[0].Kind != lang.EventMistake || !strings.Contains(said[0].Text, "is started again") || !strings.Contains(said[Hangs-1].Text, "is stopped") {
		t.Errorf("it says %+v", said)
	}
	if err := p.Update("anything"); err != nil || p.Counts().Stopped { // run again, it is tried again
		t.Errorf("run again: %v, %+v", err, p.Counts())
	}
}

// Too many notes: a block is given no more than MostInBlock, and the rest
// are left out and counted. A note that comes late is played at once, and
// one that comes too late is left out.
func TestTooManyNotesAndLateOnes(t *testing.T) {
	gave := false
	s := &stub{}
	s.until = func(to float64, most int) (lang.Given, error) {
		g := lang.Given{UpTo: to}
		if !gave {
			gave = true
			for range 1000 {
				g.Events = append(g.Events, lang.Event{At: 0.005, Kind: lang.EventNote, Part: "a", Pitch: 60})
			}
			g.Events = append(g.Events,
				lang.Event{At: 0.03, Kind: lang.EventNote, Part: "late", Pitch: 61},
				lang.Event{At: 0.2, Kind: lang.EventSaid, Text: "hello"},
				lang.Event{At: 0.2, Kind: lang.EventTempo, Tempo: 96})
		}
		return g, nil
	}
	p := start(t, func() (lang.NotePlayer, io.Closer, error) { return s, nil, nil }, Options{Wait: time.Second})
	p.Update("anything")
	blk, _ := p.Render(480) // 0 to 0.01 s
	if len(blk.Notes) != MostInBlock || p.Counts().LeftOut != 1000-MostInBlock {
		t.Errorf("%d notes in the block, %+v", len(blk.Notes), p.Counts())
	}
	for range 5 { // to 0.06 s, with the note of 0.03 s held back
		p.mu.Lock()
		held := p.queue
		p.queue = nil
		p.mu.Unlock()
		p.Render(480)
		p.mu.Lock()
		p.queue = held
		p.mu.Unlock()
	}
	blk, _ = p.Render(480)
	if len(blk.Notes) != 1 || blk.Notes[0].Part != "late" || blk.Notes[0].Frame != 0 || p.Counts().Late != 1 {
		t.Errorf("a note 30 ms late: %+v, %+v", blk.Notes, p.Counts())
	}
	p.mu.Lock()
	p.queue = append(p.queue, due{Event: lang.Event{At: 0, Kind: lang.EventNote, Part: "too late", Pitch: 62}})
	p.mu.Unlock()
	left := p.Counts().LeftOut
	if blk, _ = p.Render(480); len(blk.Notes) != 0 || p.Counts().LeftOut != left+1 {
		t.Errorf("a note 70 ms late: %+v, %+v", blk.Notes, p.Counts())
	}
	for range 20 {
		p.Render(480)
	}
	// what the set said, and that notes were left out
	if said := p.Said(); len(said) != 2 || said[0].Text != "hello" || said[1].Kind != lang.EventMistake || !strings.Contains(said[1].Text, "notes were left out") || p.OwnTempo() != 96 {
		t.Errorf("said %+v, tempo %g", said, p.OwnTempo())
	}
}

// A language that answers short is asked again from where it stopped.
func TestALanguageThatAnswersShortIsAskedAgain(t *testing.T) {
	next := 0
	s := &stub{}
	s.until = func(to float64, most int) (lang.Given, error) {
		var g lang.Given
		for n := 0; n < 3 && float64(next)/100 < to; n++ { // three at a time, however many are asked for
			g.Events = append(g.Events, lang.Event{At: float64(next) / 100, Kind: lang.EventNote, Part: "a", Pitch: 60})
			next++
		}
		g.UpTo = min(to, float64(next)/100)
		return g, nil
	}
	p := start(t, func() (lang.NotePlayer, io.Closer, error) { return s, nil, nil }, Options{Wait: 5 * time.Second})
	p.Update("anything")
	if got := played(t, p, 2, 480); len(got) != 200 {
		t.Errorf("%d notes of 200", len(got))
	}
	if c := p.Counts(); c != (Counts{}) {
		t.Errorf("%+v", c)
	}
}

// A set that a Player of the engine has taken is run beside the thread
// that calls: Update does not wait for the language, the set plays, and
// each of its parts has a track of silence for the program's voices.
func TestASetThatWasTriedIsNotWaitedFor(t *testing.T) {
	var slow chan struct{}
	var runs atomic.Int32
	open := func() (lang.NotePlayer, io.Closer, error) {
		r := rounds.New()
		return slowRun{r, slow, &runs}, nil, nil
	}
	e := Engine(open, Options{Wait: 5 * time.Second, Parts: func(string) []string { return []string{"lead", "kick"} }})
	trial, _ := e.Start(lang.Options{SampleRate: rate})
	heard, _ := e.Start(lang.Options{SampleRate: rate})
	defer trial.Close()
	defer heard.Close()
	if err := trial.Update(song); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	if err := heard.Update(song); err != nil || time.Since(began) > 20*time.Millisecond {
		t.Fatalf("a set that was tried: %v after %v", err, time.Since(began))
	}
	blk, err := heard.Render(rate) // a second of it
	if err != nil || len(blk.Notes) < 4 {
		t.Fatalf("%d notes in its first second: %v", len(blk.Notes), err)
	}
	if !slices.Equal(blk.Parts, []string{"lead", "kick"}) || len(blk.Sound) != 2 || len(blk.Sound[0]) != 2*rate || blk.Sound[0][100] != 0 {
		t.Errorf("its parts are %v, with %d sounds", blk.Parts, len(blk.Sound))
	}
	hp := heard.(*Player)
	if hp.Taken() != 1 {
		t.Errorf("it has taken %d sets", hp.Taken())
	}
	// started again, it has no set and gives nothing, until it is given one
	hp.Restart()
	if blk, _ := heard.Render(rate); len(blk.Notes) != 0 || len(blk.Parts) != 0 {
		t.Errorf("started again, it gives %d notes and %v", len(blk.Notes), blk.Parts)
	}
	if err := heard.Update(song); err != nil {
		t.Fatal(err)
	}
	if blk, _ := heard.Render(rate); len(blk.Notes) < 4 || blk.Notes[0].Frame != 0 {
		t.Errorf("given its set again, %d notes", len(blk.Notes))
	}
	// one the trial has not seen is asked at once, and its mistake is the error
	var refused *Refused
	if err := heard.Update("lead:\n  play sixty\n"); !errors.As(err, &refused) {
		t.Errorf("a set that was not tried: %v", err)
	}
}

// slowRun is rounds, whose Run counts.
type slowRun struct {
	*rounds.Player
	slow chan struct{}
	runs *atomic.Int32
}

func (s slowRun) Run(r lang.Run) ([]lang.Mistake, error) {
	s.runs.Add(1)
	return s.Player.Run(r)
}

// warns is a language that takes every set, with a warning.
type warns struct{ stub }

func (w *warns) Run(lang.Run) ([]lang.Mistake, error) {
	return []lang.Mistake{{Line: 3, Text: "there is no sample called nosuch", Warning: true}}, nil
}

// What a language warns of as it takes a set is said, with its line, once
// for each time the set is taken: the set plays, and the person is told.
func TestAWarningOfASetIsSaid(t *testing.T) {
	open := func() (lang.NotePlayer, io.Closer, error) {
		w := &warns{}
		w.until = func(to float64, _ int) (lang.Given, error) { return lang.Given{UpTo: to}, nil }
		return w, nil, nil
	}
	e := Engine(open, Options{Wait: time.Second})
	trial, _ := e.Start(lang.Options{SampleRate: rate})
	heard, _ := e.Start(lang.Options{SampleRate: rate})
	defer trial.Close()
	defer heard.Close()
	for i := range 1000 { // the trial is asked of every set, and nobody asks what it said
		if err := trial.Update(fmt.Sprint("set ", i)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(trial.(*Player).Said()); n != saidKept {
		t.Errorf("the trial keeps %d things said, want %d and no more", n, saidKept)
	}
	if err := trial.Update("a set"); err != nil {
		t.Fatal(err)
	}
	if err := heard.Update("a set"); err != nil { // beside the sound's thread, as the trial took it
		t.Fatal(err)
	}
	heard.Render(480)
	said := heard.(*Player).Said()
	if len(said) != 1 || said[0].Kind != lang.EventMistake || said[0].Line != 3 || !strings.Contains(said[0].Text, "nosuch") {
		t.Errorf("said %+v", said)
	}
	if again := heard.(*Player).Said(); len(again) != 0 {
		t.Errorf("said a second time: %+v", again)
	}
}

// A language that answers, and then does not, each time it is started
// again (a set that sleeps and then takes too long) is not let begin anew
// for ever: it is stopped after three times, and each is said.
func TestALanguageThatHangsAgainAndAgainIsStopped(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	open := func() (lang.NotePlayer, io.Closer, error) {
		asked := 0
		s := &stub{}
		s.until = func(to float64, _ int) (lang.Given, error) {
			if asked++; asked > 2 { // its first notes come in time
				<-hang
			}
			return lang.Given{UpTo: to, Events: []lang.Event{{At: max(to-0.22, 0), Kind: lang.EventNote, Part: "a", Pitch: 60}}}, nil
		}
		return s, nil, nil
	}
	p := start(t, open, Options{Limit: 30 * time.Millisecond})
	p.Update("anything")
	notes := 0
	for n := 0; n < 300 && !p.Counts().Stopped; n++ {
		blk, _ := p.Render(480)
		notes += len(blk.Notes)
		time.Sleep(10 * time.Millisecond)
	}
	if c := p.Counts(); !c.Stopped || c.Hung != Hangs {
		t.Fatalf("%+v after %d notes: it goes on beginning anew", c, notes)
	}
	if notes == 0 {
		t.Error("its first notes did not come")
	}
	if said := p.Said(); len(said) < Hangs || !strings.Contains(said[len(said)-1].Text, "is stopped") {
		t.Errorf("it says %+v", said)
	}
}

func TestOneNoteWasLeftOut(t *testing.T) {
	if one, two := leftOut(1), leftOut(2); !strings.HasPrefix(one, "1 note was left out: it came") || !strings.HasPrefix(two, "2 notes were left out: they came") {
		t.Error(one, two)
	}
}

// A language that ends as it is asked, and is started again: what it had given for
// the moments to come is played, and the new start begins after it, so that no
// note is there twice and none is missing between.
func TestANewStartBeginsAfterWhatWasGiven(t *testing.T) {
	var opened atomic.Int32
	open := func() (lang.NotePlayer, io.Closer, error) {
		first := opened.Add(1) == 1
		s := &stub{}
		n := 0
		s.until = func(to float64, _ int) (g lang.Given, err error) {
			if first && to > 0.5 {
				return g, errors.New("it ended")
			}
			from := s.runs[len(s.runs)-1].At
			for ; from+float64(n)/100 < to-1e-9; n++ { // a note each hundredth of a second
				g.Events = append(g.Events, lang.Event{At: from + float64(n)/100, Kind: lang.EventNote, Part: "a", Pitch: 60})
			}
			g.UpTo = to
			return g, nil
		}
		return s, nil, nil
	}
	p := start(t, open, Options{})
	p.Update("anything")
	var at []int
	for clock := 0; clock < rate; clock += 480 {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) { // as it is heard
			p.mu.Lock()
			given := p.upTo >= p.now()+0.24
			p.mu.Unlock()
			if given {
				break
			}
		}
		blk, _ := p.Render(480)
		for _, n := range blk.Notes {
			at = append(at, clock+n.Frame)
		}
	}
	if c := p.Counts(); c.Hung != 1 || opened.Load() != 2 {
		t.Fatalf("%+v, opened %d times", c, opened.Load())
	}
	for i, f := range at {
		if i > 0 && (f-at[i-1] < 470 || f-at[i-1] > 490) {
			t.Errorf("a note at frame %d, and the one before it at %d", f, at[i-1])
		}
	}
	if len(at) != 100 {
		t.Errorf("%d notes in a second, want 100", len(at))
	}
}

// A Player is closed at once though its language hangs, and it is not started again.
func TestClosingWhileTheLanguageHangs(t *testing.T) {
	hang, asked := make(chan struct{}), make(chan struct{}, 1)
	defer close(hang)
	var opened atomic.Int32
	open := func() (lang.NotePlayer, io.Closer, error) {
		opened.Add(1)
		return &stub{until: func(float64, int) (lang.Given, error) {
			asked <- struct{}{}
			<-hang
			return lang.Given{}, nil
		}}, nil, nil
	}
	x, err := Engine(open, Options{Limit: time.Minute}).Start(lang.Options{SampleRate: rate})
	if err != nil {
		t.Fatal(err)
	}
	if err := x.Update("anything"); err != nil {
		t.Fatal(err)
	}
	<-asked
	start := time.Now()
	x.Close()
	if took := time.Since(start); took > 10*time.Second || opened.Load() != 1 {
		t.Errorf("closing it took %v, and it was opened %d times", took, opened.Load())
	}
}
