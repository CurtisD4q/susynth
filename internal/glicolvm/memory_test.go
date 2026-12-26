package glicolvm

import (
	"fmt"
	"strings"
	"testing"
)

// An engine takes so much memory and no more: a set that needs more is an
// error, and one that does not plays.
func TestAnEnginesMemoryIsHeld(t *testing.T) {
	old := maxPages
	defer func() { maxPages = old }()
	maxPages = 1024 // 64 MB
	plates := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "c%d: saw 60 >> plate 0.1 >> mul 0.001\n", i)
		}
		return b.String()
	}
	play := func(code string) error {
		v := start(t)
		err := v.Update(code)
		if err == nil {
			err = v.Read(make([]float32, 2*4800))
		}
		if m := v.Memory(); m > 64<<20 {
			t.Errorf("it takes %d MB", m>>20)
		}
		return err
	}
	if err := play(plates(4)); err != nil {
		t.Errorf("a small set: %v", err)
	}
	if err := play(plates(200)); err == nil {
		t.Error("a set that needs more plays")
	}
}

// Samples that fill an engine's memory: the one too many is refused in
// words, and the engine plays on with those it has.
func TestNoRoomForASample(t *testing.T) {
	old := maxPages
	defer func() { maxPages = old }()
	maxPages = 1024 // 64 MB
	v := start(t)
	long := make([]float32, 2<<20)
	for i := range long {
		long[i] = 0.5
	}
	var err error
	n := 0
	for ; err == nil && n < 20; n++ {
		err = v.AddSample(fmt.Sprintf("s%d", n), long, nil, 48000)
	}
	if err == nil || !strings.Contains(err.Error(), "there is no room for the sound") || strings.Contains(err.Error(), "\n") || n < 3 {
		t.Fatalf("after %d samples of 8 MB: %v", n, err)
	}
	for range 50 { // asked again and again
		if v.AddSample("more", long, nil, 48000) == nil {
			t.Fatal("there is room now")
		}
	}
	out := make([]float32, 2*4800)
	if err := v.Update("o: seq 60 >> sp \\s0"); err != nil {
		t.Fatal(err)
	}
	if err := v.Read(out); err != nil || peak(out) < 0.1 {
		t.Errorf("it does not play on: peak %v, %v", peak(out), err)
	}
}
