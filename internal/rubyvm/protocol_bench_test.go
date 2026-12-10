package rubyvm

import (
	"strings"
	"testing"
	"time"
)

// What the line protocol costs: a round trip that does nothing (ping), a
// step with nothing playing, a step where many notes are said, and, on the
// Go side alone, splitting a note's line.
//
//	go test -run '^$' -bench . ./internal/rubyvm

func BenchmarkPing(b *testing.B) {
	v := vmB(b)
	for b.Loop() {
		if _, err := v.Call("ping", "", 2*time.Second); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAdvanceIdle(b *testing.B) {
	v := vmB(b)
	v.StopAll()
	t := 0.0
	for b.Loop() {
		t += 0.01
		if _, err := v.Advance(t); err != nil {
			b.Fatal(err)
		}
	}
}

// 64 notes a step, each a line: what it costs per line, Ruby's work included.
func BenchmarkAdvanceNotes(b *testing.B) {
	v := vmB(b)
	v.StopAll()
	if _, err := v.Run(1, 0, 0, "live_loop :many do\n  64.times { play 60 }\n  sleep 0.01\nend\n"); err != nil {
		b.Fatal(err)
	}
	t, lines := 0.0, 0
	for b.Loop() {
		t += 0.01
		ms, err := v.Advance(t)
		if err != nil {
			b.Fatal(err)
		}
		lines += len(ms)
	}
	b.ReportMetric(float64(lines)/float64(b.N), "lines/op")
	v.StopAll()
}

func BenchmarkSplitLine(b *testing.B) {
	l := "ev\t0.250000\thats\t13\ts\tdrum_cymbal_closed\tamp=0.38162,pan=0.0,rate=1.0,id=10\t1"
	for b.Loop() {
		_ = Msg(strings.Split(l, "\t"))
	}
}

func vmB(b *testing.B) *VM {
	b.Helper()
	return vm(b)
}
