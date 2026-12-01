package live

import (
	"math"
	"strings"
	"testing"

	"github.com/susynth/susynth/internal/engine"
	"github.com/susynth/susynth/internal/journal"
)

// Moves played live come back as code; run, that code makes the same moves
// at the same distances apart.
func TestMovesCodeRoundTrip(t *testing.T) {
	j := journal.New()
	j.Add("track:drums", 9, "level", "0.75")    // bar 2, beat 1
	j.Add("track:bass", 10.5, "filter", "1200") // a beat and a half later
	j.Add("track:keys", 12, "mute", "on")
	j.Add("track:keys", 12.5, "solo", "on") // not written
	j.Add("master", 13, "fade", "4")        // not written
	code, last := MovesCode(j, 0, 120)
	if last != 3 {
		t.Fatalf("last move %d, want 3", last)
	}
	for _, want := range []string{"3 live moves", "use_bpm 120", "at [1, 2.5, 4]", `[:level, "drums", 0.75]`,
		`[:filter, "bass", 1200]`, `[:mute, "keys", true]`, `send("track_#{m[0]}", m[1], m[2])`} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q in\n%s", want, code)
		}
	}
	if again, _ := MovesCode(j, last, 120); again != "" {
		t.Errorf("wrote the same moves twice:\n%s", again)
	}

	// run it: the engine gets the moves at 1, 2.5 and 4 beats (0.5, 1.25 and 2 s at 120 bpm)
	v := vm(t)
	e := engine.New()
	e.Play()
	for _, n := range []string{"drums", "bass", "keys"} {
		e.ThreadStarted(n, true)
	}
	s := New(v, e)
	s.Run(code, 0)
	clock(e, s, 0.6)
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Fatalf("the code has an error: %s", n.Text)
		}
	}
	level := func(name string) (float64, bool, float64) {
		for _, tr := range e.Snapshot().Tracks {
			if tr.Name == name {
				return tr.Level, tr.Mute, tr.LPF
			}
		}
		t.Fatalf("no track %s", name)
		return 0, false, 0
	}
	if l, _, _ := level("drums"); math.Abs(l-0.75) > 1e-9 {
		t.Errorf("drums level %v at 0.6 s", l)
	}
	if _, _, lpf := level("bass"); lpf != 0 {
		t.Errorf("bass filtered too soon: %v", lpf)
	}
	clock(e, s, 2.2)
	if _, _, lpf := level("bass"); lpf < 1000 || lpf > 1400 {
		t.Errorf("bass filter %v Hz, want about 1200", lpf)
	}
	if _, m, _ := level("keys"); !m {
		t.Error("keys not muted")
	}
}
