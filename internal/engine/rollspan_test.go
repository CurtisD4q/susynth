package engine

import (
	"fmt"
	"sort"
	"testing"

	"github.com/susynth/susynth-glicol/internal/synth"
)

func spanText(s RollSpan) string {
	var drums []string
	for d := range s.Drums {
		drums = append(drums, d)
	}
	sort.Strings(drums)
	if !s.Pitched {
		return fmt.Sprintf("- %v", drums)
	}
	return fmt.Sprintf("%d-%d %v", s.Lo, s.Hi, drums)
}

// The roll's record keeps what the loops have played after it scrolls out
// of view, drops a loop that has stopped, starts again when the set is run
// as a whole, and goes with a loop that is renamed.
func TestRollSpan(t *testing.T) {
	e := New()
	e.SetBPM(60) //: one beat = 48000 frames
	e.Play()
	e.ThreadStarted("melody", true)
	e.ThreadStarted("drums", true)
	tone := func(at int64, n float64) Hit {
		return Hit{At: at, Track: "melody", Word: "60", Gate: 4800, Params: synth.Params{Gain: 1, Wave: "saw", Note: n}}
	}
	e.Schedule(tone(4800, 72), hit(9600, "drums", "bd"), hit(14400, "drums", "cym"), tone(19200, 55))
	for i := 0; i < 10; i++ {
		e.Render(4800)
	}
	if got := spanText(e.Roll(1, 1).Span); got != "55-72 [bd cym]" {
		t.Fatalf("after the first notes: %s", got)
	}
	// long after, with only a kick and a middle note playing, the record
	// is as it was: nothing has stopped and the set was not run again
	at := int64(10 * 48000)
	e.Schedule(tone(at, 64), hit(at, "drums", "bd"))
	for i := 0; i < 110; i++ {
		e.Render(4800)
	}
	rv := e.Roll(1, 1)
	if got := spanText(rv.Span); got != "55-72 [bd cym]" {
		t.Errorf("once the first notes are out of view: %s", got)
	}
	for _, n := range rv.Notes {
		if n.Note == 72 || n.Drum == "cym" {
			t.Fatalf("the first notes should be out of view: %+v", n)
		}
	}
	// run as a whole: the record starts again from what still sounds
	held := tone(int64(12*48000)+2400, 62) // still sounding when the set is run again
	held.Gate = 48000
	e.Schedule(held)
	for i := 0; i < 9; i++ {
		e.Render(4800)
	}
	e.ResetRollSpans()
	if got := spanText(e.Roll(1, 1).Span); got != "62-62 []" {
		t.Errorf("after a run of the whole set: %s", got)
	}
	// renamed (a set mixed in turns the old one's loops into old ones)
	e.RenameTrack("melody", "old:melody")
	if got := spanText(e.Roll(1, 1).Span); got != "62-62 []" {
		t.Errorf("after a rename: %s", got)
	}
	// a loop that stops and goes quiet leaves the record
	e.ThreadEnded("old:melody")
	for i := 0; i < 60; i++ {
		e.Render(4800)
	}
	if got := spanText(e.Roll(1, 1).Span); got != "- []" {
		t.Errorf("after the loop stopped: %s", got)
	}
	e.Hush()
	if !e.Roll(1, 1).Span.Empty() {
		t.Error("stop should clear the record")
	}
}

// A rest is no note: queued or played, it must not pull the roll's range
// down to note 0 (it did, every time one was about to come up).
func TestRollSkipsRests(t *testing.T) {
	e := New()
	e.Play()
	e.ThreadStarted("melody", true)
	rest := Hit{At: 24000, Track: "melody", Gate: 4800, Params: synth.Params{Gain: 1, Wave: "saw"}}
	e.Schedule(Hit{At: 4800, Track: "melody", Word: "60", Gate: 4800, Params: synth.Params{Gain: 1, Wave: "saw", Note: 60}}, rest)
	e.Render(9600)
	rv := e.Roll(1, 2) // the rest is still queued
	for _, n := range rv.Notes {
		if n.Drum == "" && n.Note <= 0 {
			t.Errorf("a queued rest is on the roll: %+v", n)
		}
	}
	for i := 0; i < 10; i++ {
		e.Render(4800)
	}
	if got := spanText(e.Roll(1, 1).Span); got != "60-60 []" {
		t.Errorf("after the rest has played: %s", got)
	}
}

// Notes played end to end on one row take turns at the second shade, so
// the roll can show them apart; a note after a gap is never shaded. The
// shade a queued note is shown in is the one it keeps when it starts.
func TestRollNotesEndToEndAlternate(t *testing.T) {
	e := New()
	e.Play()
	e.ThreadStarted("hats", true)
	spb := int64(60 / e.bpm * SampleRate)
	var hits []Hit
	for i := int64(0); i < 4; i++ { // four sixteenths, then a gap, then one more
		hits = append(hits, Hit{At: spb + i*spb/4, Track: "hats", Word: "hh"})
	}
	hits = append(hits, Hit{At: 3 * spb, Track: "hats", Word: "hh"})
	e.Schedule(hits...)
	alts := func() string {
		s := ""
		for _, n := range e.Roll(8, 8).Notes {
			s += map[bool]string{false: "-", true: "A"}[n.Alt]
		}
		return s
	}
	if got := alts(); got != "-A-A-" {
		t.Fatalf("queued: %s, want -A-A-", got)
	}
	e.Render(int(spb + spb/2)) // two have started, three are queued
	if got := alts(); got != "-A-A-" {
		t.Errorf("part started: %s, want -A-A-", got)
	}
	e.Render(int(3 * spb))
	if got := alts(); got != "-A-A-" {
		t.Errorf("all started: %s, want -A-A-", got)
	}
}
