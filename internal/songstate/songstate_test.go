package songstate

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/plughost"
)

func TestAStateFileComesBackAsItWasWritten(t *testing.T) {
	dir := t.TempDir()
	set := filepath.Join(dir, "my song.glicol")
	if Path(set) != filepath.Join(dir, "my song.state") || SetPath(Path(set)) != set || Path("song") != "song.state" {
		t.Fatalf("paths: %s %s", Path(set), SetPath(Path(set)))
	}
	if _, err := Read(Path(set)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no file: %v", err)
	}
	s := &State{
		Set: "my song.glicol", TextHash: Hash("a: sin 440\n"), Saved: time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC),
		Mix:      &Mix{Master: engine.MixerSet{"volume": 0.8, "lpf": 9000}, Tracks: map[string]engine.TrackMix{"bass": {Level: 0.7, Mute: true, Filter: 3}}},
		Settings: &Settings{BPM: 132, ChangeOn: "now"},
		View:     &View{Row: 4, Col: 2, Top: 1, Side: "mixer"},
		Plugins:  map[string]plughost.Saved{"Dexed": {State: []byte("its sound")}},
		Undo:     []Edit{{Text: "a: sin 220", Row: 0, Col: 3}},
	}
	if err := s.Write(Path(set)); err != nil {
		t.Fatal(err)
	}
	got, err := Read(Path(set))
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != Version || got.Set != s.Set || got.TextHash != s.TextHash || !got.Saved.Equal(s.Saved) ||
		got.Mix.Master["volume"] != 0.8 || got.Mix.Tracks["bass"] != (engine.TrackMix{Level: 0.7, Mute: true, Filter: 3}) ||
		*got.Settings != *s.Settings || *got.View != *s.View || string(got.Plugins["Dexed"].State) != "its sound" ||
		len(got.Undo) != 1 || got.Undo[0] != s.Undo[0] || got.Redo != nil {
		t.Errorf("read back: %+v", got)
	}
	// the text's hash does not mind how its lines end
	if Hash("a: sin 440\r\nb: sin 1\n\n") != Hash("a: sin 440\nb: sin 1") || Hash("a") == Hash("b") {
		t.Error("hash")
	}
}

func TestWhatIsNoStateFileIsNotRead(t *testing.T) {
	dir := t.TempDir()
	for name, c := range map[string]struct{ text, why string }{
		"words.state": {"not json at all", "is not a state file"},
		"empty.state": {"{}", "names no version"},
		"later.state": {`{"version": 99}`, "written by a later susynth-glicol"},
	} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(c.text), 0o644)
		if _, err := Read(p); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v, want %q", name, err, c.why)
		}
	}
	if _, err := Read(dir); err == nil || !strings.Contains(err.Error(), "is not a file") {
		t.Errorf("a folder: %v", err)
	}
}

func TestTheNewestOfTheHistoryIsKept(t *testing.T) {
	step := func(n int) Edit { return Edit{Text: strings.Repeat("x", n)} }
	undo, redo := TrimHistory([]Edit{step(50), step(40), step(30)}, []Edit{step(20)}, 100)
	if len(undo) != 2 || len(undo[0].Text) != 40 || len(redo) != 1 {
		t.Errorf("undo %d redo %d", len(undo), len(redo))
	}
	undo, redo = TrimHistory([]Edit{step(50)}, []Edit{step(200)}, 100)
	if len(undo) != 1 || redo != nil {
		t.Errorf("a redo too big: undo %d redo %d", len(undo), len(redo))
	}
	if undo, redo = TrimHistory(nil, nil, 100); len(undo) != 0 || len(redo) != 0 {
		t.Error("none")
	}
}

// The plug-in sounds of a set are its state file's; a set from before
// there were state files has them in song.plugins.json, and they are read.
func TestPluginSoundsComeFromTheStateOrTheFileBeforeIt(t *testing.T) {
	dir := t.TempDir()
	set := filepath.Join(dir, "song.glicol")
	if saved, favs, err := Plugins(set); saved != nil || favs != nil || err != nil {
		t.Fatalf("neither file: %v %v %v", saved, favs, err)
	}
	old, _ := json.Marshal(map[string]any{"version": 1, "plugins": map[string]plughost.Saved{"Dexed": {State: []byte("old")}}, "favourites": map[string][]string{"Dexed": {"Cutoff"}}})
	if err := os.WriteFile(plughost.SavedPath(set), old, 0o644); err != nil {
		t.Fatal(err)
	}
	saved, favs, err := Plugins(set)
	if err != nil || string(saved["Dexed"].State) != "old" || len(favs["Dexed"]) != 1 {
		t.Fatalf("the old file: %v %v %v", saved, favs, err)
	}
	// a state with no plug-ins of its own leaves the old file's standing
	(&State{Set: "song.glicol"}).Write(Path(set))
	if saved, _, _ := Plugins(set); string(saved["Dexed"].State) != "old" {
		t.Errorf("a state without plug-ins: %v", saved)
	}
	(&State{Set: "song.glicol", Plugins: map[string]plughost.Saved{"Dexed": {State: []byte("new")}}}).Write(Path(set))
	if saved, favs, _ := Plugins(set); string(saved["Dexed"].State) != "new" || favs != nil {
		t.Errorf("the state's: %v %v", saved, favs)
	}
	os.WriteFile(Path(set), []byte("broken"), 0o644)
	if _, _, err := Plugins(set); err == nil {
		t.Error("a broken state file is passed over in silence")
	}
}

func TestAMixGoesToTheEngine(t *testing.T) {
	e := engine.New()
	m := &Mix{Master: engine.MixerSet{"volume": 0.5, "mono": 1}, Tracks: map[string]engine.TrackMix{"bass": {Level: 0.6, Filter: 2}, "wild": {Level: 99, Filter: 99}}}
	m.Apply(e)
	if got := e.Mixer(); got.Amp != 0.5 || !got.ForceMono || got.PreAmp != 1 {
		t.Errorf("master: %+v", got)
	}
	e.Play()
	e.ThreadStarted("bass", true)
	e.ThreadStarted("wild", true)
	e.ThreadStarted("lead", true)
	e.Render(480)
	got := e.TrackMixes()
	if got["bass"] != (engine.TrackMix{Level: 0.6, Filter: 2}) || got["lead"] != (engine.TrackMix{Level: 1}) || got["wild"] != (engine.TrackMix{Level: 1.5, Filter: engine.FilterSteps}) {
		t.Errorf("tracks: %+v", got)
	}
	// stopped and started again, the tracks begin there again
	e.Stop()
	e.Play()
	e.ThreadStarted("bass", true)
	if got := e.TrackMixes()["bass"]; got.Level != 0.6 {
		t.Errorf("after a stop: %+v", got)
	}
	// and with no mix, as they always did
	(*Mix)(nil).Apply(e)
	e.Stop()
	e.Play()
	e.ThreadStarted("bass", true)
	if got := e.TrackMixes()["bass"]; got.Level != 1 || e.Mixer().Amp != 0.5 {
		t.Errorf("no mix: %+v, master %+v", got, e.Mixer())
	}
	if c := (engine.Mixer{PreAmp: 1, Amp: 0.25, LPF: 800, InvertStereo: true}); engine.DefaultMixer.Apply(c.Controls()) != c {
		t.Errorf("a mixer by its controls: %+v", engine.DefaultMixer.Apply(c.Controls()))
	}
}
