package soundfile

import (
	"path/filepath"
	"strings"
	"testing"
)

// A sound file comes with a song, from whoever made it. Whatever is in it,
// it is read without a panic, and every file it has susynth open by a
// library name is inside the library.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"lead plays Surge XT preset lib:presets/Deep.fxp\nstate \"Dexed\" states/bell.state\nmix lead level 0.7 mute filter 3\nmix master volume 0.8\nfile presets/Deep.fxp 9f2c9f2c\n",
		"lead plays x preset lib:../../secret\nstate \"D\" ../x\nstate \"D\" /etc/passwd\npreset \"D\" lib:/etc/passwd\nfile ~/x 9f2c9f2c\n",
		"state \"D\" states/..\nstate \"D\" a/../../b\nstate \"D\" .\npreset \"D\" lib:a/../../../b\nlib:lib:../x\n",
		"mix a level nan\nmix a level 1e999\nmix a filter -1\nmix master volume nan\nmix a filter 1e18\n",
		"take lead 1 · 4 notes over 2 bars · keys · 2026-12-25 10:00 · in use\nmidi cc 20 level lead # fader 1\n",
		"// lead plays a preset lib:x lib:../y\n", "set \"a\" \"b\" 1\nlfo \"a\" \"b\" sine\n", "\"", "", "state", "mix", "file x",
	} {
		f.Add(seed, "// lead plays Surge XT\nlead: seq 60 >> sawsynth 0.1 0.1\n")
	}
	f.Fuzz(func(t *testing.T, text, code string) {
		t.Setenv("SUSYNTH_DATA", "/library-of-the-test")
		sf, err := Parse(strings.NewReader(text))
		if err != nil || sf == nil {
			return
		}
		root := Library()
		inside := func(name string) {
			if rel, err := filepath.Rel(root, libPath(name)); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
				t.Fatalf("%q is outside the library, and was taken from\n%s", name, text)
			}
		}
		for _, name := range sf.Uses() {
			inside(name)
		}
		for name := range sf.Prints {
			inside(name)
		}
		for _, tr := range sf.Tracks {
			if tr.Level != tr.Level || tr.Level < 0 || tr.Level > 1.5 || tr.Filter < 0 || tr.Filter > 1000 {
				t.Fatalf("a track begins at %+v, from\n%s", tr, text)
			}
		}
		// its lines go after the set's, which keep their numbers
		merged := sf.Merge(code, "//")
		if n := strings.Count(strings.TrimRight(code, "\n"), "\n"); strings.Count(merged, "\n") < n {
			t.Fatalf("a merge lost lines of the set")
		}
	})
}
