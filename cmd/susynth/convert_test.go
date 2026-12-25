package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/glicoltest"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/soundfile"
)

func TestMixLines(t *testing.T) {
	got := soundfile.MixLines(engine.MixerSet{"volume": 0.5, "drive": 0.5, "limiter": 1, "lpf": 9000},
		map[string]engine.TrackMix{"lead": {Level: 0.6}, "hats": {Level: 1, Mute: true, Filter: 3}})
	want := "mix master volume 0.5 lpf 9000\nmix hats level 1 mute filter 3\nmix lead level 0.6\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if slug("Surge XT") != "surge-xt" || slug("!!") != "sound" {
		t.Error(slug("Surge XT"), slug("!!"))
	}
}

// convert copies a song's wiring into its sound file: the set's own
// // midi lines, and the knobs MIDI learn tied to things the song has.
// The set is not changed, a sound file that is there only gains the lines
// it lacks, and the copies of the set's lines are not told of as hidden.
func TestConvertCopiesTheWiring(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("SUSYNTH_DATA", filepath.Join(dir, "data"))
	cfg := config.Default()
	cfg.MidiMap = []config.MidiBinding{
		{Channel: 1, Control: 7, Target: "master"},
		{Channel: 1, Control: 8, Target: "track:drums"},
		{Channel: 1, Control: 9, Target: "track:ghost"},             // no such chain here
		{Channel: 1, Control: 10, Target: "plugin:Dexed\x1fCutoff"}, // the set plays no Dexed
		{Channel: 2, Control: 11, Target: "plugin:Kars\x1fRelease"}, // it plays Kars
		{Channel: 1, Control: 20, Target: "track:lead"},             // the set has cc 20 itself
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	set := filepath.Join(dir, "song.glicol")
	code := "// bpm 120\n// midi notes play lead\n// midi cc 20 filter drums\n// midi note 36 next section\n// midi cc 99 dance\n// lead plays Kars\nlead: seq 60 >> sawsynth 0.01 0.1\ndrums: seq 60 >> bd 0.1\n"
	if err := os.WriteFile(set, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := convert([]string{set}); got != 0 {
		t.Fatalf("convert: %d", got)
	}
	b, _ := os.ReadFile(soundfile.Path(set))
	want := "# the sound of song.glicol: its mix, its plug-ins' sounds and its wiring\n" +
		"midi notes play lead\nmidi cc 20 filter drums\nmidi note 36 next section\n" +
		"midi cc 7 channel 1 master  # from MIDI learn\nmidi cc 8 channel 1 level drums  # from MIDI learn\n" +
		"midi cc 11 channel 2 plugin \"Kars\" \"Release\"  # from MIDI learn\n"
	if string(b) != want {
		t.Fatalf("the sound file:\n%s\nwant:\n%s", b, want)
	}
	if after, _ := os.ReadFile(set); string(after) != code {
		t.Errorf("the set was changed:\n%s", after)
	}
	sf, err := soundfile.Read(soundfile.Path(set))
	if err != nil || len(sf.Problems) != 0 {
		t.Fatal(err, sf.Problems)
	}
	if h := sf.Hidden(code, "//"); len(h) != 0 {
		t.Errorf("the set's own lines, copied, are not hidden lines to tell of: %v", h)
	}
	// with the set's lines taken out, the sound file's are what is heard
	bare := "// bpm 120\n// lead plays Kars\nlead: seq 60 >> sawsynth 0.01 0.1\ndrums: seq 60 >> bd 0.1\n"
	merged := sf.Merge(bare, "//")
	heard, wrong := glicoltest.Set(merged), glicoltest.Lang().Read(merged).Mistakes
	if len(heard.MidiMaps) != 5 || len(heard.MidiPlays) != 1 || len(wrong) != 0 {
		t.Errorf("heard from the sound file alone: %+v %+v %v", heard.MidiMaps, heard.MidiPlays, wrong)
	}
	// again: nothing to add, and the file is not written over
	if got := convert([]string{set}); got != 1 {
		t.Errorf("a second convert with nothing to add: %d", got)
	}
	// a sound file with lines of its own gains only what it lacks
	if err := os.WriteFile(soundfile.Path(set), []byte("mix lead level 0.5\nmidi cc 7 level lead\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := convert([]string{set}); got != 0 {
		t.Fatalf("convert into a sound file that is there: %d", got)
	}
	b, _ = os.ReadFile(soundfile.Path(set))
	if got := string(b); !strings.HasPrefix(got, "mix lead level 0.5\nmidi cc 7 level lead\nmidi notes play lead\n") || strings.Contains(got, "master") || !strings.Contains(got, "midi cc 8 channel 1 level drums") {
		t.Errorf("added to:\n%s", got)
	}
	// a set with nothing to convert
	plain := filepath.Join(dir, "plain.glicol")
	os.WriteFile(plain, []byte("o: sin 440 >> mul 0.1\n"), 0o644)
	cfg.MidiMap = nil
	cfg.Save()
	if got := convert([]string{plain}); got != 1 {
		t.Errorf("nothing to convert: %d", got)
	}
}
