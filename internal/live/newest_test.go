package live

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// slowly is rounds, whose sets are taken in when the gate is open; taken are those it was given.
type slowly struct {
	*rounds.Player
	g *gate
}

type gate struct {
	mu    sync.Mutex
	shut  chan struct{} // nil: open
	taken []string
}

func (g *gate) close() (open func()) {
	c := make(chan struct{})
	g.mu.Lock()
	g.shut = c
	g.mu.Unlock()
	return sync.OnceFunc(func() {
		g.mu.Lock()
		g.shut = nil
		g.mu.Unlock()
		close(c)
	})
}

func (g *gate) had(code string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.ContainsFunc(g.taken, func(c string) bool { return strings.TrimSpace(c) == strings.TrimSpace(code) })
}

func (p slowly) Run(r lang.Run) ([]lang.Mistake, error) {
	p.g.mu.Lock()
	p.g.taken = append(p.g.taken, r.Code)
	shut := p.g.shut
	p.g.mu.Unlock()
	if shut != nil {
		<-shut
	}
	return p.Player.Run(r)
}

// slowSeq plays sets of such a language, as the editor has it do.
func slowSeq(t *testing.T) (s *Seq, g *gate, heard func(seconds float64) []string) {
	t.Helper()
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	g = &gate{}
	open := func() (lang.NotePlayer, io.Closer, error) { return slowly{rounds.New(), g}, nil, nil }
	s = NewIn(ahead.Runner(rounds.New(), open, ahead.Options{Limit: time.Minute}), engine.New(), testCache)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); <-s.stopped; s.Close() })
	if <-s.Ready(); s.Err() != nil {
		t.Fatal(s.Err())
	}
	s.SetPatience(80 * time.Millisecond)
	var mu sync.Mutex
	var got []string
	s.feed.mu.Lock()
	s.feed.record = func(_ int64, ns []engine.ChainNote) {
		mu.Lock()
		defer mu.Unlock()
		for _, n := range ns {
			got = append(got, fmt.Sprint(n.Note))
		}
	}
	s.feed.mu.Unlock()
	s.Start(ctx)
	return s, g, func(seconds float64) []string {
		for range int(seconds * 100) {
			s.Eng.Render(480)
			time.Sleep(time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		had := slices.Compact(slices.Clone(got))
		got = nil
		return had
	}
}

func note(n int) string {
	return fmt.Sprintf("tempo 120\n\nlead:\n  play %d for 0.1\n  rest 0.25\n", n)
}

// soon has do done, which nothing is to hold up.
func soon(t *testing.T, what string, open func(), do func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { do(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		open()
		<-done
		t.Fatalf("%s waits for a set that is being taken in", what)
	}
}

func eventually(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(time.Minute); !is(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("it never comes to this: %s", what)
		}
	}
}

// A number turned faster than its sets are taken in: nobody who asks for a run waits, what plays plays on,
// those between are passed over, the last is heard, and what is said is of that one.
func TestOfManyRunsTheNewestIsHeard(t *testing.T) {
	s, g, heard := slowSeq(t)
	play := func(sec float64) float64 { heard(sec); return 0 }
	until(t, s, play, s.Run(note(60), 0), "ran")
	heard(1)
	open := g.close()
	defer open()
	soon(t, "a run", open, func() { s.Run(note(61), 0) })
	eventually(t, "the second is at work", func() bool { return g.had(note(61)) })
	last := 0
	soon(t, "one of many runs", open, func() {
		for n := 62; n < 80; n++ {
			s.Run(note(n), 0)
		}
		s.Run("tempo 120\n\nlead:\n  what is this\n", 0)
		last = s.Run(note(80), 0)
	})
	if got := heard(1); !slices.Equal(got, []string{"60"}) {
		t.Errorf("while they wait %q plays, want 60", got)
	}
	open()
	var said []Note
	eventually(t, "the last run has begun", func() bool {
		said = append(said, s.Notes()...)
		return slices.ContainsFunc(said, func(n Note) bool { return n.Kind == "ran" && n.RunID == last })
	})
	for _, n := range said {
		if n.Kind == "err" || n.Kind == "ran" && n.RunID != last {
			t.Errorf("of a run that was overtaken it says %+v", n)
		}
	}
	for n := 62; n < 80; n++ {
		if g.had(note(n)) {
			t.Errorf("the set with %d was taken in, and nobody waits for it", n)
		}
	}
	heard(3)
	if got := heard(1); !slices.Equal(got, []string{"80"}) {
		t.Errorf("in the end %q plays, want 80", got)
	}
}

// Stopped while a set is being taken in, it stays stopped, and the next run plays.
func TestAStopEndsARunThatIsAtWork(t *testing.T) {
	s, g, heard := slowSeq(t)
	play := func(sec float64) float64 { heard(sec); return 0 }
	until(t, s, play, s.Run(note(60), 0), "ran")
	open := g.close()
	defer open()
	soon(t, "a run", open, func() { s.Run(note(61), 0) })
	eventually(t, "it is at work", func() bool { return g.had(note(61)) })
	soon(t, "a stop", open, func() { s.Run(note(62), 0); s.Stop(true) })
	open()
	eventually(t, "nothing is at work", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return !s.working })
	heard(0.1)
	if got := heard(1); s.Running() || len(got) > 0 || g.had(note(62)) {
		t.Errorf("stopped, it plays %q", got)
	}
	until(t, s, play, s.Run(note(63), 0), "ran")
	heard(1)
	if got := heard(1); !slices.Equal(got, []string{"63"}) {
		t.Errorf("run again it plays %q, want 63", got)
	}
}

// A language of notes has one set at a time: another is not mixed into it, and what plays goes on.
func TestALanguageOfNotesIsNotMixed(t *testing.T) {
	s, _, heard := slowSeq(t)
	play := func(sec float64) float64 { heard(sec); return 0 }
	until(t, s, play, s.Run(note(60), 0), "ran")
	if _, err := s.MixIn(note(72)); err == nil || !strings.Contains(err.Error(), "can't be mixed in yet") || s.Mixes() {
		t.Errorf("mixed in, it says %v", err)
	}
	heard(2)
	if got := heard(1); !slices.Equal(got, []string{"60"}) {
		t.Errorf("then %q plays, want 60", got)
	}
}
