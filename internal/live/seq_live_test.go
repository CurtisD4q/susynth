package live

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/susynth/susynth/internal/engine"
)

// clock renders and steps Ruby in 10 ms blocks until seconds of audio exist.
func clock(e *engine.Engine, s *Seq, seconds float64) {
	for e.Now() < seconds {
		e.Render(engine.SampleRate / 100)
		s.tick()
	}
}

// heard lists the notes the engine has started, as "seconds track sound".
func heard(e *engine.Engine) []string {
	r := e.Roll(1000, 0)
	var out []string
	for _, n := range r.Notes {
		if n.At > r.Now {
			continue
		}
		w := n.Drum
		if w == "" {
			w = fmt.Sprint(n.Note)
		}
		out = append(out, fmt.Sprintf("%.2f %s %s", float64(n.At)/engine.SampleRate, n.Name, w))
	}
	sort.Strings(out)
	return out
}

func TestChangeIsHeardOnTheNextBeat(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	s.Run("use_bpm 60\nlive_loop :a do\n  sample :bd_haus\n  sleep 1\nend\n", 0)
	clock(e, s, 1.3)
	s.Run("use_bpm 60\nlive_loop :a do\n  sample :drum_snare_hard\n  sleep 1\nend\n", 2)
	clock(e, s, 3.5)
	got := strings.Join(heard(e), "\n")
	// Ruby had already sent the note at 1.5 s or so; the next beat is 2 s.
	for _, w := range []string{"1.15 a @sp.bd_haus", "2.15 a @sp.drum_snare_hard", "3.15 a @sp.drum_snare_hard"} { // the first run started at 0.15
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	if strings.Contains(got, "2.15 a @sp.bd_haus") {
		t.Errorf("the old loop played on the beat it handed over:\n%s", got)
	}
	var ran *Note
	for _, n := range s.Notes() {
		if n.Kind == "ran" && n.First == 2 {
			n := n
			ran = &n
		}
		if n.Kind == "err" {
			t.Error(n.Text)
		}
	}
	if ran == nil || ran.When != OnBeat {
		t.Errorf("ran note %+v", ran)
	}
}

func TestMixInKeepsTheOldSetAndMutesTheNew(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	s.Run("use_bpm 120\nlive_loop :drums do\n  sample :bd_haus\n  sleep 1\nend\n", 0)
	clock(e, s, 0.7)
	if _, err := s.MixIn("use_bpm 120\nlive_loop :drums do\n  sample :drum_snare_hard\n  sleep 1\nend\nlive_loop :hats do\n  sample :drum_cymbal_closed\n  sleep 0.5\nend\n"); err != nil {
		t.Fatal(err)
	}
	clock(e, s, 3)
	tv := e.Snapshot().Tracks
	byName := map[string]engine.TrackView{}
	for _, tr := range tv {
		byName[tr.Name] = tr
	}
	if !byName["old/drums"].Old || byName["old/drums"].Mute || !byName["drums"].Mute || !byName["hats"].Mute {
		t.Fatalf("tracks %+v", tv)
	}
	got := strings.Join(heard(e), "\n")
	// the new set starts on the next bar, 2 s at 120 bpm
	// (the first run started at 0.15, and the bars count from there)
	if !strings.Contains(got, "2.15 drums @sp.drum_snare_hard") || !strings.Contains(got, "2.15 old/drums @sp.bd_haus") || strings.Contains(got, "1.65 drums @sp.drum_snare_hard") {
		t.Errorf("notes:\n%s", got)
	}
	s.StopOld()
	clock(e, s, 6.5)
	for _, n := range heard(e) {
		if strings.Contains(n, "old/") && n > "3.20" {
			t.Errorf("the old set played after it was stopped: %s", n)
		}
	}
	for _, tr := range e.Snapshot().Tracks {
		if tr.Old {
			t.Errorf("old track left after StopOld: %+v", tr)
		}
	}
}

// Running the code again and again does not leave the loops it replaced
// behind: their fibers end, and Ruby's memory stops growing. Each run
// used to keep every earlier version of each loop, a fiber and its stack
// each; Ruby's memory grew by megabytes a run, susynth's collector took
// longer and longer over it, and notes came late.
func TestRunAgainKeepsNothingBehind(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	defer s.Stop(true)
	code := "use_bpm 120\n" +
		"live_loop :kick do\n  sample :bd_haus\n  sleep 1\nend\n" +
		"live_loop :hats do\n  4.times { sample :drum_cymbal_closed, amp: 0.3; sleep 0.25 }\nend\n" +
		"live_loop :bass do\n  play scale(:e1, :minor_pentatonic).choose, release: 0.2\n  sleep 8\nend\n"
	s.Run(code, 0)
	clock(e, s, 1)
	base, err := v.Fibers()
	if err != nil {
		t.Fatal(err)
	}
	var mem10 uint64
	for i := 1; i <= 40; i++ {
		s.Run(code, 0)
		// most runs come before :bass has finished a pass, which kept the
		// chain of versions longest
		clock(e, s, e.Now()+0.6)
		if i == 10 {
			mem10 = v.Memory()
		}
	}
	n, err := v.Fibers()
	if err != nil {
		t.Fatal(err)
	}
	if n > base+3 {
		t.Errorf("after 40 runs %d fibers are alive, against %d after the first: the loops replaced are kept", n, base)
	}
	if mem10 == 0 {
		t.Fatal("Ruby's memory could not be read")
	}
	if grew := int64(v.Memory()) - int64(mem10); grew > 8<<20 {
		t.Errorf("Ruby's memory grew by %d MB over 30 runs of the same code", grew>>20)
	}
	for _, nn := range s.Notes() {
		if nn.Kind == "err" {
			t.Fatalf("the code has an error: %s", nn.Text)
		}
	}
}
