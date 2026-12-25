package live

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// tapsRunner is the kit's test language as a sequencer runs one. Nothing
// in a set of it is made ready: it plays as it is written.
func tapsRunner() runner.Runner {
	return runner.Conducted(runner.Conduct{Reader: langtest.Taps.Reader, Conductor: plainRoad{}, Engine: langtest.Taps.Engine,
		Refused: func(err error) (line, col int, text string, ok bool) {
			if err == nil {
				return 0, 0, "", false
			}
			n, _ := fmt.Sscanf(err.Error(), "line %d:", &line)
			_, text, _ = strings.Cut(err.Error(), ": ")
			return line, 0, text, n == 1
		}})
}

type plainRoad struct{}

func (plainRoad) VersionOf(string) string                        { return "1" }
func (plainRoad) OwnSound() string                               { return "tap" }
func (plainRoad) Explain(_ string, _, _ int, said string) string { return said }
func (plainRoad) Failed(_, said string) string                   { return said }
func (plainRoad) Ready(a lang.Asked, _ []lang.Tried) lang.Ready {
	return lang.Ready{Readied: lang.Readied{Made: true, Code: a.Code, Section: a.Section, At: a.At, Key: a.Key}, Played: a.Code}
}
func (plainRoad) Rescore(set, section string, key int, _, at float64, _ lang.Readied, _ float64) lang.Readied {
	return lang.Readied{Made: true, Code: set, Section: section, At: at, Key: key}
}
func (plainRoad) Fresh(_, _ lang.Readied) bool                    { return false }
func (plainRoad) Begun(p lang.Readied, beat float64) lang.Readied { p.At = beat; return p }
func (plainRoad) Steps(lang.Readied, float64) []lang.PartSteps    { return nil }
func (plainRoad) Variant(set string, _ lang.Readied, _ int, _ float64, _ []string, _ int) string {
	return set
}
func (plainRoad) WithOld(code, _ string, _ float64) string { return code }
func (plainRoad) OldNames(heard []string) []string         { return heard }
func (plainRoad) OldPart(string) (string, bool)            { return "", false }
func (plainRoad) Split(code string, engines int, _ []string, _ []int) ([]string, []string, []int) {
	return append([]string{code}, make([]string, engines-1)...), nil, nil
}
func (plainRoad) Samples(string) []lang.SampleUse                 { return nil }
func (plainRoad) RenameSamples(code string, _, _ []string) string { return code }
func (plainRoad) Sings(string, string) []string                   { return nil }
func (plainRoad) Pitches(string, string) []int                    { return nil }
func (plainRoad) Expands(string) bool                             { return false }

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
