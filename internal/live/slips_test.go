package live

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// susynth's own lines in a set of a language that gives notes: each that does nothing, or
// less than it says, is told of at its line, though the language knows nothing of them; one
// that is right, or only words, is left alone.
func TestTheSlipsInALanguageOfNotes(t *testing.T) {
	const parts = "\n# section verse 4 bars: all\n# bus hall reverb\nlead:\n  play 60\n  rest 1\nlow:\n  play 40\n  rest 1\n"
	for line, want := range map[string]string{
		"# bmp 100":                        "did you mean # bpm 100?",
		"# Bpm 100":                        "did you mean # bpm 100?",
		"# bpm 5000":                       "a tempo is from 20 to 999",
		"# secton b 4 bars: all":           "did you mean # section b 4 bars: all?",
		"# section b 4: all":               "write # section verse 8 bars: all",
		"# section b 4 bars: nobody":       "section b: the code has no round called nobody",
		"# lead lvel 0.2":                  "did you mean # lead level 0.2?",
		"# verse lvel -3 dB":               "did you mean # verse level -3 dB?",
		"# bass level 0.2":                 "the code has no round called bass",
		"# bass gain -3 dB":                "no round called bass",
		"# bass through reverb":            "the code has no round called bass",
		"# lead ducks under kick":          "the code has no round called kick",
		"# lead sends 0.5 to nowhere":      "no bus is called that",
		"# lead sends to hall":             "write # lead sends 0.3 to BUS",
		"# bus room boing":                 "there is no effect called boing",
		"# move 4 filter bass 200":         "the code has no round called bass",
		"# lead through reverb rom 0.8":    "did you mean room?",
		"# swing 60":                       "does nothing here",
		"# lead swing 60":                  "does nothing here",
		"# humanise 10":                    "does nothing here",
		"# lead vel 100 50":                "does nothing here",
		"# lead len 1 2":                   "does nothing here",
		"# lead slide 0.1":                 "does nothing here",
		"# lead follows roots":             "does nothing here",
		"# chords Am F":                    "does nothing here",
		"# pattern riff: 60 _ 63 _":        "does nothing here",
		"# verse key +3":                   "does nothing here",
		"# record \\riff 4 beats from low": "does nothing here",
		"# lead vel 0.5":                   "is not read: such a line does nothing in a language",
		"# lead follows bass":              "is not read: such a line does nothing in a language",
		"# lead follows the bass here":     "",
		"# lead slide down slowly":         "",
		"tempo 90 # its own":               "", // no line of susynth's
		"# bpm 120":                        "",
		"# time 3/4":                       "",
		"# verse tempo 90":                 "does nothing here: a section has the tempo of the set",
		"# verse level -3 dB":              "",
		"# lead level 0.5":                 "",
		"# hall level 0.5":                 "",
		"# lead sends 0.5 to hall":         "",
		"# lead ducks under low":           "",
		"# lead plays tone bell":           "",
		"# swing it gently":                "",
		"# set the mood":                   "",
		"# lead is loud":                   "",
		"# a section of its own":           "",
		"# sung by a choir, 8 bars long":   "",
		"# bass goes here":                 "",
	} {
		got := Doubts(rounds.New(), line+parts)
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("%s: said of it: %+v", line, got)
		case want != "" && (len(got) != 1 || got[0].Line != 1 || !got[0].Warning || !strings.Contains(got[0].Text, want)):
			t.Errorf("%s: %+v, want %q", line, got, want)
		}
	}
	if got := Doubts(rounds.New(), "# bpm 90\ntempo 60\nlead:\n  play 60\n"); len(got) != 1 || got[0].Line != 1 || !strings.Contains(got[0].Text, "# bpm 90 does nothing here: the code itself is at 60") {
		t.Errorf("two tempos: %+v", got)
	}
}

// Glicol counts in bars of four beats, and in 3/4 is given a tempo that makes one as long as
// three. A language of notes is given the tempo that is written, whatever a bar is.
func TestALanguageOfNotesHasTheTempoThatIsWritten(t *testing.T) {
	f := newFeed(language{ahead.Runner(rounds.New(), openRounds, ahead.Options{}), "rounds"}, 120)
	if f.setBPM(120, 3); f.bpm != 120 {
		t.Errorf("in 3/4 at 120 it is given %g", f.bpm)
	}
	r := &restart{bpm: 90, bar: 3}
	if f.restartOn(r); r.bpm*4/r.bar != 90 {
		t.Errorf("a section at 90 in 3/4 is given %g", r.bpm*4/r.bar)
	}
	g := newFeed(main, 120)
	if g.setBPM(120, 3); g.bpm != 160 {
		t.Errorf("Glicol in 3/4 at 120 is given %g", g.bpm)
	}
}

// The first note of each pitch is heard as it is played live: the tone that a language of
// notes has, with no voices of its own, is made ready as the set is run.
func TestTheToneIsReadyBeforeItsNotes(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	eng := engine.New()
	s := NewIn(ahead.Runner(rounds.New(), openRounds, ahead.Options{}), eng, testCache)
	defer s.Close()
	<-s.ready
	s.Run("tempo 60\nlead:\n  play 23\n  rest 8\n", 0)
	z, err := synth.ToneSFZ(ownTone)
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); !eng.Snapshot().Playing; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the set does not begin")
		}
	}
	for _, key := range []float64{19, 101} { // which the set may come to
		if !synth.SampleLoaded(z.PlayWord(key, 0.8, 0, "")[0].Word) {
			t.Errorf("the tone at %g is not ready as the set is run", key)
		}
	}
}

// A language that fails in the last hundredth of a second of a render ends it with an error
// too: no file is left that lacks its end.
func TestARenderThatFailsAtItsVeryEnd(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	open := func() (lang.NotePlayer, io.Closer, error) { return &shortOf{Player: rounds.New(), at: 0.995}, nil, nil }
	_, err := RenderIn(ahead.Runner(rounds.New(), open, ahead.Options{}), engine.New(), testCache, roundsSong, 1-float64(engine.Latency())/engine.SampleRate, func([]float32) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "it is gone, ") {
		t.Errorf("it ends with %v", err)
	}
}

// shortOf is rounds, which gives what plays up to a time, and fails when it is asked for more.
type shortOf struct {
	*rounds.Player
	at   float64
	gave bool
}

func (s *shortOf) Until(to float64, most int) (lang.Given, error) {
	if to > s.at && s.gave {
		return lang.Given{}, errors.New("it is gone")
	}
	g, err := s.Player.Until(min(to, s.at), most)
	s.gave = g.UpTo >= s.at
	return g, err
}

// first is rounds that names the first of its mistakes alone as a set is run.
type first struct{ *rounds.Player }

func (f first) Run(r lang.Run) ([]lang.Mistake, error) {
	ms, err := f.Player.Run(r)
	return ms[:min(1, len(ms))], err
}

// A set that is refused for one thing, with more wrong in it, is said to have more.
func TestARefusalSaysThatThereIsMore(t *testing.T) {
	if _, err := modtest.Glicol.Source(); err != nil {
		t.Skip(err)
	}
	s := NewIn(ahead.Runner(rounds.New(), func() (lang.NotePlayer, io.Closer, error) { return first{rounds.New()}, nil, nil }, ahead.Options{}), engine.New(), testCache)
	defer s.Close()
	if ns := s.Check("lead:\n  play sixty\n  nothing such\n"); len(ns) != 1 || ns[0].Line != 2 || !strings.HasSuffix(ns[0].Text, " (and 1 more)") {
		t.Errorf("two mistakes: %+v", ns)
	}
	if ns := s.Check("lead:\n  play sixty\n"); len(ns) != 1 || strings.Contains(ns[0].Text, "more") {
		t.Errorf("one: %+v", ns)
	}
}
