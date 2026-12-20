package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// o gives the control under the cursor an lfo line, in the set when the
// set has no file, else in its sound file; o again goes through the
// shapes and takes the line away; , . and < > change its cycle and depth.
func TestLFOFromTheWindow(t *testing.T) {
	a, _ := synthy(t)
	a.ed.SetText("// lead plays Synthy\nlead: seq 60")
	a.openPlug(nil, "Synthy")
	onControl(t, a, "Cutoff")
	a.plugKey(rk('.'))
	if !strings.Contains(a.status, "o gives it an lfo") {
		t.Errorf("a control with no lfo has no cycle to change: %q", a.status)
	}
	a.plugKey(rk('o'))
	if !strings.Contains(a.ed.Text(), "\n// lfo \"Synthy\" \"Cutoff\" sine 4 beats depth 0.2") {
		t.Fatalf("o should write the line in a set with no file:\n%s", a.ed.Text())
	}
	a.plugKey(rk('o'))
	a.plugKey(rk('.'))
	a.plugKey(rk('>'))
	if !strings.Contains(a.ed.Text(), `// lfo "Synthy" "Cutoff" triangle 8 beats depth 0.25`) {
		t.Errorf("o . and > should change the line:\n%s", a.ed.Text())
	}
	if text := strings.Join(a.drawText(140, 40), "\n"); !strings.Contains(text, "~triangle 8b 0.25") {
		t.Errorf("the control should show its lfo\n%s", text)
	}
	for range 4 { // saw, square, random, and away
		a.plugKey(rk('o'))
	}
	if strings.Contains(a.ed.Text(), "lfo") {
		t.Errorf("o past the last shape should take the line away:\n%s", a.ed.Text())
	}
	// a saved set: the line is the sound file's
	a.saveSet("lfo-sound")
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Synthy")
	onControl(t, a, "Resonance")
	a.plugKey(rk('o'))
	a.plugKey(rk(','))
	b, _ := os.ReadFile(soundfile.Path(a.setFile))
	if string(b) != "lfo \"Synthy\" \"Resonance\" sine 2 beats depth 0.2\n" || strings.Contains(a.ed.Text(), "lfo") {
		t.Errorf("the sound file: %q\nthe set:\n%s", b, a.ed.Text())
	}
	if !strings.Contains(a.withSound(a.ed.Text()), `// lfo "Synthy" "Resonance" sine 2 beats depth 0.2`) {
		t.Error("the line should reach Glicol with the code")
	}
	for range 5 {
		a.plugKey(rk('o'))
	}
	if b, _ := os.ReadFile(soundfile.Path(a.setFile)); len(b) != 0 {
		t.Errorf("the line should be gone from the sound file: %q", b)
	}
}
