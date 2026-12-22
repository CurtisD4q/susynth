package ui

import (
	"strings"
	"testing"
)

const stepSet = "// bpm 120\nbass: seq 36 _ 39 _60_62 >> sawsynth 0.01 0.3 >> mul 0.3\nhats: seq 60 _ >> hh 0.1\n// chords Gm\n// keys follows roots\nkeys: seq 60 >> sawsynth 0.1 1 >> mul 0.1\n"

// Enter on a track goes into its steps; each key there rewrites the
// chain's seq, or its vel, len or slide line, and ^Z takes it back.
func TestStepsInTracks(t *testing.T) {
	a := chooseApp(t)
	a.ed.SetText(stepSet)
	a.ed.row = 1
	press(a, altKey('c'))
	v := a.eng.Snapshot()
	if got := v.Tracks[a.chosen(v)].Name; got != "bass" {
		t.Fatalf("on %q", got)
	}
	press(a, key{kind: kEnter})
	if !a.tp.steps || !a.tp.focus {
		t.Fatal("Enter does not go into the steps")
	}
	shown := strings.Join(a.drawText(120, 32), "\n")
	for _, w := range []string{"STEPS  bass", "step 1 of 4", "C2", "D#2", "≡", "+ - level"} {
		if !strings.Contains(shown, w) {
			t.Errorf("no %q in\n%s", w, shown)
		}
	}
	line := func(n int) string { return a.ed.Line(n) }
	right, up, down := key{kind: kRight}, key{kind: kUp}, key{kind: kDown}
	press(a, up, key{kind: kUp, shift: true})
	if !strings.HasPrefix(line(1), "bass: seq 49 _ 39") {
		t.Errorf("up, then an octave: %q", line(1))
	}
	was := a.ed.Text()
	press(a, right, rk(' '))
	if !strings.HasPrefix(line(1), "bass: seq 49 49 39") {
		t.Errorf("a note on a rest starts from the one before: %q", line(1))
	}
	if !a.ed.Undo() || a.ed.Text() != was {
		t.Error("one ^Z does not take the note back")
	}
	press(a, right, down, rk('x'))
	if !strings.HasPrefix(line(1), "bass: seq 49 _ _ _60_62") {
		t.Errorf("down, then x: %q", line(1))
	}
	press(a, right, up)
	if !strings.Contains(lastSaid(a), "several notes") || !strings.Contains(line(1), "_60_62") {
		t.Errorf("a step of several notes is changed: %q, said %q", line(1), lastSaid(a))
	}
	// its level, its length and its slide are lines about the chain
	press(a, key{kind: kHome}, rk('+'), rk('.'), rk('g'))
	text := a.ed.Text()
	for _, w := range []string{"// bass vel 108 - -\n", "// bass len 0.5 - -\n", "// bass slide 0.1 notes 1\n"} {
		if !strings.Contains(text, w) {
			t.Errorf("no %q in\n%s\nsaid %q", w, text, lastSaid(a))
		}
	}
	// a note put on the rest before the others: their lines go with them
	press(a, right, rk(' '), key{kind: kHome})
	for _, w := range []string{"// bass vel 108 - - -\n", "// bass len 0.5 - - -\n", "bass: seq 49 49 _ _60_62"} {
		if !strings.Contains(a.ed.Text(), w) {
			t.Errorf("after a note is put in: no %q in\n%s", w, a.ed.Text())
		}
	}
	press(a, right, rk('x'), key{kind: kHome})
	if !strings.Contains(a.ed.Text(), "// bass vel 108 - -\n") {
		t.Errorf("after it is taken out:\n%s", a.ed.Text())
	}
	// twice the steps, and back; copied to another track
	press(a, rk('}'))
	if !strings.Contains(a.ed.Text(), "bass: seq 49 _ _ _ _ _ __60_ __62_ >>") {
		t.Errorf("doubled:\n%s", a.ed.Text())
	}
	press(a, rk('{'), rk('c'), escKey, down, key{kind: kEnter}, rk('v'))
	if !strings.Contains(a.ed.Text(), "hats: seq 49 _ _ _60_62 >> hh") {
		t.Errorf("pasted:\n%s\nsaid %q", a.ed.Text(), lastSaid(a))
	}
	// a chain whose notes a line of the score gives is shown, locked
	press(a, escKey, down, key{kind: kEnter}, rk(' '))
	if !strings.Contains(lastSaid(a), "locked") || !strings.Contains(a.ed.Text(), "keys: seq 60 >>") {
		t.Errorf("keys: said %q\n%s", lastSaid(a), a.ed.Text())
	}
	press(a, escKey)
	if a.tp.steps || !a.tp.focus {
		t.Errorf("Esc: steps %v focus %v", a.tp.steps, a.tp.focus)
	}
	press(a, rk('p'))
	if a.side != sideChain || a.cp.chain != "keys" {
		t.Errorf("p: side %v chain %q", a.side, a.cp.chain)
	}
}
