package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// A set's sound file is taken up when the set is opened: its mix is where
// tracks begin, and its lines join the code Glicol is given, the set's own
// lines winning. A file changed on disk is taken up again.
func TestSoundFileIsTakenUp(t *testing.T) {
	a, _ := plugApp(t)
	a.ed.SetText("// set \"Dexed\" \"Cutoff\" 0.9\nlead: seq 60")
	a.saveSet("sounded")
	path := soundfile.Path(a.setFile)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("lead plays Dexed\nset \"Dexed\" \"Cutoff\" 0.1\nset \"Dexed\" \"Resonance\" 0.3\nmix lead level 0.5\n")
	a.loadSet("sounded")
	if a.startMix["lead"].Level != 0.5 {
		t.Errorf("the sound file's mix should be where tracks begin: %v", a.startMix)
	}
	got := a.withSound(a.ed.Text())
	if !strings.HasPrefix(got, a.ed.Text()) || !strings.Contains(got, "// lead plays Dexed\n") ||
		!strings.Contains(got, `// set "Dexed" "Resonance" 0.3`) || strings.Contains(got, "0.1") {
		t.Errorf("the code Glicol is given:\n%s", got)
	}
	// a script writes the file again
	write("mix lead level 0.25\nmix master volume 2 loud\n")
	a.pollSound(time.Now().Add(2 * soundEvery))
	if a.startMix["lead"].Level != 0.25 || !strings.Contains(a.status, "the master's controls") {
		t.Errorf("a changed file should be taken up, and its bad line told of: %v %q", a.startMix, a.status)
	}
	os.Remove(path)
	a.pollSound(time.Now().Add(4 * soundEvery))
	if a.sound != nil || a.withSound("x") != "x" {
		t.Error("a sound file taken away is no longer used")
	}
}

// k keeps what the hands turned in the sound file; K keeps the mix; k on a
// preset keeps it, its file copied into the library.
func TestKeepWritesTheSoundFile(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_DATA", t.TempDir())
	a, f := plugApp(t)
	a.ed.SetText("// dexed plays Dexed\n// set \"Dexed\" \"Cutoff\" 0.4\ndexed: seq 60")
	a.openPlug(nil, "Dexed")
	onControl(t, a, "Resonance")
	a.plugKey(rk('+'))
	a.plugKey(rk('k'))
	if !strings.Contains(a.status, "save the set first") {
		t.Fatalf("a set with no file has nowhere to keep a sound: %q", a.status)
	}
	a.saveSet("kept-sound")
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Dexed")
	if text := strings.Join(a.drawText(140, 40), "\n"); !strings.Contains(text, "1 turn not kept (k keeps)") {
		t.Errorf("a turn not kept should be told of\n%s", text)
	}
	onControl(t, a, "Cutoff") // the code sets it: turning it rewrites the code, and is nothing to keep
	a.plugKey(rk('+'))
	a.plugKey(rk('k'))
	sound := func() string {
		b, _ := os.ReadFile(soundfile.Path(a.setFile))
		return string(b)
	}
	if got := sound(); got != "set \"Dexed\" \"Resonance\" 0.02\n" || a.unkeptOf("Dexed") != 0 {
		t.Errorf("the sound file after k: %q, %d not kept", got, a.unkeptOf("Dexed"))
	}
	// a preset that is a file goes into the library
	preset := t.TempDir() + "/E.Piano 1.syx"
	if err := os.WriteFile(preset, []byte("sysex"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.plugKey(rk('s'))
	a.ps.sel = 1
	f.presetFile = preset
	a.plugKey(rk('k'))
	got := sound()
	if !strings.Contains(got, "preset \"Dexed\" lib:presets/Dexed/E.Piano 1.syx\n") || !strings.Contains(got, "file presets/Dexed/E.Piano 1.syx ") {
		t.Errorf("the sound file after keeping a preset:\n%s\n%q", got, a.status)
	}
	if code := a.withSound(a.ed.Text()); !strings.Contains(code, "// dexed plays Dexed preset "+soundfile.Library()+"/presets/Dexed/E.Piano 1.syx\n") {
		t.Errorf("the preset should go on the set's plays line:\n%s", code)
	}
	// the mix
	a.gotoPage(pageMixer)
	a.mixerKey(rk('K'))
	if !strings.Contains(sound(), "mix ") || !strings.Contains(a.status, "the mix is kept") {
		t.Errorf("K should keep the mix:\n%s\n%q", sound(), a.status)
	}
}

// K on a plug-in's controls keeps its whole sound as a state in the
// library, named in the sound file; a sound file taken away takes its mix
// with it.
func TestKeepAWholeSoundAndLoseASoundFile(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_DATA", t.TempDir())
	a, _ := plugApp(t)
	a.ed.SetText("// dexed plays Dexed\ndexed: seq 60")
	a.saveSet("whole")
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Dexed")
	a.plugKey(rk('K'))
	b, _ := os.ReadFile(soundfile.Path(a.setFile))
	if !strings.HasPrefix(string(b), "state \"Dexed\" states/whole-Dexed-") || !strings.Contains(string(b), "\nfile states/whole-Dexed-") {
		t.Fatalf("the sound file after K: %q %q", b, a.status)
	}
	if probs, missing := a.sound.Check(); missing || len(probs) != 0 || string(a.songPlugs["Dexed"].State) != "its sound" {
		t.Errorf("the state should be in the library and taken up: %v %v", probs, a.songPlugs)
	}
	if err := os.WriteFile(soundfile.Path(a.setFile), []byte("mix dexed level 0.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.pollSound(time.Now().Add(2 * soundEvery))
	os.Remove(soundfile.Path(a.setFile))
	a.pollSound(time.Now().Add(4 * soundEvery))
	if _, still := a.startMix["dexed"]; still || !strings.Contains(a.status, "the sound file is gone") {
		t.Errorf("its mix should go with it: %v %q", a.startMix, a.status)
	}
}

// Saving says what is heard and not kept in the code.
func TestSaveSaysWhatIsNotKept(t *testing.T) {
	a, _ := plugApp(t)
	a.ed.SetText("// dexed plays Dexed\ndexed: seq 60")
	a.saveSet("notkept") // the desk's faders have been moved: the mix is not kept
	if strings.Contains(a.status, "turned control") || !strings.Contains(a.status, "the mix (K on the Mixer keeps it)") {
		t.Errorf("nothing was turned, and the mix was moved: %q", a.status)
	}
	a.keepMixInSound()
	a.saveSet("notkept")
	if strings.Contains(a.status, "only in the state file") {
		t.Errorf("the mix is kept: %q", a.status)
	}
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Dexed")
	onControl(t, a, "Resonance")
	a.plugKey(rk('+'))
	a.saveSet("notkept")
	if !strings.Contains(a.status, "1 turned control (k on the plug-in keeps them)") {
		t.Errorf("a turn not kept should be said on saving: %q", a.status)
	}
	a.plugKey(rk('k'))
	a.saveSet("notkept")
	if strings.Contains(a.status, "only in the state file") {
		t.Errorf("kept: %q", a.status)
	}
}
