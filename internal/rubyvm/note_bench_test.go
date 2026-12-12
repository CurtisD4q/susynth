package rubyvm

import (
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// What one note costs Ruby to make, by kind: each step makes 64 of them.
//
//	go test -run '^$' -bench Note ./internal/rubyvm
func BenchmarkNote(b *testing.B) {
	for _, c := range []struct{ name, note string }{
		{"play", "play 60"},
		{"play_opts", "play 60, amp: 0.5, release: 0.2, cutoff: 90, pan: -0.3"},
		{"synth", "synth :saw, note: 60, amp: 0.5, release: 0.2"},
		{"sample", "sample :bd_haus, rate: 1.5, amp: 0.8"},
		{"play_in_fx", "with_fx(:reverb, mix: 0.4) { play 60 }"},
		{"play_chord", "play chord(:e3, :minor), release: 0.3"},
	} {
		b.Run(c.name, func(b *testing.B) {
			v := vm(b)
			v.SetTables(synth.SynthNames(), synth.SampleTable()) // as susynth-sonicpi does
			v.StopAll()
			code := "live_loop :many do\n  64.times { " + c.note + " }\n  sleep 0.01\nend\n"
			if _, err := v.Run(1, 0, 0, code); err != nil {
				b.Fatal(err)
			}
			t := 0.0
			for range 3 { // past the first pass
				t += 0.01
				v.Advance(t)
			}
			for b.Loop() {
				t += 0.01
				ms, err := v.Advance(t)
				if err != nil {
					b.Fatal(err)
				}
				for _, m := range ms {
					if m.Kind() == "err" {
						b.Fatal(m)
					}
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/64/1000, "µs/note")
			v.StopAll()
		})
	}
}
