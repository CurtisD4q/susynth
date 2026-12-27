package live

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// inTurn is a sequencer that plays, as it does in the editor: its ticks
// come by themselves, and its sound is rendered as time goes by.
func inTurn(t *testing.T) (s *Seq, play func(seconds float64) (loud float64), notes func() []string) {
	t.Helper()
	s = New(engine.New(), testCache)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); <-s.stopped; s.Close() })
	if <-s.Ready(); s.Err() != nil {
		t.Fatal(s.Err())
	}
	s.SetChangeOn(OnBar)
	var got []string
	s.feed.mu.Lock()
	s.feed.record = func(_ int64, ns []engine.ChainNote) {
		for _, n := range ns {
			got = append(got, fmt.Sprintf("%s %g", n.Chain, n.Note))
		}
	}
	s.feed.mu.Unlock()
	s.Start(ctx)
	play = func(seconds float64) (loud float64) {
		for left := int(seconds * engine.SampleRate); left > 0; left -= 480 {
			for _, x := range s.Eng.Render(480) {
				loud = max(loud, math.Abs(float64(x)))
			}
		}
		return loud
	}
	return s, play, func() []string {
		s.feed.mu.Lock()
		defer s.feed.mu.Unlock()
		had := got
		got = nil
		return had
	}
}

// until renders until the run id has begun, and gives what was said of it.
func until(t *testing.T, s *Seq, play func(float64) float64, id int, kind string) (said []string) {
	t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(time.Millisecond) {
		play(0.01)
		for _, n := range s.Notes() {
			said = append(said, fmt.Sprintf("%s: line %d: %s", n.Kind, n.Line, n.Text))
			if n.RunID == id && n.Kind == kind {
				return said
			}
		}
	}
	t.Fatalf("run %d never came to %q: %q", id, kind, said)
	return nil
}

const (
	inGlicol = "// bpm 140\nlead: seq 40 41 42 43 >> sawsynth 0.01 0.1 >> mul 0.5\npad: saw 55 >> mul 0.4"
	inTaps   = "tempo 90\nlead: 72 74 76 77\n"
)

func named(notes []string, part string, from, to int) (in, out int) {
	for _, n := range notes {
		var p string
		var pitch float64
		fmt.Sscanf(n, "%s %g", &p, &pitch)
		if p == part && int(pitch) >= from && int(pitch) <= to {
			in++
		} else {
			out++
		}
	}
	return in, out
}

// A set of each of two languages in turn, twenty times: each plays in its
// own language, at its own tempo, with nothing of the one before in it, and
// the engines of the one that stopped are let go.
func TestSetsOfTwoLanguagesInTurn(t *testing.T) {
	s, play, notes := inTurn(t)
	taps, glicol := tapsRunner(), chosen.Runner()
	live := func() uint64 {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	var settled uint64
	until(t, s, play, s.RunIn(chosen.Name, glicol, inGlicol, 0), "ran")
	for turn := 1; turn <= 20; turn++ {
		play(0.7)
		id := s.RunIn("taps", taps, inTaps, 0)
		until(t, s, play, id, "ran")
		notes()
		if in, out := func() (int, int) { play(1.5); return named(notes(), "lead", 72, 77) }(); in == 0 || out > 0 || s.Eng.BPM() != 90 || s.Language() != "taps" {
			t.Fatalf("turn %d: in taps %d of its notes and %d others, at %g, in %s", turn, in, out, s.Eng.BPM(), s.Language())
		}
		for _, tr := range s.Eng.Snapshot().Tracks {
			if tr.Name == "pad" {
				t.Errorf("turn %d: the Glicol set's pad is still a track", turn)
			}
		}
		id = s.RunIn(chosen.Name, glicol, inGlicol, 0)
		until(t, s, play, id, "ran")
		notes()
		if in, out := func() (int, int) { play(1.5); return named(notes(), "lead", 40, 43) }(); in == 0 || out > 0 || s.Eng.BPM() != 140 {
			t.Fatalf("turn %d: in Glicol %d of its notes and %d others, at %g", turn, in, out, s.Eng.BPM())
		}
		if now := live(); turn == 5 {
			settled = now
		} else if turn > 5 && now > settled+settled/10+8<<20 {
			t.Fatalf("turn %d: %d MB are held, and after five turns it was %d", turn, now>>20, settled>>20)
		}
	}
}

// What plays goes on until the new language has taken the set, and for
// ever where it does not take it, or where it is not wanted any more.
func TestWhatPlaysGoesOnUntilTheOtherLanguageIsReady(t *testing.T) {
	s, play, notes := inTurn(t)
	taps := tapsRunner()
	until(t, s, play, s.Run(inGlicol, 0), "ran")
	still := func(what string) {
		t.Helper()
		notes()
		if loud := play(1); loud < 0.05 || s.Language() != chosen.Name || !s.Running() || s.Waiting() {
			t.Errorf("%s: heard at %g, in %s, running %v, waiting %v", what, loud, s.Language(), s.Running(), s.Waiting())
		}
		if in, out := named(notes(), "lead", 40, 43); in == 0 || out > 0 {
			t.Errorf("%s: %d of its notes and %d others", what, in, out)
		}
	}
	// a mistake in the new set
	said := until(t, s, play, s.RunIn("taps", taps, inTaps+"side: 60 what\n", 0), "err")
	if last := said[len(said)-1]; !strings.Contains(last, "line 3") {
		t.Errorf("the mistake is said so: %q", last)
	}
	still("a set that is refused")
	// a set of another language is rendered, and its notes are found, in it
	if got, order, ns, err := CollectIn(taps, engine.New(), testCache, inTaps, 2); err != nil || len(ns) != 1 || len(got) < 2 || got[0].Note != 72 || strings.Join(order, " ") != "lead" {
		t.Errorf("its notes: %v %v %v %v", got, order, ns, err)
	}
	loud := 0.0
	if _, err := RenderIn(taps, engine.New(), testCache, inTaps, 1,
		func(b []float32) error {
			for _, x := range b {
				loud = max(loud, math.Abs(float64(x)))
			}
			return nil
		}); err != nil || loud < 0.01 {
		t.Errorf("rendered it is heard at %g (%v)", loud, err)
	}
	// a run in the language there is, before the other has started
	s.RunIn("taps", taps, inTaps, 0)
	if !s.Waiting() || !strings.HasPrefix(s.Status(), "starting ") {
		t.Errorf("while it starts it says %q, waiting %v", s.Status(), s.Waiting())
	}
	until(t, s, play, s.Run(inGlicol, 0), "ran")
	for range 50 {
		time.Sleep(10 * time.Millisecond)
	}
	still("a set that was not waited for")
	// the last of several is the one that plays
	s.RunIn("taps", taps, "tempo 90\nlead: 60 61\n", 0)
	s.RunIn("taps", taps, "tempo 90\nlead: 62 63\n", 0)
	until(t, s, play, s.RunIn("taps", taps, inTaps, 0), "ran")
	notes()
	play(1.5)
	if in, out := named(notes(), "lead", 72, 77); in == 0 || out > 0 {
		t.Errorf("of three sets the last plays: %d of its notes and %d others", in, out)
	}
	// a stop, before the other has started: nothing plays after it
	s.RunIn(chosen.Name, chosen.Runner(), inGlicol, 0)
	s.Stop(true)
	for range 100 {
		time.Sleep(10 * time.Millisecond)
	}
	play(2)
	notes()
	if loud := play(1); loud > 0.001 || s.Running() || s.Waiting() || len(notes()) > 0 {
		t.Errorf("after a stop: heard at %g, running %v, waiting %v", loud, s.Running(), s.Waiting())
	}
}

// Nothing of the old set sounds in the new: after a set that rings on, with
// an echo and a bus, a set of rests in the other language is silent.
func TestTheOldLanguagesSetIsNotHeardInTheNew(t *testing.T) {
	s, play, _ := inTurn(t)
	const rings = "// bpm 140\n// lead through echo 0.375 feedback 0.8\nlead: seq 40 41 42 43 >> sawsynth 0.01 0.9 >> mul 0.5\npad: saw 55 >> mul 0.4 >> plate 0.9"
	until(t, s, play, s.Run(rings, 0), "ran")
	if loud := play(2); loud < 0.1 {
		t.Fatalf("it is heard at %g", loud)
	}
	until(t, s, play, s.RunIn("taps", tapsRunner(), "tempo 90\nlead: _ _\n", 0), "ran")
	play(0.05) // what the limiter held of it
	if loud := play(3); loud > 1e-4 {
		t.Errorf("a set of rests is heard at %g", loud)
	}
}

// For Glicol the tempo is what it was: its sets say it in a comment, and
// its reader names none of its own.
func TestGlicolsTempoIsItsCommentAlone(t *testing.T) {
	r := chosen.Reader()
	for _, st := range Starters(r) {
		if got := r.Read(st.Example).Tempo; got != 0 && got != mainLanguage().songOf(st.Example).Tempo {
			t.Errorf("%s: its reader says %g", st.Name, got)
		}
	}
	if got := r.Read("// bpm 90\n##setBPM(77)#\nx: sin 440").Tempo; got != 0 && got != 90 {
		t.Errorf("its reader says %g", got)
	}
	var _ lang.Reader = r
}
