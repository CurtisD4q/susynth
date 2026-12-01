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
	for _, want := range []string{"3 live moves", "use_bpm 120", `at(1) { track_level "drums", 0.75 }`,
		`at(2.5) { track_filter "bass", 1200 }`, `at(4) { track_mute "keys", true }`} {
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

// A knob that was swept is written as a glide to where it went, not as
// every step; the master and plug-in controls are written too; and run,
// the glide passes through the values between.
func TestMovesCodeSweeps(t *testing.T) {
	j := journal.New()
	// a fader pushed up over two beats, then pulled half way back over one
	for i := 0; i <= 8; i++ {
		j.Add("track:drums", 4+float64(i)*0.25, "level", trim(0.2+0.1*float64(i)))
	}
	for i := 1; i <= 4; i++ {
		j.Add("track:drums", 6+float64(i)*0.25, "level", trim(1.0-0.1*float64(i)))
	}
	j.Add("master", 8, "mixer", "amp", "0.5")
	j.Add("plugin:Dexed", 9, "set", "Cutoff", "0.3")
	j.Add("plugin:Dexed", 9.2, "set", "Cutoff", "0.4")
	j.Add("plugin:Dexed", 9.4, "set", "Cutoff", "0.6")
	code, _ := MovesCode(j, 0, 120)
	for _, want := range []string{"17 live moves",
		`at(0) { track_level "drums", 0.2 }`,
		`at(0) { track_level "drums", 1, over: 2 }`,
		`at(2) { track_level "drums", 0.6, over: 1 }`,
		`at(4) { set_mixer_control! amp: 0.5 }`,
		`at(5) { plugin_set "Dexed", "Cutoff", 0.3 }`,
		`at(5) { plugin_set "Dexed", "Cutoff", 0.6, over: 0.4 }`} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q in\n%s", want, code)
		}
	}
	if n := strings.Count(code, "at("); n != 6 {
		t.Errorf("%d lines for 17 moves, want 6:\n%s", n, code)
	}

	v := vm(t)
	e := engine.New()
	e.Play()
	e.ThreadStarted("drums", true)
	s := New(v, e)
	s.Run(code, 0)
	level := func() float64 {
		for _, tr := range e.Snapshot().Tracks {
			if tr.Name == "drums" {
				return tr.Level
			}
		}
		return -1
	}
	clock(e, s, 0.5) // a beat in: half way up the glide
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Fatalf("the code has an error: %s", n.Text)
		}
	}
	if l := level(); l < 0.5 || l > 0.7 {
		t.Errorf("a beat into a two-beat glide from 0.2 to 1 the level is %v, want about 0.6", l)
	}
	clock(e, s, 1.1)
	if l := level(); l < 0.9 {
		t.Errorf("at the top of the glide the level is %v, want about 1", l)
	}
	clock(e, s, 1.7)
	if l := level(); math.Abs(l-0.6) > 0.05 {
		t.Errorf("after gliding back the level is %v, want 0.6", l)
	}
	if amp := e.Mixer().Amp; amp != 1 {
		t.Errorf("the master moved too soon: %v", amp)
	}
	clock(e, s, 2.2)
	if amp := e.Mixer().Amp; amp != 0.5 {
		t.Errorf("the master is at %v, want 0.5", amp)
	}
}
