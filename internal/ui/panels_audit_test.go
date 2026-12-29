package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

// ] in the chain panel's own window goes to the next chain, whatever the
// pane beside the code shows.
func TestChainWindowChangesChain(t *testing.T) {
	a := chainApp()
	a.side = sideTracks
	set := glicoltest.Set(a.ed.Text())
	first := a.cpChain(set)
	a.tp.focus, a.side, a.cp.window = true, sideChain, true
	a.chainKey(runeKey(']'))
	a.cp.window, a.tp.focus, a.side = false, false, sideTracks
	if got := a.cpChain(set); got == first {
		t.Errorf("] in the window: still %s", got)
	}
}

// The set may change while a question is open: the answer goes to the line
// as it then is.
func TestAnAnswerFindsItsLine(t *testing.T) {
	a := chainApp()
	a.ed = newEditor(strings.Replace(chainSet, "bass: seq", "// bass gain +2 dB\nbass: seq", 1))
	a.ed.row = 6
	a.handleKey(key{kind: kRune, r: 'C', alt: true})
	a.cp.row = 1
	press(a, kk(kEnter))
	r := a.rewriting()
	r.Above(1, "// a line above", "// and another") // the set changes meanwhile
	a.rewrite("", r)
	a.prompt = nil
	a.finishPrompt("chainpanel", "5")
	if strings.Count(a.ed.Text(), "gain") != 1 || !strings.Contains(a.ed.Text(), "distort 0.4") || !strings.Contains(a.ed.Text(), "reverb mix 0.2") {
		t.Errorf("the wrong line was rewritten:\n%s", a.ed.Text())
	}
}

// What is not a value, or would begin a line of its own, is not written.
func TestPanelMessagesRefuseWhatIsNoValue(t *testing.T) {
	a := chainApp()
	a.uiDo = make(chan func(), 8)
	was := a.ed.Text()
	for _, m := range [][]string{{"/chain/bass/gain", "NaN"}, {"/song/bpm", "NaN"}, {"/song/time", "3/4x"}, {"/song/chords", "Gm Hq"}, {"/chain/bass/through", "reverb ##1#"}, {"/chain/bass/through", "reverb\nevil: sin 9"}} {
		a.panelOSC(m[0], m[1:])
		a.pollDo()
		if a.ed.Text() != was {
			t.Errorf("%v wrote:\n%s", m, a.ed.Text())
			a.ed.SetText(was)
		}
	}
	a.spTyped("", "trap, kick ~kt")
	if !strings.Contains(a.ed.Text(), "kick ~kt") {
		t.Errorf("the drum typed is dropped:\n%s", a.ed.Text())
	}
}

// A recording stretched as a melody is fitted to its own beats.
func TestTonesOnARecording(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// record \\take 4 beats\nx: seq 60 >> sp \\take\n")
	a.handleKey(key{kind: kRune, r: 'E', alt: true})
	press(a, rk('t'))
	if ms := glicoltest.Mistakes(a.ed.Text()); len(ms) != 0 || len(glicoltest.Set(a.ed.Text()).Fits) != 1 {
		t.Errorf("%+v\n%s", ms, a.ed.Text())
	}
}

// A long sample is drawn from a picture made once.
func BenchmarkSamplePanel(b *testing.B) {
	a := testApp()
	a.ed = newEditor("x: seq 60 >> sp \\test_string\n")
	f := newFrame(100, 30, a.th.Base)
	for b.Loop() {
		a.drawSamples(f, 100, 30)
	}
}
