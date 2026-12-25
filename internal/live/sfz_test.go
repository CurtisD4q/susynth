package live

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/synth"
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

// The instruments of one set are held to a limit together, each file
// counted once however it is written and however many chains play it. The
// chains over it have Glicol's own sound, and the others play.
func TestTheInstrumentsOfASetHaveALimitTogether(t *testing.T) {
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	z, err := synth.LoadSFZ(int(sfzNextID.Add(1)), file)
	old := synth.MaxSFZSet
	defer func() { synth.MaxSFZSet = old }()
	synth.MaxSFZSet = synth.SFZCost(z, err)*2 + 1 // two of them, and not a third
	other := func(name string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(filepath.Dir(file), name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	files := sfzFiles{seq: New(engine.New(), t.TempDir())}
	defer files.seq.Close()
	first, err := files.load(file)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := files.load(filepath.Dir(file) + "/././" + filepath.Base(file)); again != first || err != nil {
		t.Errorf("the same file, written otherwise, is read again: %v", err)
	}
	if z, err := files.load(other("two.sfz")); z == nil || err != nil {
		t.Errorf("the second: %v", err)
	}
	for _, name := range []string{"three.sfz", "four.sfz"} {
		if z, err := files.load(other(name)); z != nil || err == nil || !strings.Contains(err.Error(), "too many regions to play together") {
			t.Errorf("%s: %v, %v", name, z, err)
		}
	}
	if z, err := files.load("tone saw"); z == nil || err != nil {
		t.Errorf("a tone is not a file: %v", err)
	}
	if z, err := files.load(file); z != first || err != nil {
		t.Errorf("the first, asked for again: %v", err)
	}
}
