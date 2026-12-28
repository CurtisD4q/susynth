package chosen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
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

// A language that its module runs in a helper is on the shelf as another is,
// and is played: its notes come from a copy of it in the helper.
func TestALanguageInAHelperIsOnTheShelf(t *testing.T) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CACHE", filepath.Join(data, "cache"))
	m, err := modules.Add(modules.Dir(), knocktest.Both(t), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compile(m); err != nil {
		t.Fatalf("as it is added: %v", err)
	}
	l := For("a.rounds")
	if l == nil {
		t.Fatal("it is not on the shelf")
	}
	r, err := l.Reader()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.host.Close)
	const set = "tempo 120\nlead:\n play 60 for 0.1\n rest 0.5"
	if got := r.Read(set); len(got.Parts) != 1 || got.Parts[0].Name != "lead" || len(got.Mistakes) != 0 {
		t.Errorf("read: %+v", got)
	}
	run, err := l.Runner()
	if err != nil {
		t.Fatal(err)
	}
	p, err := run.Engine().Start(lang.Options{SampleRate: 48000})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Update("lead:\n nothing such"); err == nil {
		t.Error("a set with a mistake is taken")
	} else if line, text, ok := run.Explain("", err); !ok || line != 2 || text == "" {
		t.Errorf("a set with a mistake: line %d %q (%v)", line, text, err)
	}
	if err := p.Update(set); err != nil {
		t.Fatal(err)
	}
	p.(runner.Unheard).Unheard(true)
	notes := 0
	for range 400 { // four seconds
		b, err := p.Render(480)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range b.Notes {
			if n.Part != "lead" || n.Pitch != 60 {
				t.Fatalf("%+v", n)
			}
			notes++
		}
	}
	if notes != 16 && notes != 15 { // one each quarter of a second
		t.Errorf("%d notes in four seconds", notes)
	}
	// its module is taken away: what is loaded goes on, and that is said
	if err := modules.Remove(modules.Dir(), "rounds"); err != nil {
		t.Fatal(err)
	}
	if got := r.Read(set + "\n"); len(got.Parts) != 1 {
		t.Errorf("read when its module is gone: %+v", got)
	}
}
