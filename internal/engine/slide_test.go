package engine

import "testing"

// The plug-ins' host can go while a note slides on one: the slide ends.
func TestASlideWithoutItsHost(t *testing.T) {
	e := New()
	e.Play()
	e.bends = []bend{{name: "Surge XT", key: 60, by: -7, frames: 24000}}
	e.runBends(256) // no host, or one that bends nothing
	if len(e.bends) != 0 {
		t.Errorf("%d slides are kept", len(e.bends))
	}
	e.bends = []bend{{name: "Surge XT", key: 60, by: -7, at: 1 << 40, frames: 24000}}
	e.Stop()
	if len(e.bends) != 0 {
		t.Error("a slide outlives Stop")
	}
}
