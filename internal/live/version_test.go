package live

import (
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// envOnBothSides is how the Glicols tell apart: a sound scaled by an
// envelope is on both sides in 0.13.4, and on the left alone in 0.13.5.
const envSet = "o: sin 440 >> mul ~e\n~e: imp 4 >> envperc 0.01 0.2\n"

func sides(out []float32) (l, r float64) {
	for i := 0; i+1 < len(out); i += 2 {
		l, r = max(l, peak(out[i:i+1])), max(r, peak(out[i+1:i+2]))
	}
	return
}

func TestASetChoosesItsGlicol(t *testing.T) {
	out, notes, _ := render(t, envSet, 1)
	if l, r := sides(out); l < 0.2 || r < 0.2 {
		t.Errorf("0.13.4: left %v right %v\n%s", l, r, kinds(notes))
	}
	out, notes, _ = render(t, "// glicol: 0.13.5\n"+envSet, 1)
	if l, r := sides(out); l < 0.2 || r != 0 {
		t.Errorf("0.13.5: left %v right %v\n%s", l, r, kinds(notes))
	}
	// a Glicol that is not carried is said, and the default plays
	out, notes, _ = render(t, "// glicol: 0.14.0\n"+envSet, 1)
	if l, r := sides(out); l < 0.2 || r < 0.2 || len(notes) != 2 || !notes[0].Warn || notes[0].Line != 1 || !strings.Contains(notes[0].Text, "// glicol: 0.14.0: this program carries Glicol 0.13.4 and 0.13.5") {
		t.Errorf("0.14.0: left %v right %v\n%s", l, r, kinds(notes))
	}
	// what 0.13.5 fails on is said to be 0.13.5's, with the way out
	_, notes, _ = render(t, "// glicol: 0.13.5\no: saw 110 >> reverb 0.5 0.8 0.5 0.3 0.7", 0.5)
	if len(notes) != 1 || notes[0].Kind != "err" || !strings.Contains(notes[0].Text, "Glicol 0.13.5 cannot play this") || !strings.Contains(notes[0].Text, "Glicol 0.13.4 plays the set") {
		t.Errorf("reverb on 0.13.5:\n%s", kinds(notes))
	}
}

// Live, another Glicol is started beside the playing: the run ends, an
// "again" note says when to run the code again, and then it plays. A set
// that names none goes back to the default the same way.
func TestLiveAnotherGlicolIsStartedBesideThePlaying(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	wait := func(id int) []Note {
		t.Helper()
		var got []Note
		for range 800 {
			got = append(got, s.Notes()...)
			if len(got) > 0 && got[len(got)-1].Kind == "again" && got[len(got)-1].RunID == id {
				return got
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("no again note:\n%s", kinds(got))
		return nil
	}
	s.Run(envSet, 0)
	if ns := s.Notes(); len(ns) != 1 || ns[0].Kind != "ran" || !s.Running() || s.Version() != "0.13.4" {
		t.Fatalf("the default Glicol: %s", kinds(ns))
	}
	five := "// glicol: 0.13.5\n" + envSet
	s.Run(five, 0)
	id := s.Run(five, 0) // run again while it starts: the last run is the one told
	got := wait(id)
	if !strings.Contains(kinds(got), "starting Glicol 0.13.5") || s.Version() != "0.13.5" || s.Running() {
		t.Fatalf("version %s, running %v:\n%s", s.Version(), s.Running(), kinds(got))
	}
	s.Run(five, 0)
	if ns := s.Notes(); len(ns) != 1 || ns[0].Kind != "ran" || !s.Running() {
		t.Fatalf("0.13.5 playing: %s", kinds(ns))
	}
	// what it refuses leaves what plays playing
	s.Run(five+"x: sin", 0)
	if ns := s.Notes(); len(ns) != 1 || ns[0].Kind != "err" || !s.Running() {
		t.Fatalf("a refusal on 0.13.5: %s", kinds(ns))
	}
	wait(s.Run(envSet, 0))
	if s.Version() != "0.13.4" {
		t.Fatalf("back to the default: %s", s.Version())
	}
}

func TestCheckChoosesTheGlicol(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	for code, why := range map[string]string{
		"// glicol: 0.13.5\n" + envSet:                                "",
		"// glicol: 0.13.5\no: saw 110 >> reverb 0.5 0.8 0.5 0.3 0.7": "Glicol 0.13.5 cannot play this",
		"o: saw 110 >> reverb 0.5 0.8 0.5 0.3 0.7 >> mul 0.1":         "",
		"// glicol: 0.13.5 fixed\n" + envSet:                          "fixed is for Glicol 0.13.4",
	} {
		notes := s.Check(code)
		if why == "" && len(notes) != 0 || why != "" && (len(notes) != 1 || !strings.Contains(notes[0].Text, why)) {
			t.Errorf("%q: want %q\n%s", code, why, kinds(notes))
		}
	}
}
