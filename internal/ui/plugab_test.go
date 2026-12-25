package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/min-kit/term"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

func TestThroughOffIsBypassed(t *testing.T) {
	us := glicoltest.Set("// d through Some Reverb off\n// d through reverb off\n// d plays Dexed off\nd: seq 60").Plugs
	if len(us) != 3 || !us[0].Off || us[0].Name != "Some Reverb" || !us[1].Off || !us[1].Builtin || us[2].Off || us[2].Name != "Dexed off" {
		t.Errorf("%+v", us)
	}
	if throughOff("// d through X", true) != "// d through X off" || throughOff("// d through X off ", false) != "// d through X" {
		t.Error("off goes on the end, and comes away")
	}
}

// b bypasses an effect by its through line; a flips between two versions
// of a plug-in's controls; a control the code moves later says so.
func TestBypassABAndMoveMarks(t *testing.T) {
	a, f := synthy(t)
	a.ed.SetText("// lead plays Synthy\n// lead through Synthy\n// move 16 set \"Synthy\" \"Glide\" 0.5\n// move 32 set \"Synthy\" \"Glide\" 0\nlead: seq 60")
	a.openPlug(nil, "Synthy")
	a.plugKey(rk('b'))
	if !strings.Contains(a.ed.Text(), "// lead through Synthy off\n") {
		t.Errorf("b should put off on the through line:\n%s", a.ed.Text())
	}
	text := strings.Join(a.drawText(140, 40), "\n")
	for _, want := range []string{"bypassed (b)", "Glide +0.5@16 +1"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page should show %q\n%s", want, text)
		}
	}
	a.plugKey(rk('b'))
	if strings.Contains(a.ed.Text(), " off") {
		t.Errorf("b again should bring it back:\n%s", a.ed.Text())
	}
	// A/B: the first a keeps A; turn something on B; a goes back to A
	a.plugKey(rk('a'))
	onControl(t, a, "Volume")
	a.plugKey(rk('+'))
	f.now[8] = 0.02 // the plug-in now has what was set
	a.plugKey(rk('a'))
	if lastSet(f) != "Synthy Volume=0" || !strings.Contains(a.status, "now on A (1 control differs") {
		t.Errorf("a should go back to A: %v %q", f.sets, a.status)
	}
	f.now[8] = 0
	a.plugKey(rk('a'))
	if lastSet(f) != "Synthy Volume=0.02" || !strings.Contains(a.status, "now on B") {
		t.Errorf("and a again to B: %v %q", f.sets, a.status)
	}
}

// c takes hold of a curve: the arrows turn the controls behind its
// handle, Tab goes to the next, and the mouse drags one.
func TestCurvesAreTakenHoldOf(t *testing.T) {
	was := term.TestProfile().ASCIIOnly
	term.TestProfile().ASCIIOnly = false
	t.Cleanup(func() { term.TestProfile().ASCIIOnly = was })
	a, f := synthy(t)
	a.openPlug(nil, "Synthy")
	a.drawText(140, 40)
	a.plugKey(rk('c'))
	text := strings.Join(a.drawText(140, 40), "\n")
	if !a.ps.curve || !strings.Contains(text, "◆ attack") {
		t.Fatalf("c should take hold of the envelope's attack\n%s", text)
	}
	a.plugKey(key{kind: kRight})
	if lastSet(f) != "Synthy Amp Attack=0.03" {
		t.Errorf("→ should lengthen the attack: %v", f.sets)
	}
	a.plugKey(key{kind: kTab})
	a.plugKey(key{kind: kUp})
	if lastSet(f) != "Synthy Amp Sustain=0.52" {
		t.Errorf("Tab then ↑ should raise the sustain: %v", f.sets)
	}
	a.plugKey(key{kind: kEsc})
	if a.ps.curve || a.ps.plug == "" {
		t.Error("Esc should let go of the curve and stay on the plug-in")
	}
	// the mouse: press on the filter's curve and drag right and up
	grid := a.drawText(140, 40)
	row, col := 0, 0
	for r, line := range grid {
		if i := strings.Index(line, "low-pass"); i >= 0 {
			row, col = r+1, len([]rune(line[:i]))+1
		}
	}
	if row == 0 {
		t.Fatalf("no filter curve\n%s", strings.Join(grid, "\n"))
	}
	n := len(f.sets)
	if !mpress(a, 0, row-2, col+10) {
		t.Fatal("the curve did not take the press")
	}
	moveTo(a, row-3, col+20)
	release(a, row-3, col+20)
	got := strings.Join(f.sets[n:], " | ")
	if !a.ps.curve || !strings.Contains(got, "Synthy Cutoff=") || !strings.Contains(got, "Synthy Resonance=") {
		t.Errorf("dragging the filter's handle should turn cutoff and resonance: %s", got)
	}
}
