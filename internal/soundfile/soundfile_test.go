package soundfile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plughost"
)

const sample = `# the lead
lead plays Surge XT preset lib:presets/Deep Sub.fxp
set "Surge XT" "Cutoff" 0.4
set "Surge XT" "Resonance" 0.2
drums through Reverb
// bass level 0.5
state "Dexed" states/bell.state
mix master volume 0.8 lpf 9000
mix lead level 0.7 filter 3
mix hats mute
file presets/Deep Sub.fxp 0123456789abcdef
`

func TestParseAndMerge(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_DATA", "/data")
	sf, err := Parse(strings.NewReader(sample))
	if err != nil || len(sf.Problems) > 0 {
		t.Fatal(err, sf.Problems)
	}
	if sf.Master["volume"] != 0.8 || sf.Master["lpf"] != 9000 || sf.Tracks["lead"].Level != 0.7 || sf.Tracks["lead"].Filter != 3 ||
		!sf.Tracks["hats"].Mute || sf.Tracks["hats"].Level != 1 {
		t.Errorf("the mix: %v %v", sf.Master, sf.Tracks)
	}
	if len(sf.States) != 1 || sf.States[0].Plug != "Dexed" || sf.Prints["presets/Deep Sub.fxp"] != "0123456789abcdef" {
		t.Errorf("states and prints: %v %v", sf.States, sf.Prints)
	}
	// the set's own lines win, and keep their numbers
	code := "// set \"surge xt\" \"cutoff\" 0.9\n// a drums through Chorus\nlead: seq 60\n"
	got := sf.Merge(code, "//")
	want := code + "// lead plays Surge XT preset /data/library/presets/Deep Sub.fxp\n// set \"Surge XT\" \"Resonance\" 0.2\n// bass level 0.5\n"
	if got != want {
		t.Errorf("merged:\n%s\nwant:\n%s", got, want)
	}
	var none *File
	if none.Merge(code, "//") != code {
		t.Error("no sound file leaves the code as it is")
	}
}

// An lfo line works from the sound file as it is written in a set; the
// set's own lfo line for the same control wins, and a set line for that
// control does not take the file's lfo line away.
func TestLFOLinesMerge(t *testing.T) {
	sf, err := Parse(strings.NewReader("lfo \"Kars\" \"Release\" sine 4 beats depth 0.3\nlfo \"Kars\" \"Volume\" saw 1 beats depth 0.1\n"))
	if err != nil || len(sf.Problems) > 0 {
		t.Fatal(err, sf.Problems)
	}
	code := "// set \"Kars\" \"Release\" 0.5\n// lfo \"kars\" \"volume\" square 2 beats depth 1\nlead: seq 60\n"
	if got, want := sf.Merge(code, "//"), code+"// lfo \"Kars\" \"Release\" sine 4 beats depth 0.3\n"; got != want {
		t.Errorf("merged:\n%s\nwant:\n%s", got, want)
	}
}

func TestBadLinesAreProblems(t *testing.T) {
	sf, _ := Parse(strings.NewReader("mix master warp 9\nmix lead level x\nstate \"Dexed\" ../../etc/passwd\nlead plays Dexed preset lib:/etc/passwd\nfile a nothex\nmix 9lead level 1\n"))
	if len(sf.Problems) != 6 || len(sf.Lines) != 0 || len(sf.States) != 0 {
		t.Errorf("each bad line is a problem and nothing else: %v, lines %v", sf.Problems, sf.Lines)
	}
}

func TestLibrary(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_DATA", t.TempDir())
	state, _ := json.Marshal(plughost.Saved{ID: "dexed", Format: "clap", State: []byte("its sound")})
	fp, err := Keep("states/bell.state", state)
	if err != nil || len(fp) != 16 {
		t.Fatal(fp, err)
	}
	if _, err := Keep("states/bell.state", []byte("another")); err == nil {
		t.Error("the library should not replace a file with other bytes")
	}
	if _, err := Keep("../out", state); err == nil {
		t.Error("a name outside the library should be refused")
	}
	sf, _ := Parse(strings.NewReader("state \"Dexed\" states/bell.state\nfile states/bell.state " + fp + "\nlead plays X preset lib:presets/gone.fxp\n"))
	saved, probs := sf.Saved(map[string]plughost.Saved{"dexed": {ID: "old"}})
	if len(probs) != 0 || len(saved) != 1 || string(saved["Dexed"].State) != "its sound" {
		t.Errorf("the state from the library: %v %v", saved, probs)
	}
	probs, missing := sf.Check()
	if !missing || len(probs) != 1 || !strings.Contains(probs[0].Text, "presets/gone.fxp") {
		t.Errorf("a file the library lacks: %v %v", probs, missing)
	}
	sf.Prints["states/bell.state"] = "ffffffffffffffff"
	if probs, _ := sf.Check(); len(probs) != 2 {
		t.Errorf("a changed file should be told of: %v", probs)
	}
}

// The library's files no sound file names are set aside, not deleted.
func TestUnusedLibraryFiles(t *testing.T) {
	data := t.TempDir()
	t.Setenv("SUSYNTH_GLICOL_DATA", data)
	for _, n := range []string{"states/a.state", "states/b.state", "presets/X/p.fxp"} {
		if _, err := Keep(n, []byte(n)); err != nil {
			t.Fatal(err)
		}
	}
	sets := filepath.Join(data, "sets", "deep")
	if err := os.MkdirAll(sets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sets, "s"+Ext), []byte("state \"A\" states/a.state\nlead plays X preset lib:presets/X/p.fxp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sounds := SoundFiles(filepath.Join(data, "sets"))
	un, err := Unused(sounds)
	if err != nil || len(un) != 1 || un[0] != "states/b.state" {
		t.Fatalf("unused: %v %v (sound files %v)", un, err, sounds)
	}
	dest, err := SetAside(un, "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "states", "b.state")); err != nil {
		t.Errorf("it should be set aside, not deleted: %v", err)
	}
	if left, _ := LibraryFiles(); len(left) != 2 {
		t.Errorf("the library after: %v", left)
	}
	if un, _ := Unused(sounds); len(un) != 0 {
		t.Errorf("set aside is not in the library: %v", un)
	}
	bad := filepath.Join(sets, "bad"+Ext)
	if err := os.Mkdir(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Unused(append(sounds, bad)); err == nil {
		t.Error("a sound file that cannot be read leaves nothing unused")
	}
}

func TestSetGainWinsOverSoundFile(t *testing.T) {
	sf, _ := Parse(strings.NewReader("lead gain +6\npad gain -3\n"))
	got := sf.Merge("// lead gain 2\nlead: sin 1", "//")
	if strings.Contains(got, "lead gain +6") || !strings.Contains(got, "// pad gain -3") {
		t.Errorf("the set's gain line wins:\n%s", got)
	}
}
