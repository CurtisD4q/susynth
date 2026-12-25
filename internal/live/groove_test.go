package live

import (
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

func collect(t *testing.T, code string, seconds float64) []engine.Played {
	t.Helper()
	played, _, notes, err := Collect(engine.New(), testCache, code, seconds)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("line %d: %s", n.Line, n.Text)
		}
	}
	return played
}

// Glicol itself plays a swung set swung: each off-beat eighth starts late
// by the share asked for, to the sample, and the set as written (and as
// glicol.org would play it) is straight.
func TestGlicolPlaysTheSwing(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	const hat = "hat: seq 60 61 62 63 64 65 66 67 >> hh 0.03 >> mul 0.3\n"
	const eighth = 2 * engine.SampleRate / 8 // 120 bpm
	for code, late := range map[string]int64{
		"// bpm 120\n" + hat:                               0,
		"// bpm 120\n// swing 75\n" + hat:                  eighth / 2,
		"// bpm 120\n// swing 60\n" + hat:                  eighth / 5,
		"// bpm 120\n// swing 75\n// hat swing 50\n" + hat: 0,
	} {
		played := collect(t, code, 2)
		if len(played) < 8 {
			t.Fatalf("%q: %d notes", code, len(played))
		}
		for i, p := range played[:8] {
			want := int64(i) * eighth
			if i%2 == 1 {
				want += late
			}
			if d := p.At - want; d < -3 || d > 3 || int(p.Note) != 60+i {
				t.Errorf("%q: note %d (%v) starts at %d, want %d", code, i, p.Note, p.At, want)
			}
		}
	}
}

// The code lights where it is written, though Glicol was given other
// words for it; and a humanised set's notes are each within what was
// asked of their places.
func TestASwungSetLightsAsItIsWritten(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	code := "// bpm 120\n// swing 66\n// humanise 6\n" +
		"hat: seq 60 61 62 63 64 65 66 67 >> hh 0.03 >> mul 0.3\n" +
		"bass: seq 36 _ _39 ~a >> sawsynth 0.01 0.1 >> mul 0.2\n~a: choose 41\n"
	got := lights(t, OnBar, 4, code)
	for chain, want := range map[string]string{"hat": "60 61 62 63 64 65 66 67 60 61 62 63 64 65 66 67", "bass": "36 39 ~a 36 39 ~a"} {
		if g := strings.Join(got[chain], " "); g != want {
			t.Errorf("%s lit %q, want %q", chain, g, want)
		}
	}
	played := collect(t, "// bpm 120\n// humanise 6\nhat: seq 60 61 62 63 64 65 66 67 >> hh 0.03 >> mul 0.3\n", 3.9)
	off := 0
	for _, p := range played {
		if p.At < 6000 || p.At > 2*96000-6000 {
			continue // those by the ends may be a note of the bar before or after
		}
		step := math.Round(float64(p.At) / 12000)
		d := (float64(p.At) - step*12000) / engine.SampleRate * 1000
		if math.Abs(d) > 7.1 { // 6 ms, and the millisecond a step is cut to
			t.Errorf("a note is %.2f ms from its place", d)
		}
		if math.Abs(d) > 0.3 {
			off++
		}
	}
	if off < 6 {
		t.Errorf("only %d notes are off their places", off)
	}
}

// How hard each note is played and how long it is held reach the notes
// (and so a MIDI file, and an instrument), and Glicol's own sound is
// turned to each note's level and cut at its length.
func TestGlicolsSoundTakesEachNotesLevelAndLength(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	// two notes a bar, each ringing for a second, the second a quarter as hard
	const lead = "lead: seq 69 69 >> sawsynth 0.005 1.0 >> lpf 3000.0 1.0 >> mul 0.3\n"
	played := collect(t, "// bpm 120\n// lead vel 127 32\n// lead len 0.5 -\n"+lead, 2)
	if len(played) < 2 || played[0].Level != 1 || math.Abs(played[1].Level-32.0/127) > 1e-9 || math.Abs(played[0].Length-0.25) > 1e-9 || played[1].Length < 0.9 {
		t.Fatalf("the notes: %+v", played)
	}
	plain, _, _ := render(t, "// bpm 120\n"+lead, 2)
	out, notes, _ := render(t, "// bpm 120\n// lead vel 127 32\n// lead len 0.5 -\n"+lead, 2)
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("line %d: %s", n.Line, n.Text)
		}
	}
	part := func(s []float32, from, to float64) float64 {
		return peak(s[2*int(from*engine.SampleRate) : 2*int(to*engine.SampleRate)])
	}
	// the first note: as loud as written while it is held (half a beat, a quarter of a second)…
	if a, b := part(out, 0.02, 0.2), part(plain, 0.02, 0.2); math.Abs(a-b) > 0.01*b {
		t.Errorf("the first note, held: %.4f, and %.4f as written", a, b)
	}
	// …then silent until the second, where as written it rings on
	if a, b := part(out, 0.3, 0.95), part(plain, 0.3, 0.95); a > 0.001 || b < 0.02 {
		t.Errorf("after its length: %.4f, and %.4f as written", a, b)
	}
	// the second: a quarter as hard, and ringing as its synth has it
	for _, w := range [][2]float64{{1.02, 1.2}, {1.5, 1.9}} {
		a, b := part(out, w[0], w[1]), part(plain, w[0], w[1])
		if r := a / b; math.Abs(r-32.0/127) > 0.02 {
			t.Errorf("the second note from %.2fs: %.3f of what is written, want %.3f", w[0], r, 32.0/127)
		}
	}
	// no click where the level changes or the length ends: no step in the
	// sound greater than the saw's own
	step := func(s []float32) (most float64) {
		for i := 2; i < len(s); i += 2 {
			most = math.Max(most, math.Abs(float64(s[i]-s[i-2])))
		}
		return most
	}
	if a, b := step(out), step(plain); a > b*1.02 {
		t.Errorf("a step of %.3f in the sound, and the saw's own are %.3f", a, b)
	}
}

// A swung set and a straight one are mixed, either way round, with no
// complaint: the old set's groove comments do not become the new set's.
func TestSetsWithAGrooveAreMixed(t *testing.T) {
	swung := "// bpm 120\n// swing 62\n// humanise 5\n// hat vel 100 60\nhat: seq 60 60 60 60 60 60 60 60 >> hh 0.03 >> mul 0.3\n"
	straight := "// bpm 120\nhat: seq 60 60 60 60 >> hh 0.03 >> mul 0.3\nkick: seq 60 60 >> bd 0.2\n"
	for _, c := range [][2]string{{swung, straight}, {straight, swung}, {swung, swung}} {
		s := New(engine.New(), testCache)
		<-s.Ready()
		s.SetChangeOn(OnNow)
		s.Run(c[0], 0)
		play(s, 0.3)
		if _, err := s.MixIn(c[1]); err != nil {
			t.Fatal(err)
		}
		play(s, 2) // over the bar line
		for _, n := range s.Notes() {
			if n.Kind == "err" || n.Warn {
				t.Errorf("mixing said: %s", n.Text)
			}
		}
		names := " " + strings.Join(trackNames(s.Eng), " ") + " "
		if !strings.Contains(names, " hat ") || !strings.Contains(names, " "+engine.OldPrefix+"hat ") {
			t.Errorf("tracks: %s", names)
		}
		s.Close()
	}
}
