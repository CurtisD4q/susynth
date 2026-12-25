package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

const chainSet = `// bpm 120
// bus hall reverb room 0.8
// chords Gm Eb
// bass through distortion distort 0.4
// bass through reverb mix 0.2
bass: seq 36 _ 39 43 >> sawsynth 0.01 0.3 >> mul 0.3
pad: seq 60 >> sawsynth 0.1 1
kick: seq 60 >> bd 0.1
`

func chainApp() *App {
	a := testApp()
	a.ed = newEditor(chainSet)
	a.lineSnap = a.ed.Lines()
	a.ed.row = 5
	return a
}

// Alt+C shows the cursor's chain; each key on a row rewrites that row's
// line of the set, and one ^Z takes each back.
func TestChainPanelWritesTheSet(t *testing.T) {
	a := chainApp()
	a.handleKey(key{kind: kRune, r: 'C', alt: true})
	if a.side != sideChain || !a.tp.focus || a.cp.chain != "bass" {
		t.Fatalf("side %v focus %v chain %q", a.side, a.tp.focus, a.cp.chain)
	}
	shown := strings.Join(a.drawText(120, 32), "\n")
	for _, w := range []string{"● bass", "1 of 3", "Sound", "Glicol's own", "EFFECTS", "distortion distort 0.4", "add an effect", "Send hall", "Ducks under", "Arp", "Slide"} {
		if !strings.Contains(shown, w) {
			t.Errorf("no %q in\n%s", w, shown)
		}
	}
	press := func(ks ...key) {
		for _, k := range ks {
			a.handleKey(k)
		}
	}
	has := func(want string) {
		t.Helper()
		if !strings.Contains(a.ed.Text(), want) {
			t.Errorf("no %q in\n%s\nsaid %q", want, a.ed.Text(), lastSaid(a))
		}
	}
	down, right, left := kk(kDown), kk(kRight), kk(kLeft)
	press(down, right, right, key{kind: kRight, shift: true}) // level
	has("// bass gain +8 dB\nbass: seq")
	press(left)
	has("// bass gain +7 dB\n")
	was := a.ed.Text()
	press(runeKey('x'))
	if strings.Contains(a.ed.Text(), "gain") {
		t.Error("x leaves the gain line")
	}
	if !a.ed.Undo() || a.ed.Text() != was {
		t.Error("one ^Z does not bring the line back")
	}
	press(down, runeKey(' ')) // the first effect
	has("// bass through distortion distort 0.4 off\n")
	press(runeKey(' '), runeKey('>'))
	has("// bass through reverb mix 0.2\n// bass through distortion distort 0.4\n")
	if a.cp.row != 4 {
		t.Errorf("the cursor did not go with the effect: row %d", a.cp.row)
	}
	press(runeKey('x'))
	if strings.Contains(a.ed.Text(), "distortion") {
		t.Error("x leaves the effect")
	}
	press(down, right, right) // past "add", to the send
	has("// bass sends 0.1 to hall\n")
	press(down, down, right) // past the duck, to the arp
	has("// bass arp up\n")
	press(down, right, right)
	has("// bass arp up 8ths\n")
	press(down, right, right, kk(kEnter))
	has("// bass strum 10ms down\n")
	press(down, right)
	has("// bass follows roots\n")
	press(down, right, right)
	has("// bass slide 0.1\n")
	// typed: the gain; and the duck by its chain
	a.cp.row = 1
	press(kk(kEnter))
	if a.prompt == nil || a.prompt.kind != "chainpanel" {
		t.Fatalf("no question: %+v", a.prompt)
	}
	a.prompt = nil
	a.finishPrompt("chainpanel", "-3 dB")
	has("// bass gain -3 dB\n")
	a.cpSetDuck(glicolLook(a, "bass"), "kick", 0.5)
	has("// bass ducks under kick 0.5\n")
	// another chain, and the code follows
	press(runeKey(']'))
	if a.cp.chain != "pad" || !strings.HasPrefix(a.ed.Line(a.ed.row), "pad:") {
		t.Errorf("chain %q, cursor on %q", a.cp.chain, a.ed.Line(a.ed.row))
	}
	press(kk(kEsc))
	if a.tp.focus {
		t.Error("Esc keeps the keys")
	}
}

// A line about several chains is not changed for one of them.
func TestChainPanelLeavesSharedLines(t *testing.T) {
	a := chainApp()
	a.ed = newEditor(strings.Replace(chainSet, "bass: seq", "// bass pad slide 0.2\nbass: seq", 1))
	a.ed.row = 6
	a.handleKey(key{kind: kRune, r: 'C', alt: true})
	a.cpSetSlide(glicolLook(a, "bass"), 0.5)
	if !strings.Contains(a.ed.Text(), "// bass pad slide 0.2\n") || !strings.Contains(lastSaid(a), "other chains too") {
		t.Errorf("%s\nsaid %q", a.ed.Text(), lastSaid(a))
	}
}

func glicolLook(a *App, name string) songmodel.PartLook {
	return glicoltest.Set(a.ed.Text()).Look(name)
}
