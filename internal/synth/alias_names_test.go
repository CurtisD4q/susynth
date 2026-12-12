package synth

import (
	"os"
	"path/filepath"
	"testing"
)

// Every alias plays a sample that is really carried, and is
// not a name Glicol's own set already has.
func TestAliasesPlay(t *testing.T) {
	for _, p := range SampleAliases() {
		if _, own := builtinInfo()[p[0]]; own {
			t.Errorf("\\%s is one of Glicol's own samples: it needs no alias", p[0])
		}
		sm, err := GlicolSample(p[0])
		if err != nil || sm == nil || len(sm.Data) == 0 {
			t.Errorf("\\%s -> %s: %v, %v", p[0], p[1], sm, err)
		}
	}
}

func TestUnknownNamesStayUnknown(t *testing.T) {
	for _, n := range []string{"casio", "bd", "bass1", "nosuch"} {
		if sm, err := GlicolSample(n); sm != nil || err != nil {
			t.Errorf("%s: %v, %v", n, sm, err)
		}
	}
}

func TestAliasIsCaseBlind(t *testing.T) {
	if to, ok := SampleAlias("808HH"); !ok || to != "808ch" {
		t.Errorf("808HH -> %q, %v", to, ok)
	}
}

// \808bd_0, as Glicol's own sp example writes it, is \808bd's first file:
// \808bd itself. Only _0, and only for Glicol's own samples.
func TestFirstFileOfAGlicolSample(t *testing.T) {
	sm, err := GlicolSample("808bd_0")
	if err != nil || sm == nil || len(sm.Data) == 0 {
		t.Fatalf("808bd_0: %v, %v", sm, err)
	}
	for _, n := range []string{"808bd_1", "nosuch_0"} {
		if sm, err := GlicolSample(n); sm != nil || err != nil {
			t.Errorf("%s: %v, %v", n, sm, err)
		}
	}
}

// A file in the samples folder is found by the name glicol.org gives one
// dropped on it: lower case, _ for a space, and _ for - as well as -.
func TestSamplesFolderNamesAsGlicolOrgDoes(t *testing.T) {
	dir := t.TempDir()
	wav := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, testWAV(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wav(filepath.Join(dir, "My Kick.wav"))
	wav(filepath.Join(dir, "snare-1.wav"))
	wav(filepath.Join(dir, "Bass#.WAV"))
	wav(filepath.Join(dir, "my-kit", "a.wav"))
	wav(filepath.Join(dir, "my-kit", "b.wav"))
	if _, _, err := LoadSamples(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { LoadSamples(t.TempDir()) })
	for _, n := range []string{"my_kick", "snare-1", "snare_1", "bass_sharp_", "my-kit", "my_kit", "my_kit_1", "my-kit_1"} {
		if sm, err := GlicolSample(n); err != nil || sm == nil {
			t.Errorf("\\%s: %v, %v", n, sm, err)
		}
	}
	if sm, _ := GlicolSample("my_kit_2"); sm != nil {
		t.Error("\\my_kit_2: the kit has two files")
	}
}

// testWAV is a short 16-bit mono WAV.
func testWAV() []byte {
	const frames = 64
	b := []byte("RIFF")
	le := func(v uint32, n int) {
		for i := 0; i < n; i++ {
			b = append(b, byte(v>>(8*i)))
		}
	}
	le(36+frames*2, 4)
	b = append(b, "WAVEfmt "...)
	le(16, 4)
	le(1, 2)
	le(1, 2)
	le(48000, 4)
	le(48000*2, 4)
	le(2, 2)
	le(16, 2)
	b = append(b, "data"...)
	le(frames*2, 4)
	for i := 0; i < frames; i++ {
		le(uint32(uint16(int16(8000))), 2)
	}
	return b
}
