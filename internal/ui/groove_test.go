package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

func grooveApp() *App {
	a := testApp()
	a.ed = newEditor("// a beat\n// bpm 120\n\nkick: seq 60 60 60 60 >> bd 0.3\nhat: seq 60 61 62 63 >> hh 0.03\nlead: seq 72 _ 74 76 >> squsynth 0.01 0.1\n")
	a.lineSnap = a.ed.Lines()
	return a
}

func ask(a *App, k rune, typed string) {
	a.handleKey(key{kind: kRune, r: k, alt: true})
	if a.prompt == nil {
		return
	}
	a.prompt.buf = []rune(typed)
	a.handleKey(key{kind: kEnter})
}

// Alt+q writes the set's swing and humanise as its comments, offers what
// is there, and takes them out again for none.
func TestAltQWritesTheGroove(t *testing.T) {
	a := grooveApp()
	a.handleKey(key{kind: kRune, r: 'q', alt: true})
	if a.prompt == nil || a.prompt.kind != "groove" || string(a.prompt.buf) != "50 0" {
		t.Fatalf("the question: %+v", a.prompt)
	}
	a.prompt.buf = []rune("58/16 8 20")
	a.handleKey(key{kind: kEnter})
	if !strings.HasPrefix(a.ed.Text(), "// a beat\n// bpm 120\n// swing 58 16\n// humanise 8 level 20\n\nkick:") {
		t.Fatalf("written:\n%s", a.ed.Text())
	}
	if g := glicoltest.Set(a.ed.Text()).Grooves.Of("hat"); g != (songmodel.Groove{Swing: 58, Unit: 16, Human: 8, HumanLevel: 20}) || len(glicoltest.Mistakes(a.ed.Text())) != 0 {
		t.Errorf("read back: %+v %+v", g, glicoltest.Mistakes(a.ed.Text()))
	}
	a.handleKey(key{kind: kRune, r: 'q', alt: true})
	if string(a.prompt.buf) != "58/16 8 20" {
		t.Errorf("what is there is not offered: %q", string(a.prompt.buf))
	}
	a.prompt.buf = []rune("62")
	a.handleKey(key{kind: kEnter})
	if !strings.Contains(a.ed.Text(), "// swing 62\n") || strings.Contains(a.ed.Text(), "humanise") || strings.Count(a.ed.Text(), "swing") != 1 {
		t.Errorf("changed:\n%s", a.ed.Text())
	}
	// one chain: straight in a set that swings, above the chain
	ask(a, 'q', "kick 50")
	if !strings.Contains(a.ed.Text(), "// kick swing 50\nkick: seq") || glicoltest.Set(a.ed.Text()).Grooves.Of("kick").Swing != 50 {
		t.Errorf("one chain:\n%s", a.ed.Text())
	}
	ask(a, 'q', "hat 66 5")
	if !strings.Contains(a.ed.Text(), "// hat swing 66\n// hat humanise 5\nhat: seq") {
		t.Errorf("another chain:\n%s", a.ed.Text())
	}
	// none: the set's comments go, the chains' stay
	ask(a, 'q', "50 0")
	if strings.Contains(a.ed.Text(), "// swing") || !strings.Contains(a.ed.Text(), "// hat swing 66") || !said(a, "the set: straight, as written") {
		t.Errorf("none:\n%s\n%q", a.ed.Text(), lastSaid(a))
	}
	before := a.ed.Text()
	for typed, why := range map[string]string{"90": "swing is from 50", "58/12": "swing is from 50", "58 99": "humanise is from 0 to 50", "58 8 80": "quieter", "": "", "a b c d": "swing, then humanise"} {
		ask(a, 'q', typed)
		if a.ed.Text() != before || (why != "" && !said(a, why)) {
			t.Errorf("%q: %q", typed, lastSaid(a))
		}
	}
	a.ed.Undo()
	if !strings.Contains(a.ed.Text(), "// swing 62\n") {
		t.Error("one undo does not bring the swing back")
	}
}

// Alt+d on a note says how hard it is played and how long it is held, in
// the chain's vel and len comments, the other notes left as they are.
func TestAltDSetsANotesLevelAndLength(t *testing.T) {
	a := grooveApp()
	a.ed.row, a.ed.col = 5, len("lead: seq 72 _ 7") // on 74, the second note
	a.handleKey(key{kind: kRune, r: 'd', alt: true})
	if a.prompt == nil || a.prompt.kind != "note" || string(a.prompt.buf) != "- -" || !strings.Contains(a.prompt.label, "74, note 2 of lead") {
		t.Fatalf("the question: %+v", a.prompt)
	}
	a.prompt.buf = []rune("80 0.5")
	a.handleKey(key{kind: kEnter})
	if !strings.Contains(a.ed.Text(), "// lead vel - 80 -\n// lead len - 0.5 -\nlead: seq 72 _ 74 76") {
		t.Fatalf("written:\n%s", a.ed.Text())
	}
	if a.ed.Line(a.ed.row) != "lead: seq 72 _ 74 76 >> squsynth 0.01 0.1" {
		t.Errorf("the cursor left its line: %q", a.ed.Line(a.ed.row))
	}
	// the first note, its level alone; then what is there is offered
	a.ed.col = len("lead: seq 7")
	ask(a, 'd', "127")
	if !strings.Contains(a.ed.Text(), "// lead vel 127 80 -\n// lead len - 0.5 -\n") {
		t.Errorf("the first note:\n%s", a.ed.Text())
	}
	a.ed.col = len("lead: seq 72 _ 74")
	a.handleKey(key{kind: kRune, r: 'd', alt: true})
	if string(a.prompt.buf) != "80 0.5" {
		t.Errorf("what is there is not offered: %q", string(a.prompt.buf))
	}
	a.prompt.buf = []rune("- -")
	a.handleKey(key{kind: kEnter})
	if !strings.Contains(a.ed.Text(), "// lead vel 127 - -\nlead: seq") || strings.Contains(a.ed.Text(), "lead len") {
		t.Errorf("left as it is again:\n%s", a.ed.Text())
	}
	if ms := glicoltest.Mistakes(a.ed.Text()); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	// not on a note; and what is no level
	before := a.ed.Text()
	a.ed.row, a.ed.col = 1, 3
	a.handleKey(key{kind: kRune, r: 'd', alt: true})
	if a.prompt != nil || !said(a, "put the cursor on a note of a seq") {
		t.Errorf("on a comment: %q", lastSaid(a))
	}
	a.ed.row, a.ed.col = 4, len("hat: seq 6")
	for typed, why := range map[string]string{"200": "a level is from 1 to 127", "90 100": "a length is from 1/64", "1 2 3": "a level, then a length"} {
		ask(a, 'd', typed)
		if a.ed.Text() != before || !said(a, why) {
			t.Errorf("%q: %q", typed, lastSaid(a))
		}
	}
	// a seq two chains play
	a.ed.SetText("a: ~n >> sawsynth 0.01 0.1\nb: ~n >> squsynth 0.01 0.1\n~n: seq 60 62\n")
	a.ed.row, a.ed.col = 2, 9
	a.handleKey(key{kind: kRune, r: 'd', alt: true})
	if a.prompt != nil || !said(a, "that note is played by a and b") {
		t.Errorf("two chains: %q", lastSaid(a))
	}
}
