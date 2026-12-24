package live

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/synth/sfztest"
)

// A chain that plays an SFZ instrument is heard by its samples, in place
// of Glicol's synth: note 57 is the instrument's 220 Hz tone, 69 its
// 440 Hz one.
func TestAChainPlaysAnSFZInstrument(t *testing.T) {
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	code := "// bpm 120\n// keys plays sfz " + file + "\nkeys: seq 57 _ 69 _ >> sawsynth 0.01 0.4 >> mul 0.5\n"
	out, notes, _ := render(t, code, 2)
	said := false
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("%+v", n)
		}
		said = said || strings.Contains(n.Text, "samples mapped")
	}
	if !said {
		t.Error("it says how many samples it mapped")
	}
	// crossings of the left channel in 0.3 s from each note's start (a beat apart)
	hz := func(from float64) float64 {
		a, b := int(from*48000), int((from+0.3)*48000)
		n := 0
		for i := a + 1; i < b; i++ {
			if (out[2*i-2] < 0) != (out[2*i] < 0) {
				n++
			}
		}
		return float64(n) / 2 / 0.3
	}
	if f := hz(0.02); f < 200 || f > 240 {
		t.Errorf("note 57 sounds at %.0f Hz, want the 220 Hz sample", f)
	}
	if f := hz(1.02); f < 420 || f > 460 {
		t.Errorf("note 69 sounds at %.0f Hz, want the 440 Hz sample", f)
	}
	// held for the synth's attack and decay (0.41 s), then its release
	quiet := 0.0
	for i := int(0.8 * 48000); i < int(0.95*48000); i++ {
		quiet = max(quiet, float64(max(out[2*i], -out[2*i])))
	}
	if quiet > 0.01 {
		t.Errorf("between the notes, %v is still heard: Glicol's saw, or a note held too long", quiet)
	}
}

// A name that is not installed says how to install it.
func TestAnSFZThatIsNotThere(t *testing.T) {
	t.Setenv("SUSYNTH_DATA", t.TempDir()) // nothing installed
	_, notes, _ := render(t, "// keys plays sfz piano\nkeys: seq 60 >> sawsynth 0.01 0.1 >> mul 0.3\n", 0.5)
	for _, n := range notes {
		if n.Warn && strings.Contains(n.Text, "instruments install piano") {
			return
		}
	}
	t.Errorf("no word of installing it: %+v", notes)
}
