package ui

import "testing"

// A frame of the Play page with six loops playing, as drawn 30 times a
// second: the Tracks pane, and the piano roll.
func BenchmarkFrameTracks(b *testing.B) { benchFrame(b, sideTracks) }
func BenchmarkFrameRoll(b *testing.B)   { benchFrame(b, sideRoll) }

func benchFrame(b *testing.B, side sidePane) {
	a := layoutApp(&testing.T{}, "default", pagePlay)
	busyDesk(a)
	a.side = side
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.drawText(120, 36)
	}
}

// Snapshot holds the engine's lock, which the audio thread also needs.
func BenchmarkSnapshot(b *testing.B) {
	a := layoutApp(&testing.T{}, "default", pagePlay)
	busyDesk(a)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.eng.Snapshot()
	}
}
