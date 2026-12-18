package presets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/glicol"
)

// Each preset that comes with the program says what it is, is Glicol with
// no mistake in it, is heard, and names its chains after itself so that two
// presets go into one set.
func TestTheBuiltinPresetsAreGoodGlicol(t *testing.T) {
	all := Builtin()
	if len(all) < 15 {
		t.Fatalf("%d presets", len(all))
	}
	names := map[string]string{}
	for _, p := range all {
		if !GoodName(p.Name) || p.About == "" || p.Own || p.Kind() == p.Name {
			t.Errorf("%s: name, about or kind: %+v", p.Name, p)
		}
		set := glicol.Parse(p.Code)
		if len(set.Heard) == 0 {
			t.Errorf("%s: nothing is heard", p.Name)
		}
		if ms := glicol.Mistakes(p.Code); len(ms) != 0 {
			t.Errorf("%s: %+v", p.Name, ms)
		}
		if strings.Contains(p.Code, "//") {
			t.Errorf("%s: a comment in its code: its first line says what it is", p.Name)
		}
		for _, c := range set.Chains {
			if other, had := names[c.Name]; had {
				t.Errorf("%s and %s both have a chain called %s", p.Name, other, c.Name)
			}
			names[c.Name] = p.Name
		}
	}
}

func TestOnesOwnPresetsAreSavedReadAndDeleted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "presets")
	if got := Own(dir); got != nil {
		t.Errorf("a folder that is not there: %+v", got)
	}
	p := Preset{Name: "my-bass", About: "My own bass.", Code: "// mybass vel 100 -\nmybass: seq 36 _ >> sawsynth 0.01 0.2"}
	file, err := Save(dir, p, false)
	if err != nil || file != filepath.Join(dir, "my-bass.glicol") {
		t.Fatal(file, err)
	}
	if b, _ := os.ReadFile(file); string(b) != "// My own bass.\n// mybass vel 100 -\nmybass: seq 36 _ >> sawsynth 0.01 0.2\n" {
		t.Errorf("the file: %q", b)
	}
	if _, err := Save(dir, Preset{Name: "my-bass", Code: "x: sin 1"}, false); !errors.Is(err, ErrExists) {
		t.Errorf("written over: %v", err)
	}
	if _, err := Save(dir, Preset{Name: "a-lead", Code: "// alead vel 90\nalead: sin 440"}, false); err != nil {
		t.Fatal(err)
	}
	// what is not a preset is passed over
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "Bad Name.glicol"), []byte("x: sin 1"), 0o644)
	os.WriteFile(filepath.Join(dir, "huge.glicol"), make([]byte, MaxSize+1), 0o644)
	os.Mkdir(filepath.Join(dir, "folder.glicol"), 0o755)
	os.Symlink(file, filepath.Join(dir, "link.glicol"))
	got := Own(dir)
	if len(got) != 2 || got[0].Name != "a-lead" || got[1] != (Preset{Name: "my-bass", About: p.About, Code: p.Code, Own: true}) {
		t.Fatalf("read: %+v", got)
	}
	if got[0].About != "" || got[0].Code != "// alead vel 90\nalead: sin 440" {
		t.Errorf("a first comment about a chain was taken for what the preset is: %+v", got[0])
	}
	if _, err := Save(dir, Preset{Name: "my-bass", Code: "x: sin 1"}, true); err != nil || Own(dir)[1].Code != "x: sin 1" {
		t.Errorf("replace: %v", err)
	}
	for _, bad := range []string{"", "../x", "a/b", "Caps", strings.Repeat("a", 41), ".hidden"} {
		if _, err := Save(dir, Preset{Name: bad, Code: "x: sin 1"}, false); err == nil {
			t.Errorf("saved as %q", bad)
		}
		if err := Delete(dir, bad); err == nil {
			t.Errorf("deleted %q", bad)
		}
	}
	if _, err := Save(dir, Preset{Name: "empty", Code: " \n"}, false); err == nil {
		t.Error("nothing was saved as a preset")
	}
	if err := Delete(dir, "my-bass"); err != nil || len(Own(dir)) != 1 {
		t.Errorf("delete: %v", err)
	}
}
