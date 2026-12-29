package ahead

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// shelf opens copies of a language that keeps what a set leaves in it: each
// note's pitch is the number of the copy, times 100, and how many sets that copy
// has taken. A set that says "wrong" is refused.
type shelf struct {
	mu     sync.Mutex
	opened int
	open   int // now
}

type onShelf struct {
	s           *shelf
	copy, taken int
	at          float64
	n           int
}

func (s *shelf) copyOf() (lang.NotePlayer, io.Closer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opened++
	s.open++
	c := &onShelf{s: s, copy: s.opened}
	return c, c, nil
}

func (c *onShelf) Close() error {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.s.open--
	return nil
}

func (c *onShelf) Run(r lang.Run) ([]lang.Mistake, error) {
	if strings.Contains(r.Code, "wrong") {
		return []lang.Mistake{{Line: 1, Text: "wrong"}}, nil
	}
	if c.taken++; c.taken == 1 {
		c.at = r.At
	}
	return nil, nil
}

// a note each hundredth of a second, from when its first set begins
func (c *onShelf) Until(to float64, _ int) (lang.Given, error) {
	g := lang.Given{UpTo: to}
	for ; c.at+float64(c.n)/100 < to-1e-9; c.n++ {
		g.Events = append(g.Events, lang.Event{At: c.at + float64(c.n)/100, Kind: lang.EventNote, Part: "a", Pitch: float64(100*c.copy + c.taken)})
	}
	return g, nil
}

func (c *onShelf) Came(lang.Came) error       { return nil }
func (c *onShelf) Stop(float64, string) error { return nil }

// Each set that is opened has a copy of the language to itself; the same set, run
// again as it is changed, keeps the one it has. The change is made in time: no
// note is missing between the two, and none is there twice.
func TestEachSetHasACopyOfItsOwn(t *testing.T) {
	for _, tried := range []bool{false, true} { // run at once, or beside the thread that calls
		s := &shelf{}
		e := Engine(s.copyOf, Options{Wait: 5 * time.Second})
		one, _ := e.Start(lang.Options{SampleRate: rate})
		p := one.(*Player)
		defer p.Close()
		pitches := map[float64]int{}
		var times []int
		clock := 0
		play := func(set int, code string) {
			t.Helper()
			p.OfSet(set)
			if tried {
				e.(*engine).taken(code)
			}
			err := p.Update(code)
			if refused := strings.Contains(code, "wrong"); (err != nil) != (refused && !tried) {
				t.Fatal(code, err)
			}
			for range 20 { // a second, as it is heard: a quarter of one is given ahead
				for given := clock == 0 && !tried; !given; time.Sleep(100 * time.Microsecond) {
					p.mu.Lock()
					given = p.next == nil && p.upTo >= p.now()+0.24
					p.mu.Unlock()
				}
				blk, err := p.Render(2400)
				if err != nil {
					t.Fatal(err)
				}
				for _, n := range blk.Notes {
					pitches[n.Pitch]++
					times = append(times, clock+n.Frame)
				}
				clock += 2400
			}
		}
		play(1, "one")
		play(1, "one, changed")
		play(2, "two, wrong") // refused: what plays goes on
		if n := pitches[101] + pitches[102]; n != 300 && n != 301 || len(pitches) != 2 {
			t.Errorf("tried %v: one set, changed, plays %v", tried, pitches)
		}
		play(2, "two")
		play(2, "two, changed")
		clear(pitches)
		play(2, "two, changed again")
		if len(pitches) != 2 { // what had been given before the change, and what came after it
			t.Errorf("tried %v: the second set, changed, plays %v", tried, pitches)
		}
		for n := range pitches {
			if n < 200 || int(n)%100 < 2 {
				t.Errorf("tried %v: the second set plays %v: not in a copy of its own", tried, pitches)
			}
		}
		clear(pitches)
		play(1, "one")
		if len(pitches) != 2 || pitches[501]+pitches[401] == 0 { // it has been opened again: from its beginning
			t.Errorf("tried %v: the first set, opened again, plays %v", tried, pitches)
		}
		for i, at := range times {
			if i > 0 && (at-times[i-1] < 470 || at-times[i-1] > 490) {
				t.Errorf("tried %v: a note %d frames after the last", tried, at-times[i-1])
			}
		}
		s.mu.Lock()
		if s.open != 1 {
			t.Errorf("tried %v: %d copies are open", tried, s.open)
		}
		s.mu.Unlock()
		if c := p.Counts(); c != (Counts{}) {
			t.Errorf("tried %v: %+v", tried, c)
		}
	}
}

// behind is a language that works out a set that says "much" at a tenth of the
// speed it is played at, and any other at once. As in a language that has worked
// out what plays up to a moment, what it is given to run begins no sooner than it
// has got to.
type behind struct {
	much     bool
	next     string
	from, to float64
}

func (b *behind) Run(r lang.Run) ([]lang.Mistake, error) {
	if b.next == "" {
		b.to = r.At
	}
	b.next, b.from = r.Code, r.At
	return nil, nil
}

func (b *behind) Until(to float64, _ int) (lang.Given, error) {
	if b.to >= b.from {
		b.much = strings.Contains(b.next, "much")
	}
	if b.much {
		time.Sleep(10 * time.Millisecond)
		to = min(to, b.to+0.001)
	}
	at := b.to
	b.to = max(b.to, to)
	return lang.Given{UpTo: b.to, Events: []lang.Event{{At: at, Kind: lang.EventNote, Part: "a", Pitch: 60}}}, nil
}

func (b *behind) Came(lang.Came) error       { return nil }
func (b *behind) Stop(float64, string) error { return nil }

// A set the language cannot keep up with is said, once; and the set run after it,
// the same one mended, plays from its moment.
func TestASetAfterOneThatIsTooMuchIsHeard(t *testing.T) {
	opened := 0
	p := start(t, func() (lang.NotePlayer, io.Closer, error) { opened++; return &behind{}, nil, nil }, Options{})
	play := func(code string, seconds int) (late int) {
		t.Helper()
		if err := p.Update(code); err != nil {
			t.Fatal(err)
		}
		for range 100 * seconds {
			blk, err := p.Render(480)
			if err != nil {
				t.Fatal(err)
			}
			if late++; len(blk.Notes) > 0 {
				late = 0 // blocks since the last note
			}
			time.Sleep(10 * time.Millisecond)
		}
		return late
	}
	if late := play("a set", 1); late > 40 || opened != 1 {
		t.Errorf("a set it keeps up with: no note in the last %d blocks, and it was opened %d times", late, opened)
	}
	p.Said()
	if late := play("too much", 4); late < 100 {
		t.Fatalf("it keeps up with a set that is too much: a note %d blocks ago", late)
	}
	told := 0
	for _, e := range p.Said() {
		if strings.HasPrefix(e.Text, "the language cannot keep up with this set") {
			told++
		}
	}
	if told != 1 {
		t.Errorf("it was said %d times", told)
	}
	if late := play("mended", 1); late > 40 || opened != 2 {
		t.Errorf("the set after it: no note in the last %d blocks, and it was opened %d times", late, opened)
	}
	if said := fmt.Sprint(p.Said()); !strings.Contains(said, "seconds behind with the set before this one, and is started again") {
		t.Errorf("it says %s", said)
	}
	if play("mended", 1); opened != 2 {
		t.Error("run again, it does not go on where it is")
	}
}

// held is a language that keeps the set "slow" until it is let go.
type held struct {
	onShelf
	began, goes chan struct{}
}

func (h *held) Run(r lang.Run) ([]lang.Mistake, error) {
	if r.Code == "slow" {
		h.began <- struct{}{}
		<-h.goes
	}
	return h.onShelf.Run(r)
}

// A set run after it was told to begin again plays from its start, though another set
// was still being taken then.
func TestASetRunAfterItBeganAgain(t *testing.T) {
	began, goes := make(chan struct{}), make(chan struct{})
	open := func() (lang.NotePlayer, io.Closer, error) {
		return &held{onShelf{s: &shelf{}}, began, goes}, nil, nil
	}
	e := Engine(open, Options{Wait: 5 * time.Second})
	trial, _ := e.Start(lang.Options{SampleRate: rate})
	defer trial.Close()
	x, _ := e.Start(lang.Options{SampleRate: rate})
	defer x.Close()
	p := x.(*Player)
	go func() { <-began; goes <- struct{}{} }()
	for _, code := range []string{"a set", "slow"} { // tried first, as the sequencer does
		if err := trial.Update(code); err != nil {
			t.Fatal(err)
		}
	}
	p.Update("a set")
	if blk, err := p.Render(3 * rate); err != nil || len(blk.Notes) < 200 {
		t.Fatalf("%d notes in its first three seconds: %v", len(blk.Notes), err)
	}
	p.Update("slow")
	<-began
	p.Restart()
	p.Update("a set")
	goes <- struct{}{}
	if blk, err := p.Render(rate); err != nil || len(blk.Notes) < 90 || blk.Notes[0].Frame != 0 {
		t.Errorf("%d notes in its first second: %v", len(blk.Notes), err)
	}
	if n := p.Taken(); n != 2 {
		t.Errorf("it has taken %d sets", n)
	}
}

// told keeps what it was run with.
type told struct {
	onShelf
	last lang.Run
}

func (t *told) Run(r lang.Run) ([]lang.Mistake, error) { t.last = r; return nil, nil }

// A set is told how long the person's own samples are, each time it is run.
func TestASetIsToldHowLongTheirSamplesAre(t *testing.T) {
	l, long := &told{onShelf: onShelf{s: &shelf{}}}, 2.0
	p := start(t, func() (lang.NotePlayer, io.Closer, error) { return l, nil, nil }, Options{
		Samples: func() []string { return []string{"mine"} },
		Lengths: func([]string) []float64 { return []float64{long} },
	})
	for _, want := range []float64{2, 3} {
		long = want
		if err := p.Update(fmt.Sprint("a set of ", want)); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(l.last.Samples, l.last.Lengths) != fmt.Sprintf("[mine] [%v]", want) {
			t.Errorf("it is told %v of %v, and is to be told %v", l.last.Lengths, l.last.Samples, want)
		}
	}
}

// slowToRead takes a while over each set, and over its first notes.
type slowToRead struct{ onShelf }

func (s *slowToRead) Run(r lang.Run) ([]lang.Mistake, error) {
	time.Sleep(150 * time.Millisecond)
	return s.onShelf.Run(r)
}

func (s *slowToRead) Until(to float64, most int) (lang.Given, error) {
	if s.n == 0 {
		time.Sleep(150 * time.Millisecond)
	}
	return s.onShelf.Until(to, most)
}

// A set that is only long is given as much longer: it is not refused, and plays.
func TestALongSetIsGivenLonger(t *testing.T) {
	open := func() (lang.NotePlayer, io.Closer, error) { return &slowToRead{onShelf{s: &shelf{}}}, nil, nil }
	p := start(t, open, Options{Limit: 100 * time.Millisecond})
	if err := p.Update("a set"); !errors.Is(err, ErrHung) {
		t.Fatalf("a short one that takes long: %v", err)
	}
	if err := p.Update(strings.Repeat("a long set\n", 2000)); err != nil {
		t.Fatal(err)
	}
	heard := 0
	for end := time.Now().Add(5 * time.Second); heard < 20 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		blk, err := p.Render(480)
		if err != nil {
			t.Fatal(err)
		}
		heard += len(blk.Notes)
	}
	if c := p.Counts(); heard < 20 || c.Hung != 1 {
		t.Errorf("%d notes, and it was taken for hung %d times", heard, c.Hung)
	}
}

// Each copy of a language is told where the program's bars are at the moment it is given a set, from the
// set's start: through a change of tempo that is not the time by the tempo, and a copy that is
// started anew could not know it.
func TestASetIsToldTheBeat(t *testing.T) {
	var copies []*stub
	open := func() (lang.NotePlayer, io.Closer, error) {
		s := &stub{until: func(to float64, _ int) (lang.Given, error) { return lang.Given{UpTo: to}, nil }}
		copies = append(copies, s)
		return s, nil, nil
	}
	p := start(t, open, Options{Wait: 5 * time.Second})
	defer p.Close()
	beat, bpm := 40.0, 113.0 // the bars had begun before the set did
	render := func(blocks int) {
		for range blocks {
			p.BeatIs(beat)
			if _, err := p.Render(480); err != nil {
				t.Fatal(err)
			}
			beat += 0.01 * bpm / 60
		}
	}
	p.BeatIs(beat)
	p.SetTempo(bpm)
	give := func(set int, code string) lang.Run {
		t.Helper()
		p.OfSet(set)
		if err := p.Update(code); err != nil {
			t.Fatal(err)
		}
		last := copies[len(copies)-1]
		last.mu.Lock()
		defer last.mu.Unlock()
		return last.runs[len(last.runs)-1]
	}
	is := func(what string, r lang.Run, want float64) {
		t.Helper()
		if math.Abs(r.Beat-want) > 1e-9 {
			t.Errorf("%s: given at %g s it is told of beat %v, want %v", what, r.At, r.Beat, want)
		}
	}
	is("the first", give(1, "one"), 0)
	render(1000) // ten seconds
	bpm = 90
	p.BeatIs(beat)
	p.SetTempo(bpm)
	r := give(1, "one, changed")
	is("changed to 90", r, 10*113.0/60+(r.At-10)*90/60)
	render(200)
	before := len(copies)
	r = give(2, "two")
	if len(copies) == before || r.At <= 12 {
		t.Fatalf("another set has no copy of its own, or not from a time to come: %+v", r)
	}
	is("another set, two seconds on", r, 10*113.0/60+(r.At-10)*90/60)
}
