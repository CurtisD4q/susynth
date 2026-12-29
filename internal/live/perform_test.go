package live

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/journal"
)

func trackView(t *testing.T, e *engine.Engine, name string) engine.TrackView {
	t.Helper()
	for _, tr := range e.Snapshot().Tracks {
		if tr.Name == name {
			return tr
		}
	}
	t.Fatalf("no track %s in %v", name, trackNames(e))
	return engine.TrackView{}
}

// Moves made live come back as comments; run, they make the same moves at
// the same distances apart, and a sweep glides.
func TestMovesComeBackAsComments(t *testing.T) {
	j := journal.New()
	j.Add("track:drums", 9, "level", "0.75")    // bar 2, beat 1
	j.Add("track:bass", 10.5, "filter", "1200") // a beat and a half later
	j.Add("track:keys", 12, "mute", "on")
	j.Add("track:keys", 12.5, "solo", "on") // not written
	for i := 0; i <= 8; i++ {               // the drums swept down to 0.25 in two beats
		j.Add("track:drums", 13+float64(i)*0.25, "level", strings.TrimRight(strings.TrimRight(
			fmtF(0.75-0.5*float64(i)/8), "0"), "."))
	}
	code, last := MovesCode(j, 0, 120, "//")
	for _, want := range []string{"live moves", "// move 1 level drums 0.75", "// move 2.5 filter bass 1200",
		"// move 4 mute keys on", "// move 5 level drums 0.25 over 2"} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q in\n%s", want, code)
		}
	}
	// a filter is written to the hertz and a beat to a hundredth, however
	// finely the knob turned and the move was timed
	fine := journal.New()
	fine.Add("track:bass", 2.13147, "filter", "5968.858122607993")
	if c, _ := MovesCode(fine, 0, 120, "//"); !strings.Contains(c, "// move 2.13 filter bass 5969\n") {
		t.Errorf("written finer than it is worth:\n%s", c)
	}
	if c, _ := MovesCode(j, 0, 120, "#"); !strings.HasPrefix(c, "# ") || !strings.Contains(c, "\n# move 1 level drums 0.75") || strings.Contains(c, "//") {
		t.Errorf("in a language whose comments begin with #:\n%s", c)
	}
	if again, _ := MovesCode(j, last, 120, "//"); again != "" {
		t.Errorf("wrote the same moves twice:\n%s", again)
	}

	set := "// bpm 120\ndrums: seq 60 _ 60 _ >> bd 0.1 >> mul 0.5\nbass: saw 55 >> mul 0.1\nkeys: sin 440 >> mul 0.1\n" + code
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run(set, 0)
	play(s, 0.6) // beat 1.2
	if l := trackView(t, s.Eng, "drums").Level; math.Abs(l-0.75) > 1e-9 {
		t.Errorf("drums level %v at beat 1.2", l)
	}
	if lpf := trackView(t, s.Eng, "bass").LPF; lpf != 0 {
		t.Errorf("bass filtered too soon: %v", lpf)
	}
	play(s, 2.1) // beat 5.4: halfway through the glide
	if lpf := trackView(t, s.Eng, "bass").LPF; lpf < 1000 || lpf > 1400 {
		t.Errorf("bass filter %v Hz, want about 1200", lpf)
	}
	if !trackView(t, s.Eng, "keys").Mute {
		t.Error("keys not muted")
	}
	if l := trackView(t, s.Eng, "drums").Level; l < 0.6 || l > 0.7 {
		t.Errorf("drums level %v a fifth of the way through the glide", l)
	}
	play(s, 1)
	if l := trackView(t, s.Eng, "drums").Level; math.Abs(l-0.25) > 1e-9 {
		t.Errorf("drums level %v after the glide", l)
	}
	// running again does not make the moves again; new moves do
	trackLevel(s, "drums", 1)
	s.Run(set, 0)
	play(s, 2.2)
	if l := trackView(t, s.Eng, "drums").Level; l != 1 {
		t.Errorf("the moves played again on a run that did not change them: %v", l)
	}
}

func fmtF(f float64) string { return strings.TrimSuffix(trim(f)+"000", "000") }

func trackLevel(s *Seq, name string, v float64) {
	s.Eng.Schedule(engine.Hit{At: int64(s.Eng.Now() * engine.SampleRate), TrackCtl: &engine.TrackCtl{Name: name, Op: "level", Value: v}})
	play(s, 0.05)
}

// A set mixed in plays beside the old one: its chains start muted, the old
// set's go on as old tracks (even one of the same name), and StopOld ends
// them.
func TestMixIn(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	// both sets have an arp whose seq names ~m: a seq can only name a
	// chain of one letter, so the old set's ~m must stay one letter
	s.Run("// bpm 120\nlead: sin 440 >> mul ~amp\n~amp: sig 0.1\npad: sin 220 >> mul 0.1\narp: seq ~m _ ~m _ >> sawsynth 0.01 0.1 >> mul 0.1\n~m: choose 60 64", 0)
	play(s, 0.5)
	trackLevel(s, "lead", 0.5)
	if _, err := s.MixIn("// bpm 120\nlead: sin 660 >> mul 0.1\nbeat: seq 60 _ 60 _ >> bd 0.1\narp: seq ~m ~m >> squsynth 0.01 0.1 >> mul 0.1\n~m: choose 72"); err != nil {
		t.Fatal(err)
	}
	play(s, 1.7) // over the bar line: a mix waits for it
	names := strings.Join(trackNames(s.Eng), " ")
	if strings.Contains(" "+names+" ", " pad ") {
		t.Errorf("the old pad came back under its own name for a moment: %s", names)
	}
	for _, want := range []string{engine.OldPrefix + "lead", engine.OldPrefix + "pad", engine.OldPrefix + "arp", "lead", "beat", "arp"} {
		if !strings.Contains(" "+names+" ", " "+want+" ") {
			t.Fatalf("tracks %q lack %q", names, want)
		}
	}
	if old := trackView(t, s.Eng, engine.OldPrefix+"lead"); old.Level != 0.5 || old.Mute {
		t.Errorf("the old lead keeps its fader and plays: %+v", old)
	}
	if nw := trackView(t, s.Eng, "lead"); !nw.Mute {
		t.Error("the new lead starts muted")
	}
	if !s.Eng.HasOld() {
		t.Error("the engine knows an old set plays")
	}
	// the new set changed while mixing: the old one stays beside it
	s.Run("// bpm 120\nlead: sin 660 >> mul 0.2\nbeat: seq 60 _ 60 _ >> bd 0.1", 0)
	play(s, 0.2)
	if !strings.Contains(strings.Join(trackNames(s.Eng), " "), engine.OldPrefix+"pad") {
		t.Error("running the new set dropped the old one")
	}
	s.StopOld()
	play(s, 2.5)
	if names := strings.Join(trackNames(s.Eng), " "); strings.Contains(names, engine.OldPrefix) {
		t.Errorf("after StopOld: %s", names)
	}
}

// A set that is mixed out goes on as it was heard: as loud as its gain
// lines and its section had it, silent where its section had it silent
// (and shown as muted), and nothing is said of its lines, or of its
// internal names, as the new set's.
func TestASetMixedOutSoundsAsItDid(t *testing.T) {
	peak := func(b []float32) (m float64) {
		for _, x := range b[len(b)/2:] {
			m = max(m, float64(x))
		}
		return m
	}
	for name, c := range map[string]struct {
		old, in string
		heard   float64
	}{
		"a gain":                        {"// bpm 120\n// bass gain -20\nbass: sin 110 >> mul 0.3", "// bpm 120\nlead: sig 0", 0.03},
		"a gain, and the new set's":     {"// bpm 120\n// bass gain -20\nbass: sin 110 >> mul 0.3", "// bpm 120\n// bass gain 6\nbass: sig 0", 0.03},
		"none, and the new set's":       {"// bpm 120\nbass: sin 110 >> mul 0.3", "// bpm 120\n// bass gain -20\nbass: sig 0", 0.3},
		"a section's level":             {"// bpm 120\n// section a 64 bars: all\n// a level -20 dB\nbass: sin 110 >> mul 0.3", "// bpm 120\nlead: sig 0", 0.03},
		"both":                          {"// bpm 120\n// section a 64 bars: all\n// a level -10 dB\n// bass gain -10\nbass: sin 110 >> mul 0.3", "// bpm 120\nlead: sig 0", 0.03},
		"both, to more than one may be": {"// bpm 120\n// section a 64 bars: all\n// a level -20 dB\n// bass gain -20\nbass: sin 110 >> mul 0.9", "// bpm 120\nlead: sig 0", 0.009},
		"left out by its section":       {"// bpm 120\n// section a 64 bars: other\nbass: sin 110 >> mul 0.3\nother: sig 0", "// bpm 120\nlead: sig 0", 0},
		"left out, and a song mixed in": {"// bpm 120\n// section a 64 bars: other\nbass: sin 110 >> mul 0.3\nother: sig 0", "// bpm 120\n// section b 8 bars: all\nlead: sig 0", 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := New(engine.New(), testCache)
			defer s.Close()
			<-s.Ready()
			s.SetChangeOn(OnBar)
			s.Run(c.old, 0)
			play(s, 1.5)
			before := peak(play(s, 0.5))
			s.Notes()
			if _, err := s.MixIn(c.in); err != nil {
				t.Fatal(err)
			}
			now := peak(play(s, 0.5)) // before the bar it is mixed in on
			play(s, 2)
			after := peak(play(s, 0.5))
			for when, got := range map[string]float64{"before": before, "at once": now, "mixed": after} {
				if math.Abs(got-c.heard) > min(0.02*0.3, max(0.1*c.heard, 0.001)) {
					t.Errorf("%s: the old bass is heard at %.3f, want %.3f", when, got, c.heard)
				}
			}
			if old := trackView(t, s.Eng, engine.OldPrefix+"bass"); old.Mute != (c.heard == 0) {
				t.Errorf("the old bass is shown as muted: %v", old.Mute)
			}
			for _, n := range s.Notes() {
				if n.Warn || n.Kind == "err" {
					t.Errorf("said: %s", n.Text)
				}
				if lines := 1 + strings.Count(c.in, "\n"); n.Kind == "ran" && n.Last != lines {
					t.Errorf("it says lines 1 to %d run, of %d", n.Last, lines)
				}
			}
		})
	}
}

// A set with a mistake is not mixed in, and leaves the one playing as it
// was: its song goes on, and nothing is muted. Mended and run, it is mixed
// in then, the old set's chains with their faders, and silent where the
// section playing then has them so.
func TestASetRefusedIsMixedInOnceItIsMended(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	s.Run("// bpm 120\n// section a 1 bar: bass\n// section b 60 bars: pad\nbass: sin 110 >> mul 0.3\npad: sin 220 >> mul 0.2", 0)
	play(s, 0.5)
	trackLevel(s, "pad", 0.5)
	if _, err := s.MixIn("// bpm 120\nlead: sinn 440 >> mul 0.1"); err != nil {
		t.Fatal(err)
	}
	play(s, 2.5) // into section b
	for _, name := range []string{"bass", "pad"} {
		if v := trackView(t, s.Eng, name); v.Mute || v.Old {
			t.Errorf("after a set that was refused: %+v", v)
		}
	}
	s.Run("// bpm 120\nlead: sin 440 >> mul 0.1", 0)
	play(s, 2) // over the bar line
	if v := trackView(t, s.Eng, engine.OldPrefix+"pad"); v.Mute || v.Level != 0.5 {
		t.Errorf("the old pad, which section b plays: %+v", v)
	}
	if v := trackView(t, s.Eng, engine.OldPrefix+"bass"); !v.Mute {
		t.Error("the old bass, which section b leaves out, is brought in by the mix")
	}
	if v := trackView(t, s.Eng, "lead"); !v.Mute {
		t.Error("the new lead does not start muted")
	}
}

func trim(f float64) string {
	s := fmt.Sprintf("%.3f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}
