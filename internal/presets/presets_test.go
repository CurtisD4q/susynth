package presets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/lang"
)

var glicolShelf = Shelf{Ext: ".glicol", Mark: "//"}

func TestOnesOwnPresetsAreSavedReadAndDeleted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "presets")
	Own, Save, Delete := glicolShelf.Own, glicolShelf.Save, glicolShelf.Delete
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

// A shelf is its language's: its files have that language's ending, what a
// preset is is a comment of that language, and the presets of another
// language in the same folder are not its.
func TestAShelfIsOfItsLanguage(t *testing.T) {
	dir := t.TempDir()
	taps := Of(lang.Description{Extensions: []string{".taps", ".tap"}, CommentMark: "#"})
	if taps != (Shelf{Ext: ".taps", Mark: "#"}) {
		t.Fatalf("%+v", taps)
	}
	file, err := taps.Save(dir, Preset{Name: "knock", About: "Two knocks.", Code: "line door: x . x ."}, false)
	if err != nil || filepath.Base(file) != "knock.taps" {
		t.Fatal(file, err)
	}
	if b, _ := os.ReadFile(file); string(b) != "# Two knocks.\nline door: x . x .\n" {
		t.Errorf("the file: %q", b)
	}
	if _, err := glicolShelf.Save(dir, Preset{Name: "knock", Code: "// not about it\nk: sin 1"}, false); err != nil {
		t.Fatal(err)
	}
	got := taps.Own(dir)
	if len(got) != 1 || got[0] != (Preset{Name: "knock", About: "Two knocks.", Code: "line door: x . x .", Own: true}) {
		t.Errorf("read: %+v", got)
	}
	if p := taps.Read("x", "// not a comment here\nline a: x", true); p.About != "" {
		t.Errorf("another language's comment was read: %+v", p)
	}
	if err := taps.Delete(dir, "knock"); err != nil || len(glicolShelf.Own(dir)) != 1 {
		t.Errorf("deleting one language's preset took the other's: %v", err)
	}
	// a language that says nothing of its files keeps no presets
	if none := Of(lang.Description{}); len(none.Own(dir)) != 0 {
		t.Error("a shelf with no ending read files")
	}
}
