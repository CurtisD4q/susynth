package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
)

func TestUnnamedSound(t *testing.T) {
	set := filepath.Join(t.TempDir(), "s.glicol")
	if got := unnamed(set, nil); got != nil {
		t.Errorf("no state file: %v", got)
	}
	st := &songstate.State{Mix: &songstate.Mix{Master: engine.DefaultMixer.Controls(), Tracks: map[string]engine.TrackMix{"lead": {Level: 0.5}, "hats": {Level: 1}}},
		Plugins: map[string]plughost.Saved{"Dexed": {ID: "dexed", State: []byte("x")}}}
	if err := st.Write(songstate.Path(set)); err != nil {
		t.Fatal(err)
	}
	got := unnamed(set, nil)
	if len(got) != 2 || !strings.Contains(got[0], "(lead)") || !strings.Contains(got[1], "(Dexed)") {
		t.Errorf("a mix and a plug-in sound the code does not name: %v", got)
	}
	sf, _ := soundfile.Parse(strings.NewReader("mix lead level 0.5\nstate \"dexed\" states/x.state\n"))
	sf.Path = soundfile.Path(set)
	if got := unnamed(set, sf); len(got) != 0 {
		t.Errorf("the sound file names both: %v", got)
	}
}

// A move to a mix that is not kept with the set does nothing, and check
// says so at its line; one that is kept is said nothing of.
func TestAMoveToAMixThatIsNotKeptIsToldOf(t *testing.T) {
	set := filepath.Join(t.TempDir(), "s.glicol")
	code := "// move 4 snapshot quiet\n// move 8 level lead 0.5\n// move 16 snapshot loud\nlead: seq 60 >> sawsynth 0.01 0.1\n"
	if got := notKept(set, code); len(got) != 2 || got[0].Line != 1 || got[1].Line != 3 || !strings.Contains(got[0].Text, "no mix is kept as quiet") {
		t.Errorf("no state: %+v", got)
	}
	st := &songstate.State{Mix: &songstate.Mix{Master: engine.DefaultMixer.Controls()}, Snapshots: map[string]engine.MixSnapshot{"loud": {Master: engine.DefaultMixer.Controls()}}}
	if err := st.Write(songstate.Path(set)); err != nil {
		t.Fatal(err)
	}
	if got := notKept(set, code); len(got) != 1 || got[0].Line != 1 {
		t.Errorf("with loud kept: %+v", got)
	}
}
