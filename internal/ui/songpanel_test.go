package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

// Alt+N shows the song; each key on a row rewrites the line that says it.
func TestSongPanelWritesTheSet(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// a song\n// bpm 96\n// section verse 4 bars: all\n// section chorus 4 bars: all\n\nkick: seq 60 _ >> bd 0.1\nsnare: seq _ 60 >> sn 0.1\nbass: seq 36 >> sawsynth 0.01 0.1\n")
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'N', alt: true})
	if a.side != sideSong || !a.tp.focus {
		t.Fatalf("side %v focus %v", a.side, a.tp.focus)
	}
	shown := strings.Join(a.drawText(120, 32), "\n")
	for _, w := range []string{"Tempo", "96 bpm", "4/4", "CHORDS", "everywhere", "in verse", "in chorus", "DRUMMER", "no drummer"} {
		if !strings.Contains(shown, w) {
			t.Errorf("no %q in\n%s", w, shown)
		}
	}
	has := func(want string) {
		t.Helper()
		if !strings.Contains(a.ed.Text(), want) {
			t.Errorf("no %q in\n%s\nsaid %q", want, a.ed.Text(), lastSaid(a))
		}
	}
	typed := func(text string) {
		t.Helper()
		if a.prompt == nil || a.prompt.kind != "chainpanel" {
			t.Fatalf("no question: %+v", a.prompt)
		}
		a.prompt = nil
		a.finishPrompt("chainpanel", text)
	}
	down, right := kk(kDown), kk(kRight)
	press(a, right, key{kind: kRight, shift: true})
	has("// bpm 107\n")
	press(a, down, right)
	has("// time 3/4\n")
	was := a.ed.Text()
	press(a, runeKey('x'))
	if strings.Contains(a.ed.Text(), "time") {
		t.Error("x leaves the time line")
	}
	if !a.ed.Undo() || a.ed.Text() != was {
		t.Error("one ^Z does not bring it back")
	}
	press(a, down, kk(kEnter)) // chords everywhere
	typed("Gm Eb")
	has("// chords Gm Eb\n")
	press(a, down, down, kk(kEnter)) // in chorus
	typed("Cm D")
	has("// chorus chords Cm D\n")
	press(a, down, right, right) // the drummer's style: the second
	has("// drummer boombap\n")
	press(a, down, right, right, down, right, right)
	has("// drummer boombap, busy 0.7, fill every 4\n")
	press(a, down, kk(kEnter)) // in verse
	typed("trap, busy 0.2")
	has("// verse drummer trap, busy 0.2\n")
	if ms := glicoltest.Mistakes(a.ed.Text()); len(ms) != 0 {
		t.Errorf("%+v", ms)
	}
	press(a, runeKey('x'))
	if strings.Contains(a.ed.Text(), "verse drummer") {
		t.Error("x leaves the verse's drummer")
	}
}
