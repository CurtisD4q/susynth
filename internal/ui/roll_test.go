package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/synth"
	"time"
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
	if fmt.Sprint(l.lanes) != "[bd cym]" || l.pitchRows != 18 { // the drums follow the notes with no rule between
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

// The steady clock runs with the wall clock between the engine's uneven
// readings, never goes back, and jumps only when they are far apart.
func TestRollClockIsSteady(t *testing.T) {
	var c rollClock
	t0 := time.Unix(1000, 0)
	last := c.at(t0, 48000)
	// the engine's clock comes in 10 ms blocks with a wobble; frames at 60 Hz
	for i := 1; i <= 600; i++ {
		at := t0.Add(time.Duration(i) * time.Second / 60)
		exact := 48000 + float64(i)*800
		eng := int64(exact/480)*480 + int64((i*37)%240-120)
		got := c.at(at, eng)
		if step := got - last; step < 0 || step > 1600 {
			t.Fatalf("frame %d: the clock moved %v samples, want a steady 800 or so", i, step)
		}
		if d := got - exact; i > 120 && (d < -700 || d > 700) {
			t.Fatalf("frame %d: %v samples from the engine's time", i, d)
		}
		last = got
	}
	// a stop and a start somewhere else: it goes there at once
	if got := c.at(t0.Add(11*time.Second), 48000); got != 48000 {
		t.Errorf("after a jump the clock is at %v, want 48000", got)
	}
}

// One scale places bars and notes, by eighths of a cell, or by whole
// cells with steps.
func TestRollScale(t *testing.T) {
	sc := rollScale{nowCol: 10, cpb: 4, beat: 2}
	for beat, want := range map[float64]int{2: 80, 3: 112, 2.5: 96, 1.96875: 79, 4: 144} {
		if got := sc.at(beat); got != want {
			t.Errorf("beat %v at %d, want %d", beat, got, want)
		}
	}
	sc.steps = true
	for beat, want := range map[float64]int{2.5: 96, 2.53125: 96, 1.96875: 72} {
		if got := sc.at(beat); got != want {
			t.Errorf("steps: beat %v at %d, want %d", beat, got, want)
		}
	}
}

// eighths are the blocks that fill a cell from its left edge, by eighths.
var eighths = [...]rune{' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉', '█'}

// edge8 is where colour col begins on row y of the roll, in eighths of a
// cell, reading the part blocks back: the last such place at or before
// upTo (-1: none).
func edge8(f *frame, y int, col int32, upTo int) int {
	idx := func(r rune) int {
		for i, e := range eighths {
			if e == r {
				return i
			}
		}
		return -1
	}
	found, in := -1, false
	for x := 5; x < f.w; x++ {
		c, _ := f.at(x, y)
		i, e := idx(c.r), -1
		switch {
		case i < 1:
		case c.r == '█' && c.s.fg == col:
			e = (x - 5) * 8
		case c.s.rev && c.s.fg == col, c.s.bg == col:
			e = (x-5)*8 + i
		}
		if e >= 0 && !in && e <= upTo {
			found = e
		}
		in = i >= 1 && (c.s.fg == col || c.s.bg == col)
	}
	return found
}

// As the roll scrolls, a note slides an eighth of a cell at a time, and
// one that starts on a bar always begins in its bar line's cell.
func TestRollBarAndNoteMoveTogether(t *testing.T) {
	for _, steps := range []bool{false, true} {
		a := layoutApp(t, "default", pagePlay)
		a.cfg.RollSteps = steps
		a.eng.Play()
		a.eng.ThreadStarted("lead", true)
		spb := int64(a.eng.Roll(1, 1).SamplesPerBeat)
		// a note a beat long, on the bar at beat 4
		a.eng.Schedule(engine.Hit{At: 4 * spb, Track: "lead", Word: "62", Gate: int(spb), Params: synth.Params{Gain: 0.1, Wave: "saw", Note: 62}})
		a.eng.Render(int(3 * spb))
		noteCol := int32(-1)
		for _, tr := range a.eng.Snapshot().Tracks {
			if tr.Name == "lead" {
				noteCol = a.th.loopColour(tr.ID)
			}
		}
		last, moved := -1, 0
		for i := 0; i < 700; i++ {
			a.eng.Render(int(spb / 160)) // a fifth of an eighth of a cell
			f := newFrame(60, 20, a.th.Base)
			a.drawRoll(f, 0, 0, 60, 20, a.eng.Snapshot())
			bar, note, barRow := -1, -1, -1
			for y := 1; y < 18; y++ {
				if e := edge8(f, y, noteCol, 1<<30); e >= 0 {
					note = e
				} else if c, _ := f.at(5, y); c.r != '▔' {
					barRow = y
				}
			}
			if note >= 0 { // the bar line the note is on: the last at or before it
				for x := 5; x <= 5+note/8 && x < f.w; x++ {
					if c, _ := f.at(x, barRow); c.r == '┇' {
						bar = (x - 5) * 8
					}
				}
			}
			// the "now" line is at column 42 of the roll's 55: three beats
			// of four columns in from the right
			if bar <= 8 || note < 0 || (note > 41*8 && note < 44*8) {
				last = -1
				continue // not yet in view, leaving it, or under the "now" line
			}
			if note/8*8 != bar || (steps && note != bar) {
				t.Fatalf("steps %v, frame %d: the note begins at %d eighths, and its bar line is in the cell at %d", steps, i, note, bar)
			}
			if d := last - bar; last >= 0 && (d < 0 || d > 8) {
				t.Fatalf("frame %d: the bar went from %d to %d eighths", i, last, bar)
			} else if last >= 0 {
				moved += d
			}
			last = bar
		}
		if moved < 60 {
			t.Errorf("steps %v: the bar moved only %d eighths while in view", steps, moved)
		}
	}
}

// tone darkens a loop's colour on a dark page and pales it on a light one.
func TestTone(t *testing.T) {
	c := rgb([3]int{200, 100, 50})
	if got := tone(c, 0.5, false); got != rgb([3]int{100, 50, 25}) {
		t.Errorf("dark page: %x", got)
	}
	if got := tone(c, 0.5, true); got != rgb([3]int{227, 177, 152}) {
		t.Errorf("light page: %x", got)
	}
	// one of xterm's 256: 214 is 255, 175, 0, and grey 240 is 88
	if got := tone(214, 0.5, false); got != rgb([3]int{127, 87, 0}) {
		t.Errorf("xterm 214: %x", got)
	}
	if got := tone(240, 0.5, false); got != rgb([3]int{44, 44, 44}) {
		t.Errorf("a grey: %x", got)
	}
}

// Each row is named by its lowest note, so the names step evenly: at three
// semitones a row, c, a, fs, eb, then c again.
func TestRollRowNamesStepEvenly(t *testing.T) {
	a := layoutApp(t, "default", pagePlay)
	a.eng.Play()
	a.eng.ThreadStarted("lead", true)
	for i, p := range []float64{48, 83} { // c3 and b5: three octaves
		a.eng.Schedule(engine.Hit{At: int64(i) * 4800, Track: "lead", Word: "60", Gate: 2400, Params: synth.Params{Gain: 0.1, Wave: "saw", Note: p}})
	}
	a.eng.Render(12000)
	f := newFrame(40, 14, a.th.Base)
	a.drawRoll(f, 0, 0, 40, 14, a.eng.Snapshot())
	var names []string
	for y := 1; y < 13; y++ {
		row := ""
		for x := 0; x < 4; x++ {
			c, _ := f.at(x, y)
			if c.r != 0 && c.r != ' ' {
				row += string(c.r)
			}
		}
		names = append(names, row)
	}
	if got := strings.Join(names, " "); got != "a5 fs5 eb5 c5 a4 fs4 eb4 c4 a3 fs3 eb3 c3" {
		t.Errorf("row names: %s", got)
	}
}

// at is the cell at x, y, if it is on the frame.
func (f *frame) at(x, y int) (cell, bool) {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return cell{}, false
	}
	return f.cells[y*f.w+x], true
}

// rollLayout lays the roll out from what the loops have played (span), so
// it stays put as notes come and go from view, and from the notes in view,
// which it always has room for. The pitches shown are whole octaves, C to
// B, so a melody that moves about within them moves nothing else.
func rollLayout(span engine.RollSpan, notes []engine.RollNote, rows int) rollLay {
	return rollLayoutFor(span, notes, rows, false)
}
