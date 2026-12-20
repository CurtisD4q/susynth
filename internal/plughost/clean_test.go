package plughost

import (
	"math"
	"testing"
)

func TestCleanSilencesWhatIsNotSound(t *testing.T) {
	p := &plug{}
	nan := float32(math.NaN())
	buf := []float32{0.5, nan, float32(math.Inf(1)), -0.25, 5000, -5000}
	p.clean(buf)
	want := []float32{0.5, 0, 0, -0.25, 0, 0}
	for i := range want {
		if buf[i] != want[i] {
			t.Errorf("sample %d is %v, want %v", i, buf[i], want[i])
		}
	}
	if p.bad.Load() != 4 || math.Float64frombits(p.badPeak.Load()) != 0.5 {
		t.Errorf("bad %d, peak %v; want 4 and 0.5", p.bad.Load(), math.Float64frombits(p.badPeak.Load()))
	}
}
