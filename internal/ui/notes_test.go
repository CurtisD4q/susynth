package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

func typeLine(a *App, text string) {
	for _, r := range text {
		a.handleKey(key{kind: kRune, r: r})
	}
	a.handleKey(key{kind: kEnter})
}

func notesApp() *App {
	a := testApp()
	a.ed = newEditor("// bpm 120\nkick: seq 60 60 >> bd 0.3\nbass: seq 36 _ 39 _ >> sawsynth 0.01 0.2\n  >> mul 0.3\nlead: seq 72 74 >> squsynth 0.01 0.1\n")
	a.lineSnap = a.ed.Lines()
	return a
}

// Alt+y asks for a chord and writes it as chains at the end of the set;
// with the cursor among a seq's notes, it types the notes there.
func TestAltYWritesAChord(t *testing.T) {
	a := notesApp()
	altY := key{kind: kRune, r: 'y', alt: true}
	a.handleKey(altY)
	if a.prompt == nil || a.prompt.kind != "chord" {
		t.Fatalf("no question: %+v", a.prompt)
	}
	typeLine(a, "Am F")
	text := a.ed.Text()
	for _, w := range []string{"\n\n// Am  F\n", "~chordsv1: speed 0.5000 >> seq 57 53 >> sawsynth", "~chordsv3: speed 0.5000 >> seq 64 60 >>", "chords: mix ~chordsv1 ~chordsv2 ~chordsv3 >>"} {
		if !strings.Contains(text, w) {
			t.Errorf("no %q in\n%s", w, text)
		}
	}
	if ms := glicoltest.Mistakes(text); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	if a.ed.row != len(a.ed.lines)-1 || !said(a, "is at the end of the set, as the chain chords") {
		t.Errorf("cursor on row %d of %d; said %q", a.ed.row, len(a.ed.lines), lastSaid(a))
	}
	// a second is given a name of its own, and one ^Z takes it back
	a.handleKey(altY)
	typeLine(a, "Cm7 @2")
	if !strings.Contains(a.ed.Text(), "chordsb: mix ~chordsbv1 ~chordsbv2 ~chordsbv3 ~chordsbv4") || !strings.Contains(a.ed.Text(), "~chordsbv1: seq 36 >>") {
		t.Errorf("the second:\n%s", a.ed.Text())
	}
	if !a.ed.Undo() || a.ed.Text() != text {
		t.Error("one undo does not take the second chord back")
	}

	// among a seq's notes: an arpeggio, where the cursor is
	a = notesApp()
	a.ed.row, a.ed.col = 2, len("bass: seq 36 _")
	a.handleKey(altY)
	typeLine(a, "C")
	if got := a.ed.Line(2); got != "bass: seq 36 _ 48 52 55 39 _ >> sawsynth 0.01 0.2" {
		t.Errorf("the arpeggio: %q", got)
	}
	if a.ed.row != 2 || a.ed.col != len("bass: seq 36 _ 48 52 55") {
		t.Errorf("the cursor is at %d:%d", a.ed.row, a.ed.col)
	}
	if len(a.ed.lines) != 5 {
		t.Errorf("lines were added: %d", len(a.ed.lines))
	}

	// a scale, away from a seq: a chain that runs up it
	a.ed.row, a.ed.col = 0, 0
	a.handleKey(altY)
	typeLine(a, "d dorian")
	if !strings.Contains(a.ed.Text(), "// D dorian: D E F G A B C\nscale: seq 62 64 65 67 69 71 72 74 >> sawsynth") {
		t.Errorf("the scale:\n%s", a.ed.Text())
	}

	// what is no chord changes nothing, and says why
	before := a.ed.Text()
	a.handleKey(altY)
	typeLine(a, "Hm")
	if a.ed.Text() != before || !said(a, "does not begin with a note") {
		t.Errorf("Hm: %q", lastSaid(a))
	}
	a.handleKey(altY)
	a.handleKey(key{kind: kEsc})
	if a.ed.Text() != before || a.prompt != nil {
		t.Error("Esc did not close the question")
	}
}

// Alt+U and Alt+D move the notes of the cursor's chain, or of the chains
// of the selected lines, and the selection stays to go on from.
func TestAltUAndAltDTranspose(t *testing.T) {
	a := notesApp()
	up, down := key{kind: kRune, r: 'U', alt: true}, key{kind: kRune, r: 'D', alt: true}
	start := a.ed.Text()
	a.ed.row, a.ed.col = 3, 4 // the bass's second line
	a.handleKey(up)
	a.handleKey(up)
	if got := a.ed.Line(2); got != "bass: seq 38 _ 41 _ >> sawsynth 0.01 0.2" {
		t.Errorf("the bass up two: %q", got)
	}
	if a.ed.row != 3 || a.ed.col != 4 || !said(a, "bass: 2 notes up a semitone") {
		t.Errorf("cursor %d:%d, said %q", a.ed.row, a.ed.col, lastSaid(a))
	}
	if a.ed.Line(1) != "kick: seq 60 60 >> bd 0.3" || a.ed.Line(4) != "lead: seq 72 74 >> squsynth 0.01 0.1" {
		t.Error("other chains moved")
	}
	if !a.ed.Undo() || a.ed.Text() != start {
		t.Errorf("one undo takes both back:\n%s", a.ed.Text())
	}

	// a selection over the kick, the bass and the lead: the drum stays
	a.ed.row, a.ed.col = 1, 3
	a.ed.Mark()
	a.ed.row, a.ed.col = 4, 6
	for range 3 {
		a.handleKey(down)
	}
	want := "// bpm 120\nkick: seq 60 60 >> bd 0.3\nbass: seq 33 _ 36 _ >> sawsynth 0.01 0.2\n  >> mul 0.3\nlead: seq 69 71 >> squsynth 0.01 0.1\n"
	if a.ed.Text() != want {
		t.Errorf("the selection down three:\n%s", a.ed.Text())
	}
	if _, _, ok := a.ed.Selection(); !ok || a.ed.row != 4 {
		t.Error("the selection was lost")
	}

	// nothing to move
	a.ed.Unmark()
	a.ed.row = 1
	a.handleKey(up)
	if a.ed.Text() != want || !said(a, "kick plays a drum") {
		t.Errorf("the kick: %q", lastSaid(a))
	}
	a.ed.row = 0
	a.handleKey(up)
	if a.ed.Text() != want || !said(a, "no chain here to transpose") {
		t.Errorf("a comment: %q", lastSaid(a))
	}
}

// Alt+G has the notes selected slide, and one ^Z takes the line back.
func TestAltGSlidesTheNotes(t *testing.T) {
	a := notesApp()
	was := a.ed.Text()
	altG := key{kind: kRune, r: 'G', alt: true}
	a.ed.row, a.ed.col = 2, len("bass: seq 36 _ ")
	a.ed.anchor, a.ed.selecting = pos{2, a.ed.col}, true
	a.ed.col += len("39")
	a.handleKey(altG)
	if !strings.Contains(a.ed.Text(), "// bass slide 0.1 notes 2\nbass: seq") {
		t.Errorf("no slide line:\n%s\n%s", a.ed.Text(), lastSaid(a))
	}
	if !a.ed.Undo() || a.ed.Text() != was {
		t.Error("one undo does not take it back")
	}
}
