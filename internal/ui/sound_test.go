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
