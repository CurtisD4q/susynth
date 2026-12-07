package synth

import (
	"math"
	"testing"
)

func BenchmarkZZShaper(b *testing.B) {
	for _, name := range []string{"distortion", "tanh", "krush"} {
		b.Run(name, func(b *testing.B) {
			f := NewFX(name, 48000, nil)
			in, out := make([]float32, 960), make([]float32, 960)
			for i := range in {
				in[i] = float32(0.8 * math.Sin(float64(i)*0.13))
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				f.Process(out, in)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/480, "ns/frame")
		})
	}
}
