package chosen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// The shelf has every language added, each found by its files' ending and
// loaded once, when it is first asked something.
func TestTheShelf(t *testing.T) {
	Start = 10 * time.Minute
	defer func() { Start = 0 }()
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CACHE", filepath.Join(data, "cache"))
	dir := modules.Dir()
	if !strings.HasPrefix(dir, data) {
		t.Fatalf("the modules folder is %s", dir)
	}
	if got := All(); len(got) != 0 || For("a.knock") != nil {
		t.Errorf("with none added there are %d", len(got))
	}
	if _, err := Called("knock"); err == nil || !strings.Contains(err.Error(), "none has been added") {
		t.Errorf("asked for by name: %v", err)
	}
	if _, err := modules.Add(dir, knocktest.Module(t), false); err != nil {
		t.Fatal(err)
	}
	// one whose name comes first, with the same ending and one of its own;
	// and what claims Glicol's, which stays Glicol's
	fake := func(name, extensions string) {
		os.MkdirAll(filepath.Join(dir, name), 0o755)
		os.WriteFile(filepath.Join(dir, name, modules.ManifestFile), []byte(`{"susynth":1,"name":"`+name+`","kind":"language","version":"1","extensions":[`+extensions+`],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	}
	fake("aa", `".glicol"`)
	fake("zz", `".knock",".zz"`)
	fake(Name, `".glicol"`)
	var names []string
	for _, l := range All() {
		names = append(names, l.Name)
	}
	if got := strings.Join(names, " "); got != Name+" aa knock zz" {
		t.Errorf("there are %s", got)
	}
	for file, want := range map[string]string{"/a/b.knock": "knock", "b.glicol": Name, "b.zz": "zz", "b": "", "b.rb": "", ".knock": "knock"} {
		got := ""
		if l := For(file); l != nil {
			got = l.Name
		}
		if got != want {
			t.Errorf("%s is in %q, want %q", file, got, want)
		}
	}
	k := For("doors.knock")
	r, err := k.Reader()
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Read(knocktest.Set); len(got.Parts) != 2 {
		t.Errorf("read: %+v", got)
	}
	if again, _ := For("other.knock").Reader(); again != r {
		t.Error("it is loaded twice")
	}
	if _, err := k.Runner(); err == nil || err.Error() != "the knock module has no engine: its sets can be read, and not played" {
		t.Errorf("to play it: %v", err)
	}
	if _, err := For("b.zz").Reader(); err == nil || !strings.HasPrefix(err.Error(), "the zz module cannot be used: ") {
		t.Errorf("one with no reader: %v", err)
	}
}
