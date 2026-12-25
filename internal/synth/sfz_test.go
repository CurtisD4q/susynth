package synth

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/synth/sfztest"
)

func TestSFZReadsAnInstrument(t *testing.T) {
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	z, err := LoadSFZ(901, file)
	if err != nil {
		t.Fatal(err)
	}
	if n, skipped := z.Regions(); n != sfztest.Regions || skipped != sfztest.Skipped {
		t.Errorf("%d regions and %d left out, want 7 and 3 (a missing file, a release sample, a generator)", n, skipped)
	}
	name := func(n SFZNote) string {
		_, idx := split(n.Word)
		return lookupSample("@sfz901", idx).Name
	}
	// a key above the sample's own plays it faster: a fifth up is 1.5 times
	lo := z.Play(64, 0.5, 0)
	if len(lo) != 1 || name(lo[0]) != "a4.wav" || math.Abs(lo[0].Speed-math.Pow(2, -5.0/12)) > 1e-9 {
		t.Fatalf("E4 quiet: %+v", lo)
	}
	if lo[0].Release != 0.25 {
		t.Errorf("the release from #define and <global>: %v", lo[0].Release)
	}
	// velocity picks the layer, and sets the level (quieter when soft)
	loud := z.Play(69, 1, 0)
	if len(loud) != 1 || name(loud[0]) != "a4_loud.wav" || math.Abs(loud[0].Gain-math.Pow(10, -6.0/20)) > 1e-9 {
		t.Errorf("A4 loud: %+v", loud)
	}
	if soft := z.Play(69, 0.25, 0); soft[0].Gain >= 0.1 || soft[0].Speed != 1 {
		t.Errorf("A4 soft: %+v", soft)
	}
	if low := z.Play(45, 0.8, 0); name(low[0]) != "a3.wav" || math.Abs(low[0].Speed-0.5) > 1e-9 {
		t.Errorf("A2 on the A3 sample: %+v", low)
	}
	// round robin: the samples take turns
	var turns []string
	for i := 0; i < 4; i++ {
		n := z.Play(84, 0.8, 0)
		if len(n) != 1 || !n[0].OneShot {
			t.Fatalf("C6: %+v", n)
		}
		turns = append(turns, name(n[0]))
	}
	if got := strings.Join(turns, " "); got != "rr1.wav rr2.wav rr1.wav rr2.wav" {
		t.Errorf("round robin: %s", got)
	}
	// a loop, as fractions of the half-second sample
	if l := z.Play(86, 0.8, 0); len(l) != 1 || math.Abs(l[0].LoopA-0.2) > 1e-9 || math.Abs(l[0].LoopB-9599.0/24000) > 1e-9 {
		t.Errorf("the looped D6: %+v", l)
	}
	// a region from an #include whose path uses a #define
	if inc := z.Play(96, 0.8, 0); len(inc) != 1 || name(inc[0]) != "a3.wav" || math.Abs(inc[0].Speed-math.Pow(2, 0.5/12)) > 1e-9 {
		t.Errorf("the included C7, half a semitone sharp: %+v", inc)
	}
	// nothing mapped: no sample, no error
	if n := z.Play(100, 0.8, 0); len(n) != 0 {
		t.Errorf("a key with nothing on it: %+v", n)
	}
	// the same file again is the same instrument; a file that is not SFZ is refused
	if again, _ := LoadSFZ(901, file); again != z {
		t.Error("an unchanged file was read again")
	}
	if _, err := LoadSFZ(902, filepath.Join(filepath.Dir(file), "a4.wav")); err == nil {
		t.Error("a sound file was taken for an instrument")
	}
}

// A looped sample holds for as long as the note, far past its own length,
// at a steady level and pitch.
func TestSFZLoopHolds(t *testing.T) {
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	z, err := LoadSFZ(903, file)
	if err != nil {
		t.Fatal(err)
	}
	n := z.Play(86, 1, 0)[0]
	v, err := New(n.Word, 48000, 0, 0, Params{Gain: 1, Speed: n.Speed, Finish: 1, LoopA: n.LoopA, LoopB: n.LoopB, Held: 2, Release: 0.05}, 1)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 0, 2*48000)
	for i := 0; i < 2*48000 && !v.Done(); i++ {
		l, _ := v.Next()
		out = append(out, l)
	}
	if len(out) < 2*48000-10 {
		t.Fatalf("the half-second sample played for %.2f s, want the note's 2", float64(len(out))/48000)
	}
	late := out[70000:90000] // well past the sample's own end
	zc := 0
	var e float64
	for i := 1; i < len(late); i++ {
		if (late[i] > 0) != (late[i-1] > 0) {
			zc++
		}
		e += float64(late[i]) * float64(late[i])
	}
	if hz := float64(zc) / 2 / (float64(len(late)) / 48000); math.Abs(hz-440) > 2 {
		t.Errorf("going round the loop the note is %.1f Hz, want 440", hz)
	}
	if rms := math.Sqrt(e / float64(len(late))); rms < 0.02 {
		t.Errorf("the looped note has faded to %.4f", rms)
	}
}

// An opcode that waits for a controller is read by its number, whatever
// comes after it.
func TestSFZReadsControllers(t *testing.T) {
	for k, want := range map[string]struct {
		low bool
		cc  int
		ok  bool
	}{"locc64": {true, 64, true}, "hicc1": {false, 1, true}, "locc64x": {true, 64, true}, "hicc": {}, "locc": {}, "lochan": {}, "volume": {}} {
		low, cc, ok := sfzCC(k)
		if ok != want.ok || ok && (low != want.low || cc != want.cc) {
			t.Errorf("%s: %v, %d, %v", k, low, cc, ok)
		}
	}
}
