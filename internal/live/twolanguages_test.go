package live

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/tapstest"
)

// tapsRunner is the kit's test language as a sequencer runs one.
func tapsRunner() runner.Runner { return tapstest.Runner() }

// Two sequencers beside each other each have a language of their own:
// what one's set says, and its mistakes, are not read in the other's.
func TestTwoSequencersEachInALanguageOfItsOwn(t *testing.T) {
	one, other := New(engine.New(), testCache), NewIn(tapsRunner(), engine.New(), testCache)
	defer one.Close()
	defer other.Close()
	for _, s := range []*Seq{one, other} {
		if <-s.Ready(); s.Err() != nil {
			t.Fatal(s.Err())
		}
		s.SetChangeOn(OnBar)
	}
	notes := func(s *Seq) *[]string {
		var got []string
		s.feed.mu.Lock()
		s.feed.record = func(at int64, ns []engine.ChainNote) {
			for _, n := range ns {
				got = append(got, fmt.Sprintf("%s %g at %.2f", n.Chain, n.Note, float64(at+int64(n.Frame))/engine.SampleRate))
			}
		}
		s.feed.mu.Unlock()
		return &got
	}
	heard, tapped := notes(one), notes(other)
	const glicol = "// bpm 120\nbass: seq 40 _ >> sawsynth 0.01 0.1\nlead: sin 440 >> mul 0.3"
	const taps = "# bpm 60\nlead: 72 _ 74 _\n"
	one.Run(glicol, 0)
	other.Run(taps, 0)
	var loud float64
	for range 8 { // half a second of each in turn
		for _, x := range play(one, 0.5) {
			loud = max(loud, math.Abs(float64(x)))
		}
		play(other, 0.5)
	}
	if one.Eng.BPM() != 120 || other.Eng.BPM() != 60 {
		t.Errorf("they play at %g and %g", one.Eng.BPM(), other.Eng.BPM())
	}
	if loud < 0.1 {
		t.Errorf("the Glicol set is heard at %g", loud)
	}
	if !slices.ContainsFunc(*heard, func(n string) bool { return strings.HasPrefix(n, "bass 40") }) || slices.ContainsFunc(*heard, func(n string) bool { return strings.HasPrefix(n, "lead") }) {
		t.Errorf("the Glicol set's notes: %v", *heard)
	}
	if got := strings.Join(*tapped, ", "); got != "lead 72 at 0.00, lead 74 at 2.00" {
		t.Errorf("the other set's notes: %s", got)
	}
	for what, s := range map[string]*Seq{"Glicol's": one, "the other's": other} {
		for _, n := range s.Notes() {
			if n.Kind == "err" || n.Warn {
				t.Errorf("%s says: line %d: %s", what, n.Line, n.Text)
			}
		}
	}
	// each other's set is refused, in the words of the one that is asked
	said := func(s *Seq, code string) string {
		for _, n := range s.Check(code) {
			if n.Kind == "err" {
				return fmt.Sprintf("line %d: %s", n.Line, n.Text)
			}
		}
		return ""
	}
	if got := said(one, taps); !strings.Contains(got, "Glicol expected") {
		t.Errorf("Glicol's says of the other's set: %q", got)
	}
	if got := said(other, glicol); got == "" || strings.Contains(got, "Glicol expected") {
		t.Errorf("the other's says of the Glicol set: %q", got)
	}
	if got := said(one, glicol) + said(other, taps); got != "" {
		t.Errorf("each says of its own set: %q", got)
	}
}
