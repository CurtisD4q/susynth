package live

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const endless = "##return (function(){ for(;;){} })()#\no: seq 72 >> sawsynth 0.01 0.1\n"

// JavaScript that does not end holds up nobody: the run comes back, what plays plays on, the next set is run
// at once, with JavaScript of its own or without, and what was endless never takes effect.
func TestEndlessJavaScriptHoldsUpNobody(t *testing.T) {
	s, play, notes := inTurn(t)
	s.SetPatience(50 * time.Millisecond)
	until(t, s, play, s.Run("o: seq ##59# >> sawsynth 0.01 0.1\n", 1), "ran") // what runs JavaScript is there from here on
	until(t, s, play, s.Run("o: seq 60 >> sawsynth 0.01 0.1\n", 1), "ran")
	play(2.5)
	quick := func(what string, do func()) {
		t.Helper()
		began := time.Now()
		most := 3 * time.Second
		if raceOn {
			most = 8 * time.Second // JavaScript is stopped after 10
		}
		if do(); time.Since(began) > most {
			t.Errorf("%s takes %v", what, time.Since(began))
		}
	}
	quick("the run", func() { s.Run(endless, 1) })
	notes()
	play(2)
	if got := notes(); len(got) == 0 || slices.ContainsFunc(got, func(n string) bool { return !strings.HasSuffix(n, " 60") }) {
		t.Errorf("what played does not play on: %q", got)
	}
	for _, next := range []struct{ code, note string }{
		{"o: seq ##60 + 4# >> sawsynth 0.01 0.1\n", " 64"},
		{"o: seq 67 >> sawsynth 0.01 0.1\n", " 67"},
	} {
		quick("the next set", func() { until(t, s, play, s.Run(next.code, 1), "ran") })
		play(2.5)
		notes()
		play(2)
		if got := notes(); len(got) == 0 || slices.ContainsFunc(got, func(n string) bool { return !strings.HasSuffix(n, next.note) }) {
			t.Errorf("the set after plays %q, want %q", got, next.note)
		}
		quick("the run", func() { s.Run(endless, 1) })
	}
	quick("a stop", func() { s.Stop(true) })
	quick("another run", func() { s.Run(endless, 1) })
	quick("the end", s.Close)
	if s.Running() {
		t.Error("it plays")
	}
}

// A set whose JavaScript had to be stopped is not run again for each look at it.
func TestEndlessJavaScriptIsWaitedForOnce(t *testing.T) {
	s, _, _ := inTurn(t)
	began := time.Now()
	first := s.Check(endless)
	once := time.Since(began)
	if again := s.Check(endless); time.Since(began)-once > 3*time.Second || len(first) == 0 || len(again) != len(first) || again[0] != first[0] {
		t.Errorf("first %v and %v, then %v and %v", once, first, time.Since(began)-once, again)
	}
	if !strings.Contains(first[0].Text, "is not run") {
		t.Errorf("it says %q", first[0].Text)
	}
}

// Where the set's JavaScript keeps a run waiting, that is said for the message row, and nothing is where it does not.
func TestAWaitForJavaScriptIsSaid(t *testing.T) {
	s, play, _ := inTurn(t)
	until(t, s, play, s.Run("o: seq ##59# >> sawsynth 0.01 0.1\n", 1), "ran")
	said := func() (got []string) {
		for _, n := range s.Notes() {
			if n.Kind == "info" {
				got = append(got, n.Text)
			}
		}
		return got
	}
	s.SetPatience(time.Minute)
	s.Run("o: seq ##60# >> sawsynth 0.01 0.1\n", 1)
	if got := said(); len(got) != 0 {
		t.Errorf("it says %q", got)
	}
	s.SetPatience(50 * time.Millisecond)
	s.Run("// of its own: one that was stopped is remembered\n"+endless, 1)
	if got := said(); len(got) != 1 || !strings.Contains(got[0], "JavaScript is at work") {
		t.Errorf("it says %q", got)
	}
}
