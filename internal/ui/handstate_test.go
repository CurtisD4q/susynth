package ui

import (
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
)

// A state has the mix as the person set it: what a set's moves have done to it
// by the time it is saved is not in it, nor in the state of another set that is
// open meanwhile. What was changed by hand after a move is.
func TestAStateHasNoMoves(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	a := stateApp(t)
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	const beat = "// bpm 240\nkick: seq 60 60 >> bd 0.1 >> mul 0.1\n"
	const set = beat + "// move 1 mixer volume 0.5\n// move 2 mixer volume 0\n// move 2 mute kick 1\n// move 2 level kick 0.1\n// move 2 filter kick 400\n"
	a.eng.SetMixer(engine.MixerSet{"volume": 0.8})
	a.seq.Run(set, 1)
	a.eng.Render(48000)
	if a.eng.Mixer().Amp != 0 {
		t.Fatalf("the moves were not made: %+v", a.eng.Mixer())
	}
	is := func(what string, volume float64) {
		t.Helper()
		m := a.stateNow("/tmp/a.glicol").Mix
		if m.Master["volume"] != volume || m.Tracks["kick"] != (engine.TrackMix{Level: 1}) {
			t.Errorf("%s: the state has %v, %+v", what, m.Master, m.Tracks)
		}
	}
	a.ed = newEditor(set)
	is("the set that plays", 0.8)
	a.ed = newEditor(beat)
	is("another set, not run", 0.8)
	a.eng.SetMixer(engine.MixerSet{"volume": 0.3})
	is("by hand since", 0.3)
	if a.eng.Mixer().Amp != 0.3 || a.eng.TrackMixes()["kick"].Level != 0.1 {
		t.Error("what is heard was changed")
	}
}
