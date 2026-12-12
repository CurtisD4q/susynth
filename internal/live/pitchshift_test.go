package live

import (
	"math"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/audiotest"
	"github.com/susynth/susynth-sonicpi/internal/engine"
)

// A render shifts pitch at the high quality (quality: 1 unless the code
// says), and its 85 ms of delay is made up for: a note through the shifter
// lands as far from a dry note as the code put it.
func TestRenderShiftsPitchCleanlyAndInTime(t *testing.T) {
	code := `
in_thread do
  with_fx :pitch_shift, pitch: 12 do
    sleep 1
    play 60, sustain: 1, release: 0.1
  end
end
in_thread do
  sleep 3
  play 72, sustain: 1, release: 0.1
end
`
	var out []float32
	if _, err := Render(vm(t), engine.New(), code, 5, func(b []float32) error { out = append(out, b...); return nil }); err != nil {
		t.Fatal(err)
	}
	mono := make([]float64, len(out)/2)
	for i := range mono {
		mono[i] = float64(out[2*i] + out[2*i+1])
	}
	first := func(from int) int { // the first sample loud enough to be the note
		for i := from; i < len(mono); i++ {
			if math.Abs(mono[i]) > 0.01 {
				return i
			}
		}
		return -1
	}
	a := first(0)
	b := first(a + 48000*3/2)
	if a < 0 || b < 0 {
		t.Fatalf("notes not found: %d %d", a, b)
	}
	if gap := float64(b-a) / 48; math.Abs(gap-2000) > 5 {
		t.Errorf("the shifted note and the dry one are %.1f ms apart, want 2000", gap)
	}
	seg := mono[a+12000 : a+12000+32768]
	if c := audiotest.Inharmonic(seg, 48000, 523.25, 20000); c < 60 {
		t.Errorf("the shifted note: the rest only %.0f dB under it (the grains, not the high quality?)", c)
	}
}
