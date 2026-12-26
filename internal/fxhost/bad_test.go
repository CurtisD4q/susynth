package fxhost

import (
	"strings"
	"testing"
	"time"
)

func (l *logs) count(part string) int {
	l.Lock()
	defer l.Unlock()
	n := 0
	for _, line := range l.lines {
		if strings.Contains(line, part) {
			n++
		}
	}
	return n
}

// An effect that gives numbers that are not numbers: the sound goes by it
// unchanged, it is said once with the module's and the effect's name, and
// it is not asked again (the helper here ends if it is). An effect that is
// listed and cannot be made is said once too, and lets the sound by. The
// good effect beside them goes on working.
func TestAnEffectThatGoesWrongInsideABlock(t *testing.T) {
	l := &logs{}
	h, err := Open(Config{Path: badPath, Name: "the bad effects", Wait: 2 * time.Second, Log: l.log})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	in := make([]float32, 512)
	for i := range in {
		in[i] = float32(i%7) / 8
	}
	same := func(out []float32) bool {
		for i := range out {
			if out[i] != in[i] {
				return false
			}
		}
		return true
	}
	for _, name := range []string{"bad_nan", "bad_inf"} {
		u := h.New(name, 48000, nil)
		if u == nil {
			t.Fatalf("%s is not made", name)
		}
		for block := 0; block < 5; block++ {
			out := make([]float32, len(in))
			u.Process(out, in)
			if !same(out) {
				t.Fatalf("%s, block %d: the sound does not go by unchanged", name, block)
			}
		}
		if n := l.count("the bad effects: " + name + " gave what is not sound"); n != 1 {
			t.Errorf("%s is said %d times, not once: %q", name, n, l.lines)
		}
	}
	none := h.New("bad_none", 48000, nil)
	if none == nil {
		t.Fatal("an effect that is listed and not made gives nothing to hold")
	}
	for block := 0; block < 3; block++ {
		out := make([]float32, len(in))
		none.Process(out, in)
		if !same(out) {
			t.Fatal("bad_none: the sound does not go by unchanged")
		}
	}
	if n := l.count("the bad effects: bad_none is one of its effects and it did not make it"); n != 1 {
		t.Errorf("bad_none is said %d times, not once: %q", n, l.lines)
	}
	h.New("bad_none", 48000, nil) // asked for again: not said again so soon
	if n := l.count("the bad effects: bad_none is one of its effects and it did not make it"); n != 1 {
		t.Errorf("bad_none, asked for twice, is said %d times: %q", n, l.lines)
	}
	// the helper's own words come by another way than its answers
	for end := time.Now().Add(20 * time.Second); l.count("no room for bad_none") == 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if n := l.count("the bad effects: no room for bad_none, [31m now"); n != 1 {
		t.Errorf("why bad_none was not made is said %d times, not once: %q", n, l.lines)
	}
	if h.New("no_such", 48000, nil) != nil {
		t.Error("a name the helper does not list is an effect")
	}
	good := h.New("good_half", 48000, nil)
	if good == nil {
		t.Fatal("good_half is not made")
	}
	out := make([]float32, len(in))
	good.Process(out, in)
	for i := range out {
		if out[i] != in[i]/2 {
			t.Fatalf("after the bad ones, good_half gives %v for %v", out[i], in[i])
		}
	}
	if l.has("stopped") || l.has("did not answer") {
		t.Errorf("the helper was asked again, or stopped: %q", l.lines)
	}
}
