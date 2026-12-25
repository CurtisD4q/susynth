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
