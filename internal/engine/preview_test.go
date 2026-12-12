package engine

import (
	"math"
	"testing"
)

// A preview plays once beside the set, as loud as it was made, then ends;
// StopPreview ends it early.
func TestPreviewPlaysOnce(t *testing.T) {
	const n = 480
	tone := make([]float32, n*3/2)
	for i := range tone {
		tone[i] = 0.5 * float32(math.Sin(2*math.Pi*440*float64(i)/SampleRate))
	}
	peaks := func(e *Engine, blocks int) []float32 {
		buf := make([]float32, 2*n)
		var out []float32
		for range blocks {
			e.renderInto(buf)
			var pk float32
			for _, x := range buf {
				pk = max(pk, x, -x)
			}
			out = append(out, pk)
		}
		return out
	}
	e := New()
	e.PlayPreview(tone, tone)
	p := peaks(e, 8)
	if top := max(p[0], p[1], p[2]); top < 0.45 || top > 0.55 {
		t.Errorf("the preview plays at %v, made at 0.5 (%v)", top, p)
	}
	if p[7] > 0.01 {
		t.Errorf("the preview has not ended (%v)", p)
	}
	e = New()
	e.PlayPreview(tone, tone)
	e.StopPreview()
	if p := peaks(e, 4); max(p[0], p[1], p[2], p[3]) > 0.001 {
		t.Errorf("a stopped preview still plays (%v)", p)
	}
}
