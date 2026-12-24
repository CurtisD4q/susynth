package plughost

import (
	"github.com/CurtisD4q/susynth/kit/beside"
	"sync/atomic"
	"testing"
	"time"
)

func TestFastSeq(t *testing.T) {
	for _, c := range []struct {
		line []string
		seq  uint32
		ok   bool
	}{
		{[]string{"tick", "1", "480", "n,1,60,1,0;", "q7"}, 7, true},
		{[]string{"tick", "1", "480", "", "k", "q4000000000"}, 4000000000, true},
		{[]string{"tick", "1", "480", ""}, 0, false},
		{[]string{"tick", "1", "480", "", "k"}, 0, false},
		{[]string{"note", "1", "on", "60", "q7"}, 0, false},
	} {
		if seq, ok := fastSeq(c.line); seq != c.seq || ok != c.ok {
			t.Errorf("%q: block %d %v, want %d %v", c.line, seq, ok, c.seq, c.ok)
		}
	}
}

// The render is woken the moment the helper finishes its block, is told
// how it went, gives up when the time is up, and when the helper dies.
func TestAwaitABlock(t *testing.T) {
	if !beside.Fast {
		t.Skip("this system answers blocks with a line of text")
	}
	var done, status uint32
	var gone atomic.Bool
	go func() {
		time.Sleep(20 * time.Millisecond)
		beside.Finish(&done, &status, 3, ackRefused)
	}()
	began := time.Now()
	fin, how := beside.Await(&done, &status, 3, began.Add(5*time.Second), &gone)
	if took := time.Since(began); !fin || how != ackRefused || took < 15*time.Millisecond || took > 2*time.Second {
		t.Fatalf("finished %v, went %d, after %v: want true, %d, about 20ms", fin, how, took, ackRefused)
	}
	if fin, _ := beside.Await(&done, &status, 4, time.Now().Add(30*time.Millisecond), &gone); fin {
		t.Fatal("a block never made was finished")
	}
	go func() { time.Sleep(10 * time.Millisecond); gone.Store(true) }()
	began = time.Now()
	if fin, _ := beside.Await(&done, &status, 4, began.Add(5*time.Second), &gone); fin || time.Since(began) > time.Second {
		t.Fatalf("a dead helper was waited for %v", time.Since(began))
	}
}

// Where a block's answer is lines, a delay the plug-in found out late
// comes along with it.
func TestLateLineKeepsTheDelay(t *testing.T) {
	p := &plug{}
	p.lateLine([]string{"audio\tAAAA", "latency\t240"})
	if got := p.latency.Load(); got != 240 {
		t.Fatalf("delay %d, want 240", got)
	}
	p.lateLine([]string{"latency\t-5"})
	if got := p.latency.Load(); got != 0 {
		t.Fatalf("delay %d, want 0", got)
	}
}
