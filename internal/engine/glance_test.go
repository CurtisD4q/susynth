package engine

import (
	"testing"
	"time"
)

// A drawing does not wait for the render: while that has the engine's
// lock, it is given what it was given a moment ago. With the lock free, or
// with nothing playing, or nothing given lately, it is given what is so now.
func TestAGlanceDoesNotWaitForTheRender(t *testing.T) {
	e := New()
	e.SetBPM(90)
	if v := e.Glance(); v.BPM != 90 || v.Playing {
		t.Fatalf("with the lock free: %+v", v)
	}
	e.mu.Lock()
	e.playing = true
	e.mu.Unlock()
	if !e.Glance().Playing {
		t.Fatal("it is not of now")
	}
	e.GlanceLit(0.1)

	hold := func() {
		e.mu.Lock() // as a render does
		e.bpm = 120
	}
	hold()
	got := make(chan View, 1)
	go func() {
		e.GlanceLit(0.1)
		e.RecordingFailed()
		e.FadeDone()
		got <- e.Glance()
	}()
	select {
	case v := <-got:
		if v.BPM != 90 {
			t.Errorf("while the render has the lock it says %v bpm", v.BPM)
		}
	case <-time.After(5 * time.Second):
		t.Error("it waited for the render")
	}
	e.mu.Unlock()
	if v := e.Glance(); v.BPM != 120 {
		t.Errorf("after the render it says %v bpm", v.BPM)
	}

	// what is too old is not given: it waits
	e.glanced.viewAt = time.Now().Add(-2 * staleMost)
	hold()
	go func() { got <- e.Glance() }()
	select {
	case <-got:
		t.Error("it gave what was too old")
	case <-time.After(20 * time.Millisecond):
	}
	e.mu.Unlock()
	<-got
}

// What a glance gives is the taker's own list.
func TestAGlancesTracksAreItsTakers(t *testing.T) {
	e := New()
	e.glanced.view = View{Playing: true, Tracks: []TrackView{{Name: "a"}, {Name: "b"}}}
	e.glanced.viewAt = time.Now().Add(time.Hour)
	e.mu.Lock()
	v := e.Glance()
	v.Tracks[0].Name = "changed"
	if w := e.Glance(); w.Tracks[0].Name != "a" {
		t.Errorf("one taker changed another's: %v", w.Tracks[0].Name)
	}
	e.mu.Unlock()
}
