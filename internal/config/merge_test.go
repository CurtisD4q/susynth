package config

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

// Two susynths are open on the same settings: each saves all of them when
// it changes one and when it closes, and neither undoes what the other set.
func TestTwoSusynthsKeepEachOthersSettings(t *testing.T) {
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	first := Default()
	first.FetchHosts, first.MouseOff = []string{"glicol.org", "old.example"}, true
	first.MidiMap = []MidiBinding{{1, 20, "master"}, {1, 21, "track:bass"}}
	first.OutputDelay = map[string]int{"native": 5, "alsa": 9}
	save := func(c Config) {
		t.Helper()
		if _, err := c.Save(); err != nil {
			t.Fatal(err)
		}
	}
	save(first)
	a, _ := Load()
	b, _ := Load()

	a.Theme, a.MouseOff = "large", false
	a.FetchHosts = []string{"glicol.org", "a.example"}
	a.MidiMap = []MidiBinding{{1, 20, "master"}, {1, 21, "track:bass"}, {1, 22, "track:keys"}}
	a.OutputDelay = map[string]int{"native": 7}
	save(a)
	save(b) // nothing changed in b
	got, _ := Load()
	if got.Theme != "large" || got.MouseOff || !reflect.DeepEqual(got.FetchHosts, a.FetchHosts) || !reflect.DeepEqual(got.MidiMap, a.MidiMap) || !reflect.DeepEqual(got.OutputDelay, a.OutputDelay) {
		t.Errorf("b's saving undid a's settings: %+v", got)
	}

	// b changes others, and one of the same
	b.FrameHz, b.Theme = 30, "nord"
	b.FetchHosts = append(b.FetchHosts, "b.example")
	b.MidiMap = []MidiBinding{{1, 20, "master"}, {1, 22, "track:bass"}} // 22 was free when b was opened
	b.OutputDelay["pipewire"] = 3
	save(b)
	save(a) // and a, closing, changes nothing more
	save(b)
	got, _ = Load()
	if got.FrameHz != 30 || got.Theme != "nord" || got.MouseOff {
		t.Errorf("the settings: %+v", got)
	}
	if want := []string{"glicol.org", "a.example", "b.example"}; !reflect.DeepEqual(got.FetchHosts, want) {
		t.Errorf("the sites: %v", got.FetchHosts)
	}
	if want := []MidiBinding{{1, 20, "master"}, {1, 22, "track:bass"}}; !reflect.DeepEqual(got.MidiMap, want) {
		t.Errorf("the knobs: %v", got.MidiMap)
	}
	if want := map[string]int{"native": 7, "pipewire": 3}; !reflect.DeepEqual(got.OutputDelay, want) {
		t.Errorf("the delays: %v", got.OutputDelay)
	}
}

// Closed in the same moment (their terminals' window is), both are kept.
func TestSettingsSavedAtTheSameMoment(t *testing.T) {
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	for range 20 {
		if _, err := Default().Save(); err != nil {
			t.Fatal(err)
		}
		a, _ := Load()
		b, _ := Load()
		a.Theme, b.FrameHz = "large", 15
		var wg sync.WaitGroup
		for _, c := range []Config{a, b} {
			wg.Add(1)
			go func() { defer wg.Done(); c.Save() }()
		}
		wg.Wait()
		if got, _ := Load(); got.Theme != "large" || got.FrameHz != 15 {
			t.Fatalf("one undid the other: %s %d", got.Theme, got.FrameHz)
		}
	}
}

// Alone, what is saved is what there is: over a file that is not there, or
// that is broken.
func TestSavedAlone(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_CONFIG", dir)
	c, first := Load()
	if !first {
		t.Error("a first run is not one")
	}
	c.Theme = "large"
	for _, broken := range []bool{false, true} {
		if broken {
			os.WriteFile(filepath.Join(dir, "config.json"), []byte("{"), 0o644)
		} else {
			os.Remove(filepath.Join(dir, "config.json"))
		}
		if _, err := c.Save(); err != nil {
			t.Fatal(err)
		}
		if got, first := Load(); first || got.Theme != "large" || got.BPM != 120 || !got.AutoLoad {
			t.Errorf("broken %v: %+v", broken, got)
		}
	}
}
