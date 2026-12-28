package ahead

import (
	"fmt"
	"io"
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
		if said := fmt.Sprint(p.Counts()); said != "{0 0 0 0 false}" {
			t.Errorf("tried %v: %s", tried, said)
		}
	}
}
