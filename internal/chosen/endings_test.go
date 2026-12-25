package chosen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// A set's file, its name and what is kept beside it go by its language's
// ending. With no other language they are what they always were.
func TestASetIsCalledByItsFile(t *testing.T) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	type names struct{ file, name, back, stem string }
	try := func(what string, all []names) {
		t.Helper()
		for _, w := range all {
			if got := SetName("/sets/" + w.file); got != w.name {
				t.Errorf("%s: the set in %s is called %s, want %s", what, w.file, got, w.name)
			}
			if got := SetFile(w.name); got != w.back {
				t.Errorf("%s: the set %s is in %s, want %s", what, w.name, got, w.back)
			}
			if got := Stem("/sets/" + w.file); got != "/sets/"+w.stem {
				t.Errorf("%s: beside %s: %s, want %s", what, w.file, got, w.stem)
			}
			if got := OfStem("/sets/" + w.stem); w.back == w.file && got != "/sets/"+w.file {
				t.Errorf("%s: %s is of %s, want %s", what, w.stem, got, w.file)
			}
		}
	}
	asEver := []names{
		{"night.glicol", "night", "night.glicol", "night"},
		{"night.v2.glicol", "night.v2", "night.v2.glicol", "night.v2"},
		{"night.txt", "night.txt", "night.txt.glicol", "night"},
		{"night", "night", "night.glicol", "night"},
	}
	try("alone", asEver)
	try("alone", []names{{"door.knock", "door.knock", "door.knock.glicol", "door"}})
	if got := strings.Join(Endings(), " "); got != ".glicol" || IsSet("door.knock") || !IsSet("night.glicol") {
		t.Errorf("alone the endings are %s", got)
	}

	dir := filepath.Join(modules.Dir(), "knock")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(`{"susynth":1,"name":"knock","kind":"language","version":"1","extensions":[".knock",".kn"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	try("with another", asEver)
	try("with another", []names{{"door.knock", "door.knock", "door.knock", "door.knock"}, {"door.kn", "door.kn", "door.kn", "door.kn"}})
	if got := strings.Join(Endings(), " "); got != ".glicol .knock .kn" || !IsSet("door.knock") || IsSet("door.rb") {
		t.Errorf("with another the endings are %s", got)
	}
	if a, b := Numbered("night", 2), Numbered("door.knock", 2); a != "night-2" || b != "door-2.knock" {
		t.Errorf("another beside them: %s, %s", a, b)
	}
}
