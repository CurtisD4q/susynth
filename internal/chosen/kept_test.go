package chosen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// The modules' manifests are kept between one question and the next, and
// what is answered is still what is there: a module that comes and one that
// goes are each seen at the next question. (One whose manifest is written
// anew while susynth runs keeps the endings it had, as before: a language
// is kept as it was first found.)
func TestTheLanguagesAreThoseThatAreThere(t *testing.T) {
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	if IsSet("door.knock") {
		t.Fatal("with no module, door.knock is a set")
	}
	dir := filepath.Join(modules.Dir(), "knock")
	file := filepath.Join(dir, modules.ManifestFile)
	write := func(ending string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		m := `{"susynth":1,"name":"knock","kind":"language","version":"1","extensions":["` + ending + `"],"files":{"reader":{"name":"reader.wasm"}}}`
		if err := os.WriteFile(file, []byte(m), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".knock")
	for range 2 { // the second is answered from what was kept
		if !IsSet("door.knock") {
			t.Error("the module was added, and door.knock is no set")
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if IsSet("door.knock") {
			t.Error("the module was taken away, and door.knock is a set")
		}
	}
	write(".knock")
	if !IsSet("door.knock") {
		t.Error("the module was added again, and door.knock is no set")
	}
}
