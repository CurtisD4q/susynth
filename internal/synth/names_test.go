package synth

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/susynth/internal/testsamples"
)

// No sample plays under the name of another: not \808ch for \808hh, as
// one did, nor any other for a name there is none by.
func TestUnknownNamesStayUnknown(t *testing.T) {
	old := UseSampleSets(called{"808ch"})
	t.Cleanup(func() { UseSampleSets(old...) })
	if sm, err := GlicolSample("808ch"); err != nil || sm == nil {
		t.Fatalf("808ch: %v, %v", sm, err)
	}
	for _, n := range []string{"808hh", "808HH", "808CH", "casio", "bd", "bass1", "nosuch"} {
		if sm, err := GlicolSample(n); sm != nil || err != nil {
			t.Errorf("%s: %v, %v", n, sm, err)
		}
		if files, builtin := SampleFiles(n); builtin || len(files) > 0 {
			t.Errorf("%s has files: %v %v", n, files, builtin)
		}
	}
}

// called is one of the tests' samples under another name.
type called struct{ name string }

func (c called) Names() []string           { return []string{c.name} }
func (called) FLAC(string) ([]byte, error) { return testsamples.Set{}.FLAC(testsamples.Hat) }

// \kick_0, as Glicol's own sp example writes it, is the first file of a
// module's \kick: \kick itself. Only _0, and only for a module's samples.
func TestFirstFileOfAModulesSample(t *testing.T) {
	sm, err := GlicolSample(testsamples.Kick + "_0")
	if err != nil || sm == nil || len(sm.Data) == 0 {
		t.Fatalf("its first file: %v, %v", sm, err)
	}
	for _, n := range []string{testsamples.Kick + "_1", "nosuch_0"} {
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
