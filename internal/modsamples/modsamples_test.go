package modsamples

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/synth"
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, text := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(text))
	}
	zw.Close()
	return buf.Bytes()
}

// module makes a module that brings samples, in a folder to add from.
func module(t *testing.T, name string, zipped []byte, sum string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "reader.wasm"), []byte("\x00asmR"), 0o644)
	os.WriteFile(filepath.Join(dir, "samples.zip"), zipped, 0o644)
	if sum == "" {
		h := sha256.Sum256(zipped)
		sum = hex.EncodeToString(h[:])
	}
	man, _ := json.Marshal(modules.Manifest{
		Susynth: 1, Name: name, Kind: modules.KindLanguage, Version: "1.0.0", Extensions: []string{"." + name},
		Files: map[string]modules.File{"reader": {Name: "reader.wasm"}, Role: {Name: "samples.zip", SHA256: sum}},
	})
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), man, 0o644)
	return dir
}

// An archive's samples are its FLAC files by name; what is not a sample
// by its name is passed over, and a path that leads out is not followed.
func TestAnArchiveOfSamples(t *testing.T) {
	a, err := Read(archive(t, map[string]string{
		"kick.flac": "K", "snare_2.flac": "S", "notes.txt": "n", "sub/hat.flac": "h", "../out.flac": "o", ".hidden.flac": "x", "Loud Name.flac": "l",
	}))
	if err != nil || strings.Join(a.Names(), " ") != "kick snare_2" {
		t.Fatalf("%v %v", a.Names(), err)
	}
	if b, err := a.FLAC("kick"); err != nil || string(b) != "K" {
		t.Errorf("kick: %q %v", b, err)
	}
	if _, err := a.FLAC("out"); err == nil {
		t.Error("a sample from outside the archive")
	}
	if _, err := Read([]byte("not a zip")); err == nil {
		t.Error("what is no archive was read")
	}
}

// The samples of the added modules are one set, read when first asked
// for; a module whose archive is not the one it names is passed over, and
// that is said. The program plays a module's sample as it plays its own.
func TestTheSamplesOfAddedModules(t *testing.T) {
	zipped, err := modtest.GlicolSamples() // a real file to put in a module of the test's own
	if err != nil {
		t.Fatal(err)
	}
	glicol, err := Read(zipped)
	if err != nil {
		t.Fatal(err)
	}
	borrowed, err := glicol.FLAC("808bd")
	if err != nil {
		t.Fatal(err)
	}
	real := string(borrowed)
	dir := filepath.Join(t.TempDir(), "modules")
	if _, err := modules.Add(dir, module(t, "drums", archive(t, map[string]string{"thump.flac": real, "kick.flac": "first"}), ""), false); err != nil {
		t.Fatal(err)
	}
	if _, err := modules.Add(dir, module(t, "more", archive(t, map[string]string{"kick.flac": "second", "clap.flac": "C"}), ""), false); err != nil {
		t.Fatal(err)
	}
	changed, err := modules.Add(dir, module(t, "changed", archive(t, map[string]string{"x.flac": "X"}), ""), false)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(changed.Dir, "samples.zip"), archive(t, map[string]string{"y.flac": "Y"}), 0o644)

	m := FromModules(func() string { return dir })
	if got := strings.Join(m.Names(), " "); got != "clap kick thump" {
		t.Errorf("names: %s", got)
	}
	if b, _ := m.FLAC("kick"); string(b) != "first" {
		t.Errorf("a name two modules have: %q", b)
	}
	if notes := strings.Join(m.Notes(), "\n"); !strings.Contains(notes, "the changed module: samples.zip is not the file its module says it is") {
		t.Errorf("said: %s", notes)
	}
	// the program plays it: a module's sample is known by its name
	old := synth.UseSampleSets(m)
	t.Cleanup(func() { synth.UseSampleSets(old...) })
	if !synth.IsBuiltinSample("thump") || synth.IsBuiltinSample("808bd") {
		t.Errorf("the program's samples: %v", synth.BuiltinSamples())
	}
	if word, err := synth.BuiltinWord("thump"); err != nil || word != "@sp.thump" {
		t.Errorf("playing it: %q %v", word, err)
	}
	if secs, ok := synth.SampleSeconds("thump"); !ok || secs <= 0 {
		t.Errorf("its length: %v %v", secs, ok)
	}
	// no modules: no samples, and nothing breaks
	if none := FromModules(func() string { return filepath.Join(t.TempDir(), "none") }); len(none.Names()) != 0 {
		t.Error("samples from no modules")
	}
}
