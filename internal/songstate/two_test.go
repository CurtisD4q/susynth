package songstate

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// Two susynths have one set open. What one saves of its state the other
// does not lose: what only it changed stays, and where both changed a
// thing, the last one's is saved and the other's kept beside it.
func TestTwoSusynthsSaveTheStateOfOneSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.state")
	state := func(level float64, bpm float64, kept ...string) *State {
		s := &State{Set: "s.glicol", Mix: &Mix{Master: engine.MixerSet{"volume": 1}, Tracks: map[string]engine.TrackMix{"bass": {Level: level}}},
			Settings: &Settings{BPM: bpm}}
		for _, k := range kept {
			if s.Snapshots == nil {
				s.Snapshots = map[string]engine.MixSnapshot{}
			}
			s.Snapshots[k] = engine.MixSnapshot{Master: engine.MixerSet{"volume": 0.5}}
		}
		return s
	}
	save := func(who string, k *Known, s *State, left, clashed string) Theirs {
		t.Helper()
		got, err := k.Save(s, path)
		if err != nil {
			t.Fatal(err)
		}
		if l, c := strings.Join(got.Left, ","), strings.Join(got.Clashed, ","); l != left || c != clashed || (got.Kept != "") != (clashed != "") {
			t.Errorf("%s: left %q, clashed %q, kept %q", who, l, c, got.Kept)
		}
		return got
	}
	is := func(who string, level, bpm float64, kept ...string) {
		t.Helper()
		got, err := Read(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := state(level, bpm, kept...); got.Mix.Tracks["bass"].Level != level || got.Settings.BPM != bpm || !reflect.DeepEqual(got.Snapshots, want.Snapshots) {
			t.Errorf("after %s: %+v %+v %v", who, got.Mix, got.Settings, got.Snapshots)
		}
	}
	a := Know(path, state(1, 120), nil)
	b := Know(path, state(1, 120), nil)

	save("a", &a, state(0.5, 120, "chorus"), "", "")
	save("b, that did nothing", &b, state(1, 120), "mix,kept mixes", "")
	is("b", 0.5, 120, "chorus")
	save("b, again", &b, state(1, 120), "mix,kept mixes", "")
	is("b", 0.5, 120, "chorus")
	save("b, with a tempo of its own", &b, state(1, 140), "mix,kept mixes", "")
	is("b", 0.5, 140, "chorus")

	// both change the mix: the last one's is saved, a's is beside it
	got := save("b, with a mix of its own", &b, state(0.8, 140), "kept mixes", "mix")
	is("b", 0.8, 140, "chorus")
	if filepath.Base(got.Kept) != "s.before.state" {
		t.Errorf("kept in %s", got.Kept)
	}
	if was, err := Read(got.Kept); err != nil || was.Mix.Tracks["bass"].Level != 0.5 {
		t.Errorf("what was kept: %+v %v", was, err)
	}
	if got := save("a, with another", &a, state(0.3, 120, "chorus"), "settings", "mix"); filepath.Base(got.Kept) != "s.before-2.state" {
		t.Errorf("kept in %s", got.Kept)
	}
	is("a", 0.3, 140, "chorus")

	// alone, a state is saved as it is, whatever it was: after the file was
	// taken away, and under a new name where there is another's
	os.Remove(path)
	save("a, with no file", &a, state(1, 120), "", "")
	is("a", 1, 120)
	save("a, with less in it", &a, state(1, 90), "", "")
	is("a", 1, 90)
	other := Know(filepath.Join(t.TempDir(), "o.state"), state(1, 60), nil)
	save("another set saved as this one", &other, state(1, 61), "", "")
	is("another", 1, 61)
}
