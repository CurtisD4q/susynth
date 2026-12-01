package ui

import (
	"fmt"
	"testing"

	"github.com/susynth/susynth/internal/engine"
)

func note(p float64) engine.RollNote { return engine.RollNote{Note: p} }
func layText(l rollLay) string {
	return fmt.Sprintf("%v %d-%d step %d rows %d lanes %v", l.pitched, l.lo, l.hi, l.step, l.pitchRows, l.lanes)
}
func drum(d string) engine.RollNote { return engine.RollNote{Drum: d} }

// The roll is laid out from what has been played: as notes scroll out of
// view and others in, nothing moves.
func TestRollLayoutStaysPut(t *testing.T) {
	var span engine.RollSpan
	for _, n := range []engine.RollNote{note(60), note(67), note(74), drum("bd"), drum("cym")} {
		span.Add(n)
	}
	first := rollLayout(span, []engine.RollNote{note(60), drum("bd")}, 30)
	for _, view := range [][]engine.RollNote{
		{note(74), drum("cym")}, // the high note and the crash in view
		{drum("bd")},            // only the kick: no pitched note in view
		{note(64)},              // only a middle note
		nil,                     // a bar's rest
	} {
		if got := rollLayout(span, view, 30); layText(got) != layText(first) {
			t.Errorf("with %v in view:\n got %s\nwant %s", view, layText(got), layText(first))
		}
	}
}

// The pitches shown are whole octaves, C to B: notes that move within an
// octave move nothing, and one in a new octave adds that octave.
func TestRollLayoutWholeOctaves(t *testing.T) {
	var span engine.RollSpan
	span.Add(note(62)) // D4
	span.Add(note(69)) // A4
	l := rollLayout(span, nil, 12)
	if l.lo != 60 || l.hi != 71 || l.step != 1 {
		t.Errorf("D4 to A4 in 12 rows: %s, want C4 to B4", layText(l))
	}
	span.Add(note(71)) // B4: still the same octave
	if again := rollLayout(span, nil, 12); layText(again) != layText(l) {
		t.Errorf("a note in the same octave moved it: %s", layText(again))
	}
	l2 := rollLayout(span, []engine.RollNote{note(73)}, 24) // C#5 in view, not yet in the record
	if l2.lo != 60 || l2.hi != 83 {
		t.Errorf("C#5 should add the octave above: %s", layText(l2))
	}
	// more octaves than rows: semitones share rows, C1 to B7 all shown
	span.Add(note(30))
	span.Add(note(95))
	l3 := rollLayout(span, nil, 20)
	if l3.step < 2 || l3.lo > 24 || l3.hi < 95 || (l3.hi-l3.lo+1)/l3.step > 20 {
		t.Errorf("a wide range in 20 rows: %s", layText(l3))
	}
}

// Drum lanes come from what has been played, in a fixed order, and the
// space between notes and drums does not change when one or the other is
// out of view.
func TestRollLayoutLanes(t *testing.T) {
	var span engine.RollSpan
	span.Add(drum("cym"))
	span.Add(drum("bd"))
	span.Add(note(60))
	l := rollLayout(span, nil, 20)
	if fmt.Sprint(l.lanes) != "[bd cym]" || l.pitchRows != 17 {
		t.Errorf("lanes: %s", layText(l))
	}
	if empty := rollLayout(engine.RollSpan{}, nil, 20); empty.pitched || len(empty.lanes) != 0 {
		t.Errorf("nothing played: %s", layText(empty))
	}
}

// A row covers a number of semitones that divides an octave, so every C
// starts a row: the bright C labels and the rule at the top of their rows
// then fall on a row edge however far the roll is squeezed.
func TestRollLayoutRowsHoldWholeOctaves(t *testing.T) {
	for rows := 3; rows <= 40; rows++ {
		var span engine.RollSpan
		span.Add(note(21))
		span.Add(note(108))
		l := rollLayout(span, nil, rows)
		if 12%l.step != 0 {
			t.Errorf("%d rows: %d semitones a row does not divide an octave", rows, l.step)
		}
		if l.lo%12 != 0 && l.step < 12 && (l.hi-l.lo+1)/l.step >= 12/l.step {
			// spare rows may shift the range, but only by whole rows
			if l.lo%l.step != 0 {
				t.Errorf("%d rows: lo %d is not on a row edge", rows, l.lo)
			}
		}
		for p := l.lo; p <= l.hi; p++ {
			if p%12 == 0 && (p-l.lo)%l.step != 0 {
				t.Errorf("%d rows: C at %d falls inside a row (lo %d, step %d)", rows, p, l.lo, l.step)
			}
		}
	}
}
