package live

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

// A move line goes to a mix kept by name, at its beat; a glide after it
// goes on from there; and a name no mix is kept as is said.
func TestAMoveGoesToAKeptMix(t *testing.T) {
	code := "// bpm 120\npad: saw 110 >> lpf 800.0 1.0 >> mul 0.2\n// move 2 snapshot quiet\n// move 4 level pad 0.75 over 2\n// move 3 snapshot nothing\n"
	if ms := glicoltest.Mistakes(code); len(ms) != 0 {
		t.Fatalf("mistakes: %+v", ms)
	}
	if mv := glicoltest.Set(code).Moves; len(mv) != 3 || mv[0].Kind != "snapshot" || mv[0].Name != "quiet" || glicoltest.Lang().Describe().CommentMark+" "+mv[0].Says() != "// move 2 snapshot quiet" || len(glicoltest.Set(code).Targets()) != 1 {
		t.Fatalf("read: %+v", mv)
	}
	if mv := glicoltest.Set("// move 2 snapshot a b\n// move 2 snapshot\n").Moves; len(mv) != 0 {
		t.Errorf("a snapshot with more or less than a name was read: %+v", mv)
	}
	eng := engine.New()
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	eng.SetSnapshots(map[string]engine.MixSnapshot{"quiet": {Master: engine.MixerSet{"volume": 0.5}, Tracks: map[string]engine.TrackMix{"pad": {Level: 0.25, Mute: true, Filter: 3}}}})
	s.Run(code, 1)
	play(s, 0.9) // beat 2 is at 1 s
	if v := trackView(t, eng, "pad"); v.Level != 1 || v.Mute {
		t.Fatalf("before the move: %+v", v)
	}
	play(s, 0.3)
	if v := trackView(t, eng, "pad"); v.Level != 0.25 || !v.Mute || v.LPF == 0 || eng.Mixer().Controls()["volume"] != 0.5 {
		t.Fatalf("at the snapshot: %+v, master %v", v, eng.Mixer().Controls()["volume"])
	}
	play(s, 1.4) // beat 5: half-way along the glide from 0.25 to 0.75
	if v := trackView(t, eng, "pad"); v.Level < 0.45 || v.Level > 0.56 {
		t.Errorf("half-way along the glide: %v", v.Level)
	}
	warned := false
	for _, n := range s.Notes() {
		warned = warned || n.Warn && strings.Contains(n.Text, "no mix is kept as nothing")
	}
	if !warned {
		t.Error("a mix that is not kept was not said")
	}
}
