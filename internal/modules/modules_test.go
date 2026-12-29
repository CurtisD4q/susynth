package modules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// write makes a module's folder: its manifest, as m or as raw text, and
// the files given.
func write(t *testing.T, dir string, m any, files map[string]string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var b []byte
	if s, ok := m.(string); ok {
		b = []byte(s)
	} else {
		b, _ = json.Marshal(m)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func taps() Manifest {
	return Manifest{
		Susynth: 1, Name: "taps", Kind: KindLanguage, Version: "0.1.0", About: "Knocks on a door.",
		License: "MIT", Source: "https://example.org/taps", Extensions: []string{".taps"},
		Files: map[string]File{"reader": {Name: "reader.wasm", SHA256: sum("\x00asmREADER")}, "extra": {Name: "engine.wasm"}},
	}
}

var tapsFiles = map[string]string{"reader.wasm": "\x00asmREADER", "engine.wasm": "ENGINE"}

func TestAModuleIsReadAndChecked(t *testing.T) {
	dir := write(t, filepath.Join(t.TempDir(), "taps"), taps(), tapsFiles)
	m, err := Read(dir)
	if err != nil || m.Name != "taps" || m.Dir != dir || m.Files["extra"].Name != "engine.wasm" {
		t.Fatalf("%+v %v", m, err)
	}
	for why, change := range map[string]func(*Manifest){
		"form":                                func(m *Manifest) { m.Susynth = 0 },
		"later susynth":                       func(m *Manifest) { m.Susynth = Format + 1 },
		"name":                                func(m *Manifest) { m.Name = "../taps" },
		"name is not":                         func(m *Manifest) { m.Name = "Taps" },
		"knows a language, effects, and both": func(m *Manifest) { m.Kind = "engine" },
		"version":                             func(m *Manifest) { m.Version = "" },
		"more than a line":                    func(m *Manifest) { m.About = "a\nb" },
		"too long":                            func(m *Manifest) { m.About = "a\x1b[2J" },
		"names no files":                      func(m *Manifest) { m.Files = nil },
		"ending of its files":                 func(m *Manifest) { m.Extensions = nil },
		"not a file ending":                   func(m *Manifest) { m.Extensions = []string{"taps"} },
		`"reader" file`:                       func(m *Manifest) { delete(m.Files, "reader") },
		"plain file name":                     func(m *Manifest) { m.Files["extra"] = File{Name: "../engine.wasm"} },
		"not a plain file name":               func(m *Manifest) { m.Files["extra"] = File{Name: "sub/engine.wasm"} },
		"a plain file name":                   func(m *Manifest) { m.Files["extra"] = File{Name: "Module.JSON"} },
		"named twice":                         func(m *Manifest) { m.Files["extra"] = File{Name: "READER.wasm"} },
		"hex digits":                          func(m *Manifest) { m.Files["extra"] = File{Name: "engine.wasm", SHA256: "abc"} },
		"sha256 differs":                      func(m *Manifest) { m.Files["extra"] = File{Name: "engine.wasm", SHA256: sum("OTHER")} },
		"it has no":                           func(m *Manifest) { m.Files["extra"] = File{Name: "missing.wasm"} },
		"what a file is for":                  func(m *Manifest) { m.Files["Bad Role"] = File{Name: "engine2.wasm"} },
	} {
		bad := taps()
		change(&bad)
		_, err := Read(write(t, filepath.Join(t.TempDir(), "taps"), bad, tapsFiles))
		if err == nil || !strings.Contains(err.Error(), strings.TrimSuffix(why, " is not")) {
			t.Errorf("%s: %v", why, err)
		}
	}
	// what is not JSON, says more than is known, or is not there
	for why, text := range map[string]string{
		"not read":  "{",
		"is not re": `{"susynth":1,"name":"taps","kind":"language","version":"1","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm","run":"rm -rf"}}}`,
		"it needs a later susynth (it needs interface 99, and this one has 1)":                `{"susynth":1,"needs":99,"name":"taps","kind":"language","version":"1","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`,
		"it needs a later susynth (it needs comment-end, sung, which this one does not know)": `{"susynth":1,"needs-also":["comment-end","sung"],"name":"taps","kind":"language","version":"1","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`,
		"what it needs also": `{"susynth":1,"needs-also":["a\u001b[31m"],"name":"taps","kind":"language","version":"1","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`,
	} {
		if _, err := Read(write(t, filepath.Join(t.TempDir(), "taps"), text, tapsFiles)); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", why, err)
		}
	}
	if _, err := Read(t.TempDir()); err == nil || !strings.Contains(err.Error(), "it has no module.json") {
		t.Errorf("an empty folder: %v", err)
	}
}

// A file a module names is a plain file in its folder: a link out of the
// folder is not followed, and neither is a manifest that is one.
func TestAModulesFilesAreNotLinks(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(secret, []byte("READER"), 0o600)
	dir := write(t, filepath.Join(t.TempDir(), "taps"), taps(), map[string]string{"engine.wasm": "ENGINE"})
	if err := os.Symlink(secret, filepath.Join(dir, "reader.wasm")); err != nil {
		t.Skip(err)
	}
	if _, err := Read(dir); err == nil || !strings.Contains(err.Error(), "not a plain file") {
		t.Errorf("a linked file: %v", err)
	}
	if _, err := Add(t.TempDir(), dir, false); err == nil {
		t.Error("a module with a link in it was added")
	}
	linked := filepath.Join(t.TempDir(), "taps")
	os.Mkdir(linked, 0o755)
	os.Symlink(filepath.Join(dir, ManifestFile), filepath.Join(linked, ManifestFile))
	if _, err := Read(linked); err == nil || !strings.Contains(err.Error(), "not a plain file") {
		t.Errorf("a linked manifest: %v", err)
	}
}

func TestModulesAreAddedListedAndRemoved(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modules")
	if List(dir) != nil {
		t.Error("a folder that is not there has modules")
	}
	src := write(t, filepath.Join(t.TempDir(), "any-name"), taps(), tapsFiles)
	os.WriteFile(filepath.Join(src, "notes.txt"), []byte("not named"), 0o644)
	os.Mkdir(filepath.Join(src, ".git"), 0o755)
	m, err := Add(dir, src, false)
	if err != nil || m.Dir != filepath.Join(dir, "taps") {
		t.Fatal(m, err)
	}
	ents, _ := os.ReadDir(m.Dir)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "engine.wasm module.json reader.wasm" {
		t.Errorf("what was copied: %v", names)
	}
	if _, err := Add(dir, src, false); !errors.Is(err, ErrExists) {
		t.Errorf("added twice: %v", err)
	}
	// a newer one takes its place, whole
	newer := taps()
	newer.Version = "0.2.0"
	delete(newer.Files, "extra")
	src2 := write(t, filepath.Join(t.TempDir(), "taps"), newer, map[string]string{"reader.wasm": "\x00asmREADER"})
	if m, err := Add(dir, src2, true); err != nil || m.Version != "0.2.0" {
		t.Fatal(m, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "taps", "engine.wasm")); err == nil {
		t.Error("a file of the module replaced is still there")
	}
	// one that is wrong is not added, and leaves what is there as it is
	bad := taps()
	bad.Files["reader"] = File{Name: "reader.wasm", SHA256: sum("NOT IT")}
	if _, err := Add(dir, write(t, filepath.Join(t.TempDir(), "taps"), bad, tapsFiles), true); err == nil {
		t.Error("a module whose file is not what it says was added")
	}
	// a second language, one that claims the first's files, and a broken folder
	knock := taps()
	knock.Name, knock.Extensions = "knock", []string{".knock", ".taps"}
	if _, err := Add(dir, write(t, filepath.Join(t.TempDir(), "k"), knock, tapsFiles), false); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "broken"), "{", nil)
	write(t, filepath.Join(dir, "renamed"), taps(), tapsFiles)
	os.WriteFile(filepath.Join(dir, "a-file"), nil, 0o644)
	got := List(dir)
	if len(got) != 4 || got[0].Name != "broken" || got[0].Err == nil || got[1].Name != "knock" || got[1].Err != nil ||
		got[2].Name != "renamed" || got[2].Err == nil || !strings.Contains(got[2].Err.Error(), "its folder renamed") ||
		got[3].Name != "taps" || got[3].Err != nil || got[3].Version != "0.2.0" {
		t.Fatalf("listed: %+v", got)
	}
	good, clashes := Languages(dir)
	if len(good) != 2 || len(clashes) != 1 || !strings.Contains(clashes[0], "knock and taps both read .taps files: knock has them") {
		t.Errorf("languages: %+v %v", good, clashes)
	}
	left, _ := os.ReadDir(dir)
	for _, e := range left {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("%s was left behind", e.Name())
		}
	}
	// removing
	for _, bad := range []string{"", "..", "../modules", "a/b", "Taps", "a-file", "nothing"} {
		if err := Remove(dir, bad); err == nil {
			t.Errorf("removed %q", bad)
		}
	}
	if err := Remove(dir, "broken"); err != nil {
		t.Error(err)
	}
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "keep"), nil, 0o644)
	if os.Symlink(outside, filepath.Join(dir, "linked")) == nil {
		if err := Remove(dir, "linked"); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
			t.Error("removing a link took what it led to")
		}
	}
	if name := Had(dir, ".taps"); name != "" {
		t.Errorf("%s had .taps before it was taken away", name)
	}
	if err := Remove(dir, "taps"); err != nil || len(List(dir)) != 2 {
		t.Errorf("remove: %v %+v", err, List(dir))
	}
	if had, none := Had(dir, ".TAPS"), Had(dir, ".glicol"); had != "taps" || none != "" {
		t.Errorf("who had .taps: %q, and .glicol: %q", had, none)
	}
}

// A module of effects holds a helper program for each system it runs on:
// it needs no reader and has no file endings, each program must be the
// one its manifest names, and one added can be run.
func TestAModuleOfEffects(t *testing.T) {
	fx := Manifest{
		Susynth: 1, Name: "echoes", Kind: KindEffects, Version: "1.0.0",
		Files: map[string]File{
			"helper-linux-amd64": {Name: "echoes-linux-amd64", SHA256: sum("ELF")},
			"helper-linux-arm64": {Name: "echoes-linux-arm64", SHA256: sum("ARM")},
		},
	}
	files := map[string]string{"echoes-linux-amd64": "ELF", "echoes-linux-arm64": "ARM"}
	dir := filepath.Join(t.TempDir(), "modules")
	m, err := Add(dir, write(t, filepath.Join(t.TempDir(), "echoes"), fx, files), false)
	if err != nil || !m.Runs() {
		t.Fatal(m, err)
	}
	path, ok := m.Helper("linux", "amd64")
	if st, err := os.Stat(path); !ok || err != nil || st.Mode().Perm()&0o100 == 0 || filepath.Base(path) != "echoes-linux-amd64" {
		t.Errorf("its helper: %s %v %v", path, ok, err)
	}
	if _, ok := m.Helper("windows", "amd64"); ok {
		t.Error("a helper for a system it has none for")
	}
	if good, _ := Languages(dir); len(good) != 0 {
		t.Errorf("effects were listed as a language: %+v", good)
	}
	for why, change := range map[string]func(*Manifest){
		"does not give its sha256": func(m *Manifest) { m.Files["helper-linux-amd64"] = File{Name: "echoes-linux-amd64"} },
		"sha256 differs": func(m *Manifest) {
			m.Files["helper-linux-amd64"] = File{Name: "echoes-linux-amd64", SHA256: sum("OTHER")}
		},
		"have a helper program":    func(m *Manifest) { m.Files = map[string]File{"notes": {Name: "echoes-linux-arm64"}} },
		"only a language has file": func(m *Manifest) { m.Extensions = []string{".echo"} },
	} {
		bad := fx
		bad.Files = map[string]File{}
		for k, v := range fx.Files {
			bad.Files[k] = v
		}
		change(&bad)
		if _, err := Read(write(t, filepath.Join(t.TempDir(), "echoes"), bad, files)); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", why, err)
		}
	}
	lang := taps()
	if lang.Runs() {
		t.Error("a language with no helper is said to run a program")
	}
}

// What a module is can be asked without reading its files, and says
// nothing of whether they are right: that is List's and Read's to say.
// What Take gives is the bytes it held to the sha256, whenever the file
// was changed.
func TestAModulesFilesAreReadWhenTheyAreUsed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modules")
	m, err := Add(dir, write(t, filepath.Join(t.TempDir(), "taps"), taps(), tapsFiles), false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Take("reader")
	if want, rerr := os.ReadFile(filepath.Join(m.Dir, m.Files["reader"].Name)); err != nil || rerr != nil || string(b) != string(want) {
		t.Fatalf("Take gives %d bytes, %v", len(b), err)
	}
	if _, err := m.Take("samples"); err == nil {
		t.Error("a file it does not name was taken")
	}

	path := filepath.Join(m.Dir, m.Files["reader"].Name)
	if err := os.WriteFile(path, append(b, 'x'), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Named(dir); len(got) != 1 || got[0].Err != nil || got[0].Name != m.Name || got[0].Kind != m.Kind {
		t.Errorf("by its manifest: %+v", got)
	}
	if got := List(dir); len(got) != 1 || got[0].Err == nil {
		t.Errorf("a changed file is not found by List: %+v", got)
	}
	if b, err := m.Take("reader"); err == nil || !strings.Contains(err.Error(), "its sha256 differs") || b != nil {
		t.Errorf("a changed file was taken: %d bytes, %v", len(b), err)
	}
	os.Remove(path)
	if err := os.Symlink("/etc/passwd", path); err != nil {
		t.Fatal(err)
	}
	if b, err := m.Take("reader"); err == nil || b != nil {
		t.Errorf("a link was followed: %d bytes, %v", len(b), err)
	}
	if err := os.WriteFile(filepath.Join(m.Dir, ManifestFile), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Named(dir); len(got) != 1 || got[0].Err == nil {
		t.Errorf("a manifest that is not JSON: %+v", got)
	}
}

// What a module needs is what its manifest names now: where that cannot be
// told, it is taken to need it.
func TestNeeds(t *testing.T) {
	dir := write(t, filepath.Join(t.TempDir(), "taps"), taps(), tapsFiles)
	is := func(when string, needs map[string]bool) {
		t.Helper()
		for s, want := range needs {
			if got := Needs(dir, sum(s)); got != want {
				t.Errorf("%s: %q is needed: %v, want %v", when, s, got, want)
			}
		}
	}
	is("as it is", map[string]bool{"\x00asmREADER": true, "ENGINE": true, "OLD": false})
	os.WriteFile(filepath.Join(dir, "engine.wasm"), []byte("OTHER"), 0o600) // its sum is not given
	is("written again", map[string]bool{"ENGINE": false, "OTHER": true})
	os.WriteFile(filepath.Join(dir, ManifestFile), []byte("{"), 0o600)
	is("broken", map[string]bool{"OLD": true})
	os.RemoveAll(dir)
	is("removed", map[string]bool{"\x00asmREADER": false})
}

// A module that is both a language and effects is of form 2: its helper program
// reads its sets, so it has a program and no reader. What is of form 1 is taken
// as it was, by either.
func TestAModuleThatIsBoth(t *testing.T) {
	is := func() Manifest {
		return Manifest{
			Susynth: 2, Name: "rounds", Kind: KindBoth, Version: "1.0.0", Extensions: []string{".rounds"},
			Files: map[string]File{"helper-linux-amd64": {Name: "helper", SHA256: sum("ELF")}, "words": {Name: "words.wasm", SHA256: sum("W")}},
		}
	}
	files := map[string]string{"helper": "ELF", "words.wasm": "W", "reader.wasm": "\x00asm"}
	dir := filepath.Join(t.TempDir(), "modules")
	m, err := Add(dir, write(t, filepath.Join(t.TempDir(), "rounds"), is(), files), false)
	if err != nil || !m.Runs() || !m.IsLanguage() || !m.HasEffects() {
		t.Fatal(m, err)
	}
	if path, ok := m.Helper("linux", "amd64"); !ok || filepath.Base(path) != "helper" {
		t.Errorf("its helper: %s %v", path, ok)
	}
	if good, _ := Languages(dir); len(good) != 1 || good[0].Name != "rounds" {
		t.Errorf("the languages: %+v", good)
	}
	for why, change := range map[string]func(*Manifest){
		`both a language and effects is of form 2 ("susynth": 2)`:     func(m *Manifest) { m.Susynth = 1 },
		"written for a later susynth (form 3; this one reads form 2)": func(m *Manifest) { m.Susynth = 3 },
		"says the ending of its files":                                func(m *Manifest) { m.Extensions = nil },
		"only one that is both a language and effects has voices": func(m *Manifest) {
			m.Kind, m.Extensions, m.Voices = KindEffects, nil, true
		},
		"have a helper program for each system":            func(m *Manifest) { delete(m.Files, "helper-linux-amd64") },
		"does not give its sha256":                         func(m *Manifest) { m.Files["helper-linux-amd64"] = File{Name: "helper"} },
		"words.wasm is not the file its module says it is": func(m *Manifest) { m.Files["words"] = File{Name: "words.wasm", SHA256: sum("X")} },
		`and it names a "reader" file too`:                 func(m *Manifest) { m.Files["reader"] = File{Name: "reader.wasm"} },
		"knows a language, effects, and both":              func(m *Manifest) { m.Kind = "neither" },
	} {
		bad := is()
		change(&bad)
		if _, err := Read(write(t, filepath.Join(t.TempDir(), "rounds"), bad, files)); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", why, err)
		}
	}
	for _, form := range []int{1, 2} {
		one := taps()
		one.Susynth = form
		if err := one.check(); err != nil || !one.IsLanguage() || one.HasEffects() {
			t.Errorf("a language of form %d: %v", form, err)
		}
	}
}

// A word that this susynth does not know does not stop a module: a later one may
// know it. The person is told, but for a word that is the module's own.
func TestAModuleThatSaysMore(t *testing.T) {
	const text = `{"susynth":1,"needs":1,"colour":"red","x-made-by":"hand","Shape":{"a":1},"name":"taps","kind":"language","version":"1","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`
	m, err := Read(write(t, filepath.Join(t.TempDir(), "taps"), text, tapsFiles))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.Said(), `module.json says "Shape", "colour", which this susynth does not know: a later one may do more with this module`; got != want || m.Needs != 1 {
		t.Errorf("it is said %q, and it needs %d", got, m.Needs)
	}
	if m, err := Read(write(t, filepath.Join(t.TempDir(), "taps"), strings.Replace(text, `"colour":"red","x-made-by":"hand","Shape":{"a":1},`, `"x-made-by":"hand",`, 1), tapsFiles)); err != nil || m.Said() != "" {
		t.Errorf("of a word of its own it is said %q (%v)", m.Said(), err)
	}
}
