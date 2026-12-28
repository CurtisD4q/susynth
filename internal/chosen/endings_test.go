package chosen

import (
	"os"
	"path/filepath"
	"slices"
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
		{"night.txt.glicol", "night.txt", "night.txt.glicol", "night.txt"},
		{"night.txt", "./night.txt", "night.txt", "night.txt.file"},
		{"night", "./night", "night", "night.file"},
	}
	try("alone", asEver)
	try("alone", []names{{"door.knock.glicol", "door.knock", "door.knock.glicol", "door.knock"}})
	if got := strings.Join(Endings(), " "); got != ".glicol" || IsSet("door.knock") || !IsSet("night.glicol") {
		t.Errorf("alone the endings are %s", got)
	}

	dir := filepath.Join(modules.Dir(), "knock")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(`{"susynth":1,"name":"knock","kind":"language","version":"1","extensions":[".knock",".kn"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	try("with another", asEver)
	try("with another", []names{{"door.knock", "door.knock", "door.knock", "door.knock"}, {"door.kn", "door.kn", "door.kn", "door.kn"},
		{"door.knock.glicol", "door.knock.glicol", "door.knock.glicol", "door.knock.glicol"}})
	if got := strings.Join(Endings(), " "); got != ".glicol .knock .kn" || !IsSet("door.knock") || IsSet("door.rb") {
		t.Errorf("with another the endings are %s", got)
	}
	if a, b := Numbered("night.glicol", 2), Numbered("door.knock", 2); a != "night-2.glicol" || b != "door-2.knock" {
		t.Errorf("another beside them: %s, %s", a, b)
	}
}

// Two sets that are two files never have one name, nor one file kept beside
// them, and each name and each such file leads back to its own set: with no
// other language, with some, and with one taken away since.
func TestNoTwoSetsHaveOneName(t *testing.T) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	sets := filepath.Join(data, "sets")
	os.MkdirAll(sets, 0o755)
	var files []string
	for _, first := range []string{"door", "door.knock", "door.rb", "door.kn", "door.txt", "door.v2", "door.file", "door.state", "door.sound", "door.glicol", "Door", "door ", "door-2", "1", ".door", ""} {
		for _, then := range []string{"", ".glicol", ".knock", ".rb", ".txt", ".file", ".GLICOL", ".glicol.glicol", ".knock.glicol", ".rb.glicol", ".glicol.knock", ".knock.glicol.glicol", ".file.glicol", ".txt.glicol"} {
			if f := first + then; f != "" && !slices.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	language := func(name, endings string) {
		dir := filepath.Join(modules.Dir(), name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(`{"susynth":1,"name":"`+name+`","kind":"language","version":"1","extensions":[`+endings+`],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	}
	check := func(when string) {
		t.Helper()
		names, stems := map[string]string{}, map[string]string{}
		for _, f := range files {
			at := filepath.Join(sets, f)
			name, stem := SetName(at), Stem(at)
			if other, taken := names[name]; taken {
				t.Errorf("%s: %q and %q are both called %q", when, f, other, name)
			}
			if other, taken := stems[stem]; taken {
				t.Errorf("%s: %q and %q both have %q beside them", when, f, other, filepath.Base(stem))
			}
			names[name], stems[stem] = f, f
			if got := SetFile(name); got != f {
				t.Errorf("%s: the set in %q is called %q, which is %q", when, f, name, got)
			}
			if got := OfStem(stem); got != at {
				t.Errorf("%s: %q is kept beside %q, and is taken for %q's", when, filepath.Base(stem), f, filepath.Base(got))
			}
		}
	}
	check("with no other language")
	language("knock", `".knock",".kn"`)
	check("with knock")
	language("ruby", `".rb"`)
	check("with knock and ruby")
	for _, f := range files {
		os.WriteFile(filepath.Join(sets, f), nil, 0o644)
	}
	check("with every file there")
	os.RemoveAll(modules.Dir())
	names, stems := map[string]string{}, map[string]string{}
	for _, f := range files { // the files are there, and the languages are not
		at := filepath.Join(sets, f)
		if other, taken := names[SetName(at)]; taken {
			t.Errorf("taken away: %q and %q are both called %q", f, other, SetName(at))
		}
		if other, taken := stems[Stem(at)]; taken {
			t.Errorf("taken away: %q and %q both have %q beside them", f, other, Stem(at))
		}
		names[SetName(at)], stems[Stem(at)] = f, f
	}
}

// A name kept from before a language was added is still the set it was, as
// long as the other language has none of that name.
func TestANameFromBeforeALanguageWasAdded(t *testing.T) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	dir := filepath.Join(modules.Dir(), "ruby")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(`{"susynth":1,"name":"ruby","kind":"language","version":"1","extensions":[".rb"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	os.WriteFile(filepath.Join(data, "beat.rb.glicol"), nil, 0o644)
	if got := Find(data, "beat.rb"); got != filepath.Join(data, "beat.rb.glicol") {
		t.Errorf("beat.rb is %s", got)
	}
	os.WriteFile(filepath.Join(data, "beat.rb"), nil, 0o644)
	if got := Find(data, "beat.rb"); got != filepath.Join(data, "beat.rb") {
		t.Errorf("with one of that name beat.rb is %s", got)
	}
}

// A set whose name changed because a language was added, or taken away, has
// the files it had, for as long as no other set is called that and it has
// none under its own name.
func TestASetKeepsItsFilesWhenALanguageComesOrGoes(t *testing.T) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	sets := filepath.Join(data, "sets")
	os.MkdirAll(sets, 0o755)
	at := func(name string) string { return filepath.Join(sets, name) }
	put := func(name, text string) { os.WriteFile(at(name), []byte(text), 0o644) }
	has := func(name string) string { b, _ := os.ReadFile(at(name)); return string(b) }
	is := func(when, set, want string) {
		t.Helper()
		if got := Beside(at(set), ".state"); got != at(want) {
			t.Errorf("%s: the state of %s is %s, want %s", when, set, filepath.Base(got), want)
		}
		if got := OfKept(at(strings.TrimSuffix(want, ".state"))); has(want) != "" && got != at(set) {
			t.Errorf("%s: %s is taken for that of %s, want %s", when, want, filepath.Base(got), set)
		}
	}
	dir := filepath.Join(modules.Dir(), "knock")
	add := func() {
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(`{"susynth":1,"name":"knock","kind":"language","version":"1","extensions":[".knock"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	}

	put("beat.knock.glicol", "a set")
	put("night.glicol", "a set")
	is("alone, with none", "beat.knock.glicol", "beat.knock.state")
	put("beat.knock.state", "beat's")
	put("beat.knock.sound", "beat's sound")
	add()
	is("knock added", "beat.knock.glicol", "beat.knock.state")
	is("knock added", "night.glicol", "night.state")

	// a set that is called what it was takes the name, not the files
	if moved, err := MakeRoom(at("night.glicol")); err != nil || moved != nil {
		t.Errorf("a set that is there made room: %v %v", moved, err)
	}
	moved, err := MakeRoom(at("beat.knock"))
	if want := at("beat.knock.glicol.state") + " " + at("beat.knock.glicol.sound"); err != nil || strings.Join(moved, " ") != want {
		t.Errorf("moved %v (%v), want %s", moved, err, want)
	}
	put("beat.knock", "a knock set")
	if has("beat.knock.state") != "" || has("beat.knock.glicol.state") != "beat's" || has("beat.knock.glicol.sound") != "beat's sound" {
		t.Error("its files were not all moved")
	}
	is("both there", "beat.knock", "beat.knock.state")
	is("both there", "beat.knock.glicol", "beat.knock.glicol.state")
	put("beat.knock.state", "knock's")
	is("both there with a state each", "beat.knock", "beat.knock.state")
	is("both there with a state each", "beat.knock.glicol", "beat.knock.glicol.state")
	os.Remove(at("beat.knock.glicol.state"))
	is("its own gone, and the other's there", "beat.knock.glicol", "beat.knock.glicol.state")

	// and the other way about: written while knock was there
	os.Remove(at("beat.knock"))
	os.Remove(at("beat.knock.state"))
	put("beat.knock.glicol.state", "beat's")
	os.RemoveAll(dir)
	is("knock taken away", "beat.knock.glicol", "beat.knock.glicol.state")
	put("beat.knock.state", "newer")
	is("knock taken away, one of its own", "beat.knock.glicol", "beat.knock.state")
	os.Remove(at("beat.knock.state"))
	put("beat.knock.glicol.glicol", "another set")
	is("another is called that", "beat.knock.glicol", "beat.knock.state")
}
