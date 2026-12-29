package modhost

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
	"github.com/CurtisD4q/susynth/kit/modwire"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// player is a module's reader asked as what plays: a lang.NotePlayer.
type player struct {
	modwire.Asked
	r *Reader
}

func (p player) Close() error { return p.r.Close() }

// The kit's example of a language that gives notes ahead of time gives the
// same notes in the sandbox however it is asked for them.
func TestNotesAheadAreTheSameInTheSandbox(t *testing.T) {
	m := module(t, "rounds", ".rounds")
	cache := t.TempDir()
	songs := langtest.Rounds[1:3] // the rest are played in Go, in the kit
	if testing.Short() {
		songs = songs[1:]
	}
	// the names of the effects go with every question, and are most of what
	// one of these costs: 0.6 ms with them, and 0.2 without
	was := songmodel.EffectNames
	songmodel.EffectNames = nil
	defer func() { songmodel.EffectNames = was }()
	langtest.CheckNotes(t, func() (lang.Reader, error) {
		r, err := Open(context.Background(), m, Options{CacheDir: cache, Checked: true})
		if err != nil {
			return nil, err
		}
		return player{modwire.Asked{Ask: r.ask}, r}, nil
	}, songs...)
}

// asked is what one question gets, as it crosses.
func asked(t *testing.T, p player, q modwire.Question) (string, error) {
	t.Helper()
	a, err := p.Ask(q)
	b, jerr := json.Marshal(a)
	if jerr != nil {
		t.Fatal(jerr)
	}
	return string(b), err
}

func until(to float64, most int) modwire.Question {
	return modwire.Question{Ask: modwire.AskUntil, Play: &modwire.Play{To: to, Most: most}}
}

// What crosses when all is well, when there are too many notes, and when
// something is told of a time that is past.
func TestNotesAsTheyCross(t *testing.T) {
	r := open(t, module(t, "rounds", ".rounds"), Options{})
	p := player{modwire.Asked{Ask: r.ask}, r}
	run := func(code string) {
		t.Helper()
		if m, err := p.Run(lang.Run{Code: code}); err != nil || len(m) > 0 {
			t.Fatalf("%+v (%v)", m, err)
		}
	}
	if _, err := asked(t, p, until(1, 0)); err == nil || err.Error() != "no set has been run" {
		t.Errorf("before a set: %v", err)
	}
	run("tempo 120\nlead:\n play 60 for 1 level 0.8\n rest 1\nback:\n hear go\n play it")
	for _, c := range []struct {
		q    modwire.Question
		want string
	}{
		{until(0.25, 100), `{"given":{"events":[{"at":0,"kind":"tempo","tempo":120},{"at":0,"kind":"note","part":"lead","line":3,"voice":"bell","pitch":60,"level":0.8,"length":0.5}],"up_to":0.25}}`},
		{until(0.25, 100), `{"given":{"up_to":0.25}}`}, // asked again: there is no more
		{until(1.25, 1), `{"given":{"events":[{"at":0.5,"kind":"note","part":"lead","line":3,"voice":"bell","pitch":60,"level":0.8,"length":0.5}],"up_to":0.5}}`}, // one at most: it stops short, at 0.5 s and not 1.25
		{until(1.25, 1), `{"given":{"events":[{"at":1,"kind":"note","part":"lead","line":3,"voice":"bell","pitch":60,"level":0.8,"length":0.5}],"up_to":1}}`},
		{until(1.25, 1), `{"given":{"up_to":1.25}}`},
		{modwire.Question{Ask: modwire.AskCame, Play: &modwire.Play{Came: &lang.Came{At: 0.7, Kind: lang.CameCue, Name: "go", Values: []lang.Value{{Number: 72}}}}}, `{}`},
		{until(1.5, 100), `{"given":{"events":[{"at":1.25,"kind":"note","part":"back","line":7,"voice":"bell","pitch":72}],"up_to":1.5}}`}, // it came at 0.7, and 1.25 had been asked for
		{modwire.Question{Ask: modwire.AskStop, Play: &modwire.Play{At: 2}}, `{}`},
		{until(4, 100), `{"given":{"events":[{"at":1.5,"kind":"note","part":"lead","line":3,"voice":"bell","pitch":60,"level":0.8,"length":0.5}],"up_to":4}}`},
	} {
		if got, err := asked(t, p, c.q); err != nil || got != c.want {
			t.Errorf("%s to %v:\n%s (%v)\nwant\n%s", c.q.Ask, c.q.Play.To, got, err, c.want)
		}
	}
}

// A language that hangs as it plays is stopped at the time it has to
// answer in. What is asked next is asked of it started again, which has no
// set: it says so, and is not taken for one that is silent.
func TestALanguageThatHangsAsItPlays(t *testing.T) {
	for _, how := range []string{"hang", "fail"} {
		r := open(t, module(t, "bad", ".bad"), Options{Answer: time.Second})
		p := player{modwire.Asked{Ask: r.ask}, r}
		if _, err := p.Run(lang.Run{Code: how}); err != nil {
			t.Fatal(err)
		}
		if g, err := p.Until(3, 0); err != nil || len(g.Events) != 3 {
			t.Fatalf("%s: %+v (%v)", how, g, err)
		}
		start := time.Now()
		_, err := p.Until(3.25, 0)
		if how == "fail" { // its own error: it is as it was, and still has its set
			if err == nil || err.Error() != "the reader stopped: as asked" || r.Stopped() != nil {
				t.Errorf("fails: %v, stopped: %v", err, r.Stopped())
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "it stopped (no answer in 1s)") || r.Stopped() == nil || time.Since(start) > 10*time.Second {
			t.Errorf("hangs: %v after %v, stopped: %v", err, time.Since(start), r.Stopped())
		}
		if _, err := p.Until(3.5, 0); err == nil || err.Error() != "no set has been run" {
			t.Errorf("asked again: %v", err)
		}
	}
}

// A reader that is closed as it hangs is closed at once: who closes it does not wait
// for the time that the question had, and the question ends too.
func TestClosingAReaderThatHangs(t *testing.T) {
	r := open(t, module(t, "bad", ".bad"), Options{Answer: time.Minute})
	p := player{modwire.Asked{Ask: r.ask}, r}
	if _, err := p.Run(lang.Run{Code: "hang"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Until(3, 0); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { _, err := p.Until(3.25, 0); ended <- err }()
	time.Sleep(200 * time.Millisecond) // it is at it
	start := time.Now()
	r.Close()
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("closing it took %v", took)
	}
	if err := <-ended; err == nil {
		t.Error("the question was answered")
	}
	if _, err := p.Until(3.5, 0); err == nil {
		t.Error("closed, it answers")
	}
}
