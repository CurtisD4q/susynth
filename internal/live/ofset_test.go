package live

import (
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// The set each run is of reaches what plays it, and what tries it: another set,
// and one that is only checked, has a copy of the language to itself.
func TestAnotherSetHasAnotherCopy(t *testing.T) {
	var opened atomic.Int32
	open := func() (lang.NotePlayer, io.Closer, error) {
		opened.Add(1)
		return rounds.New(), nil, nil
	}
	s := NewIn(ahead.Runner(rounds.New(), open, ahead.Options{}), engine.New(), testCache)
	defer s.Close()
	if <-s.Ready(); s.Err() != nil {
		t.Fatal(s.Err())
	}
	const code = "tempo 120\n\nlead:\n  play 60 for 4\n  rest 0.25\n"
	more := func(what string, do func(), want int32) {
		t.Helper()
		was := opened.Load()
		do()
		for n := 0; n < 40 || n < 1000 && opened.Load()-was < want; n++ { // what is heard opens its own beside
			s.tick()
			s.Eng.Render(480)
			time.Sleep(time.Millisecond)
		}
		if got := opened.Load() - was; got != want {
			t.Errorf("%s: %d copies were opened, want %d", what, got, want)
		}
		for _, n := range s.Notes() {
			if n.Kind == "err" {
				t.Errorf("%s: %s", what, n.Text)
			}
		}
	}
	run := func(code string) func() {
		return func() {
			s.Run(code, 0)
		}
	}
	s.OfSet(1)
	more("the first set", run(code), 1) // what is heard starts afresh, as from any stop
	more("changed", run(code+"\n"), 0)
	s.OfSet(2)
	more("another, with the same text", run(code+"\n"), 2)
	more("changed", run(code+"\n\n"), 0)
	more("one that is checked", func() { s.Check(code) }, 1)
	more("the set, changed again", run(code), 1) // what tries it has had another since
}

// The set that Events runs halfway through is another than the one it began with.
func TestTheSetsOfEvents(t *testing.T) {
	var opened atomic.Int32
	open := func() (lang.NotePlayer, io.Closer, error) {
		opened.Add(1)
		return rounds.New(), nil, nil
	}
	const code = "tempo 120\n\nlead:\n  play 60 for 0.25\n  rest 0.5\n"
	count := func(then string) int32 {
		opened.Store(0)
		out, err := EventsIn(ahead.Runner(rounds.New(), open, ahead.Options{}), engine.New(), testCache, code, 2, then)
		if err != nil || !strings.Contains(strings.Join(out, "\n"), "note lead 60") {
			t.Fatal(err, out)
		}
		return opened.Load()
	}
	if one, two := count(""), count(code+"\nmore:\n  play 40\n  rest 1\n"); two < one+2 {
		t.Errorf("%d copies are opened for one set, and %d for two", one, two)
	}
}
