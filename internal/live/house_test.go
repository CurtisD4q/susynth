package live

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/audiotest"
	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// houseLUFS is the loudness every synth plays at with `play` and amp: 1,
// through the master: beep's.
const houseLUFS = -22.0

// synthLoudness plays C3, C4 and C5 on synth name, each with its own
// defaults, as code would, and gives the loudest moment of each (BS.1770
// momentary maximum) averaged in LUFS.
func synthLoudness(t *testing.T, name string) float64 {
	t.Helper()
	const gap = 5.0 // seconds between notes: long-held defaults ring out
	code := fmt.Sprintf("use_synth :%s\n[48, 60, 72].each { |n| play n; sleep %g }\n", name, gap)
	var out []float32
	if _, err := Render(vm(t), engine.New(), code, 3*gap, func(b []float32) error { out = append(out, b...); return nil }); err != nil {
		t.Fatal(err)
	}
	var sum float64
	seg := int(gap * engine.SampleRate)
	for k := 0; k < 3; k++ {
		l, r := make([]float64, seg), make([]float64, seg)
		for i := range l {
			if j := 2 * (k*seg + i); j+1 < len(out) {
				l[i], r[i] = float64(out[j]), float64(out[j+1])
			}
		}
		sum += audiotest.Loudness(l, r)
	}
	return sum / 3
}

// Every synth is as loud as every other with plain `play` at amp: 1, so
// changing the synth does not change the mix (they spanned 34 LU in a set;
// kalimba was 19 under beep, hoover 15 over). Measured as code plays it,
// with each synth's own defaults, over C3, C4 and C5. The sc808 kit is
// measured as one, so its kick stays over its hats. With HOUSE_PRINT set,
// it prints the dB each wave is out by, to fold into synth's houseLevel.
func TestSynthsAreEvenlyLoud(t *testing.T) {
	if testing.Short() {
		t.Skip("renders every synth")
	}
	byWave := map[string][]float64{}
	var kit []float64
	for _, s := range synth.SonicSynths {
		if strings.HasPrefix(s.Name, "sound_in") || s.Name == "sfz" {
			continue // plays what comes in, or a file
		}
		l := synthLoudness(t, s.Name)
		byWave[s.Wave] = append(byWave[s.Wave], l)
		if strings.HasPrefix(s.Name, "sc808") {
			kit = append(kit, l)
			continue
		}
		if math.Abs(l-houseLUFS) > 0.5 {
			t.Errorf(":%s: %.1f LUFS, want %.0f ± 0.5", s.Name, l, houseLUFS)
		}
	}
	mean := func(x []float64) float64 {
		var s float64
		for _, v := range x {
			s += v
		}
		return s / float64(len(x))
	}
	if k := mean(kit); math.Abs(k-houseLUFS) > 0.5 {
		t.Errorf("the sc808 kit: %.1f LUFS on average, want %.0f ± 0.5", k, houseLUFS)
	}
	if os.Getenv("HOUSE_PRINT") != "" {
		var ws []string
		for w := range byWave {
			ws = append(ws, w)
		}
		sort.Strings(ws)
		for _, w := range ws {
			off := houseLUFS - mean(byWave[w])
			if strings.HasPrefix(w, "sc808") {
				off = houseLUFS - mean(kit)
			}
			fmt.Printf("HOUSE %s %.2f\n", w, off)
		}
	}
}
