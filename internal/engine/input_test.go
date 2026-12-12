package engine

import (
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// constFeed is live input that is a steady level on each side.
type constFeed struct{ l, r float32 }

func (c constFeed) Take(dst []float32) {
	for i := 0; i+1 < len(dst); i += 2 {
		dst[i], dst[i+1] = c.l, c.r
	}
}

func TestSoundInPlaysTheInput(t *testing.T) {
	play := func(word string, feed InputFeed, opt map[string]float64) []float32 {
		e := New()
		e.Play()
		e.SetInput(feed)
		e.ThreadStarted("mic", true)
		h := Hit{At: 100, Track: "mic", Word: "60", Gate: 9600,
			Params: synth.Params{Gain: 1, Wave: word, Release: 0.005, Opt: opt}}
		e.Schedule(h)
		return e.Render(12000)
	}
	mid := 6000 * 2
	st := play("sound_in_stereo", constFeed{0.4, -0.2}, nil)
	if st[mid] <= 0.1 || st[mid+1] >= -0.05 {
		t.Fatalf("stereo: %v %v", st[mid], st[mid+1])
	}
	if r := st[mid] / -st[mid+1]; r < 1.9 || r > 2.1 {
		t.Fatalf("stereo balance %v, want 2", r)
	}
	right := play("sound_in", constFeed{0.4, -0.2}, map[string]float64{"input": 2})
	if right[mid] >= 0 || right[mid] != right[mid+1] {
		t.Fatalf("input: 2 should play the right channel in the middle: %v %v", right[mid], right[mid+1])
	}
	silent := play("sound_in", nil, nil)
	for _, x := range silent {
		if x != 0 {
			t.Fatal("no input should be silence")
		}
	}
	if after := st[11000*2]; after != 0 {
		t.Fatalf("still playing after its gate and release: %v", after)
	}
}
