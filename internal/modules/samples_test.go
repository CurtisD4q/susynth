package modules

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The samples of a language's module are listed by the names that its sets call them, with the endings of those sets. What
// is no sound is not one, and a module whose file is damaged, or that is no language, lists none.
func TestTheSamplesOfAModule(t *testing.T) {
	dir := t.TempDir()
	module := func(name, kind, more, role string, files ...string) {
		t.Helper()
		d := filepath.Join(dir, name)
		os.Mkdir(d, 0o755)
		out, err := os.Create(filepath.Join(d, "s.zip"))
		if err != nil {
			t.Fatal(err)
		}
		if files == nil {
			out.WriteString("no zip")
		} else {
			z := zip.NewWriter(out)
			for _, f := range files {
				z.Create(f)
			}
			z.Close()
		}
		out.Close()
		sum := "0000000000000000000000000000000000000000000000000000000000000000"
		os.WriteFile(filepath.Join(d, "h"), nil, 0o755)
		os.WriteFile(filepath.Join(d, "module.json"), []byte(`{"susynth":2,"name":"`+name+`","kind":"`+kind+`",`+more+`"version":"1","files":{"helper-linux-amd64":{"name":"h","sha256":"`+sum+`"},"reader":{"name":"r"},"`+role+`":{"name":"s.zip"}}}`), 0o644)
		os.WriteFile(filepath.Join(d, "r"), nil, 0o644)
	}
	module("one", "language", `"extensions":[".one"],`, "one-samples", "b.flac", "a.wav", "about.txt", "b.wav", "bad\x1b.wav")
	module("two", "language", `"extensions":[".two"],`, "samples")
	module("fx", "effects", "", "samples", "c.flac")
	got := SampleSets(dir)
	if len(got) != 1 || got[0].Module != "one" || !slices.Equal(got[0].Extensions, []string{".one"}) || !slices.Equal(got[0].Names, []string{"a", "b"}) {
		t.Errorf("%+v", got)
		for _, f := range Named(dir) {
			t.Log(f.Name, f.Err)
		}
	}
}
