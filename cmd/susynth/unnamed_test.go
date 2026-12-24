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
