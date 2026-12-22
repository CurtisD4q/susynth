package live

import (
	"math"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// A section's level turns its chains by just that much, from its bar line
// to the next section's, and its buses with them, once.
func TestASectionsLevel(t *testing.T) {
	const set = "// bpm 120\n// section a 1 bar: x\n// b level -6 dB\n// section b 1 bar: x\n// section c 1 bar: x\n// c level +3 dB\n// bus hall reverb room 0.1\nx: saw 220.0 >> mul 0.05\n"
	for _, send := range []string{"", "// x sends 1 to hall\n"} {
		var out []float32
		notes, err := Render(engine.New(), testCache, send+set, 6, func(b []float32) error { out = append(out, b...); return nil })
		if err != nil {
			t.Fatal(err, notes)
		}
		db := func(from, to float64) float64 {
			var sum float64
			a, b := int(from*engine.SampleRate)*2, int(to*engine.SampleRate)*2
			for _, v := range out[a:b] {
				sum += float64(v) * float64(v)
			}
			return 10 * math.Log10(sum/float64(b-a))
		}
		a := db(1, 1.9)
		if d := db(3, 3.9) - a; math.Abs(d+6) > 0.3 {
			t.Errorf("%q: the second section is %.2f dB from the first, want -6", send, d)
		}
		if d := db(5, 5.9) - a; math.Abs(d-3) > 0.3 {
			t.Errorf("%q: the third is %.2f dB, want +3", send, d)
		}
	}
}
