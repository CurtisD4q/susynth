package modhost

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// built are the readers the tests run, each built once as a module's
// reader is: a WebAssembly file, a WASI reactor.
var built = map[string]string{}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "modhost")
	if err != nil {
		panic(err)
	}
	for name, pkg := range map[string]string{
		"taps":   "github.com/CurtisD4q/susynth/kit/modguest/tapsmod",
		"glicol": "github.com/CurtisD4q/susynth/internal/glicol/glicolmod",
		"bad":    "./testdata/badmod",
	} {
		out := filepath.Join(dir, name+".wasm")
		cmd := exec.Command("go", "build", "-buildmode=c-shared", "-trimpath", "-ldflags=-s -w", "-o", out, pkg)
		cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
		if b, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "building %s as a module: %v\n%s", name, err, b)
			os.RemoveAll(dir)
			os.Exit(1)
		}
		built[name] = out
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// module makes the module of a built reader in a folder of its own.
func module(t *testing.T, name string, ext ...string) modules.Module {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	os.Mkdir(dir, 0o755)
	b, err := os.ReadFile(built[name])
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "reader.wasm"), b, 0o644)
	man, _ := json.Marshal(modules.Manifest{
		Susynth: 1, Name: name, Kind: modules.KindLanguage, Version: "0.0.1", Extensions: ext,
		Files: map[string]modules.File{"reader": {Name: "reader.wasm"}},
	})
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), man, 0o644)
	m, err := modules.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func open(t *testing.T, m modules.Module, o Options) *Reader {
	t.Helper()
	r, err := Open(context.Background(), m, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

// same reports whether two answers are the same as they cross: a list
// with nothing in it and no list are one answer.
func same(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return strings.ReplaceAll(string(x), "[]", "null") == strings.ReplaceAll(string(y), "[]", "null")
}

// The tests' language, run as a module, is the language it is compiled
// in: it passes what every language must, and answers as it does.
func TestALanguageAsAModuleIsTheSameLanguage(t *testing.T) {
	r := open(t, module(t, "taps", ".taps"), Options{})
	l := r.Lang()
	if _, ok := l.(lang.PartWriter); !ok {
		t.Fatal("taps writes parts, and as a module does not")
	}
	if _, ok := l.(lang.Checker); ok {
		t.Error("taps has no checker, and as a module has one")
	}
	sets := []string{
		"# a song\ntempo 96\nlead: 60 _ 64 67\nkick!: x _ x _\n",
		"tempo 400\nnot a line\nlead: 60 zz\n",
		"",
	}
	langtest.Check(t, l, sets[0])
	in := langtest.Taps.Reader
	if !same(l.Describe(), in.Describe()) {
		t.Errorf("described:\n%+v\n%+v", l.Describe(), in.Describe())
	}
	for _, s := range sets {
		if !same(l.Read(s), in.Read(s)) {
			t.Errorf("%q read:\n%+v\n%+v", s, l.Read(s), in.Read(s))
		}
	}
	w, inw := l.(lang.PartWriter), in.(lang.PartWriter)
	notes, err := w.PartNotes(sets[0], "lead")
	want, _ := inw.PartNotes(sets[0], "lead")
	if err != nil || !same(notes, want) || len(notes.Notes) == 0 {
		t.Fatalf("notes: %+v %v", notes, err)
	}
	edits, err := w.WritePart(sets[0], "lead", notes)
	wantEdits, _ := inw.WritePart(sets[0], "lead", want)
	if err != nil || !same(edits, wantEdits) {
		t.Errorf("edits: %+v %v, want %+v", edits, err, wantEdits)
	}
	if _, err := w.PartNotes(sets[0], "nobody"); err == nil {
		t.Error("the notes of a part that is not there")
	}
}

// Glicol's reader, run as a module, reads every set as the Glicol that is
// built in reads it: its parts, its comments, its samples, its mistakes,
// its hints.
func TestGlicolAsAModuleReadsAsGlicolBuiltIn(t *testing.T) {
	r := open(t, module(t, "glicol", ".glicol"), Options{CacheDir: t.TempDir()})
	l := r.Lang()
	in := glicol.Lang
	if !same(l.Describe(), in.Describe()) {
		t.Errorf("described differently")
	}
	check, ok := l.(lang.Checker)
	if !ok {
		t.Fatal("Glicol as a module has no checker")
	}
	inCheck := in.(lang.Checker)
	var files []string
	for _, glob := range []string{"../live/testdata/compat/ok/*.glicol", "../live/testdata/compat/refused/*.glicol", "../live/testdata/sound/*.glicol", "../glicol/presets/*.glicol", "../templates/sets/*.glicol", "../../examples/*.glicol"} {
		got, _ := filepath.Glob(glob)
		files = append(files, got...)
	}
	if len(files) < 100 {
		t.Fatalf("%d sets to read", len(files))
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, code := range []string{string(b), string(b[:len(b)/2])} { // and a set cut off mid-way
			if got, want := l.Read(code), in.Read(code); !same(got, want) {
				t.Errorf("%s is read differently:\n%+v\n%+v", f, got, want)
			}
			if !same(check.Mistakes(code), inCheck.Mistakes(code)) || !same(check.Hints(code), inCheck.Hints(code)) || !same(check.Aimless(code), inCheck.Aimless(code)) {
				t.Errorf("%s is checked differently", f)
			}
		}
	}
}

// What a reader says that is not so is not passed on: a line the text
// does not have, a name or a word with more in it than plain characters.
func TestWhatAReaderSaysIsChecked(t *testing.T) {
	r := open(t, module(t, "bad", ".bad"), Options{})
	d := r.Describe()
	if d.Version != "1[2J" || d.Cannot[0] != "be trusted" {
		t.Errorf("described: %q %q", d.Version, d.Cannot)
	}
	got := r.Read("one line")
	if len(got.Parts) != 1 || got.Parts[0].Name != "good" || got.Tempo != 0 {
		t.Errorf("parts: %+v, tempo %v", got.Parts, got.Tempo)
	}
	if len(got.Comments) != 1 || got.Comments[0].Text != "kept" || len(got.Samples) != 1 || got.Samples[0] != "kick" {
		t.Errorf("comments and samples: %+v %q", got.Comments, got.Samples)
	}
	if len(got.Mistakes) != 2 || got.Mistakes[0].Text != "red[31m alert" || len([]rune(got.Mistakes[1].Text)) != maxText+1 {
		t.Errorf("mistakes: %+v", got.Mistakes)
	}
	if _, ok := r.Lang().(lang.Checker); ok {
		t.Error("a reader with no checker is asked as one")
	}
}

// A reader that panics, never answers or takes all the memory there is
// stops no more than itself: the question is answered with a mistake, in
// time, and so is every question after.
func TestAReaderThatFailsIsClosed(t *testing.T) {
	for _, how := range []string{"panic", "loop", "grow"} {
		r := open(t, module(t, "bad", ".bad"), Options{Answer: 3 * time.Second})
		if got := r.Read("fine"); len(got.Parts) != 1 {
			t.Fatalf("%s: before: %+v", how, got)
		}
		start := time.Now()
		got := r.Read(how + " now")
		if len(got.Mistakes) != 1 || !strings.Contains(got.Mistakes[0].Text, "the bad module's reader gave no answer") || len(got.Parts) != 0 {
			t.Errorf("%s: %+v", how, got)
		}
		if took := time.Since(start); took > 20*time.Second {
			t.Errorf("%s: answered after %v", how, took)
		}
		if how == "panic" { // a panic is the reader's own error, and it goes on
			if again := r.Read("fine, and new"); len(again.Parts) != 1 {
				t.Errorf("after a panic: %+v", again)
			}
			continue
		}
		if again := r.Read("fine, and new"); len(again.Mistakes) != 1 || !strings.Contains(again.Mistakes[0].Text, "not asked again") {
			t.Errorf("%s: asked again: %+v", how, again)
		}
	}
}

// What is not a reader is not opened, and says why.
func TestWhatIsNotAReaderIsNotOpened(t *testing.T) {
	ctx := context.Background()
	// a module that says it is another language than its reader is
	m := module(t, "taps", ".taps")
	other := filepath.Join(t.TempDir(), "knock")
	os.Mkdir(other, 0o755)
	b, _ := os.ReadFile(filepath.Join(m.Dir, "reader.wasm"))
	os.WriteFile(filepath.Join(other, "reader.wasm"), b, 0o644)
	os.WriteFile(filepath.Join(other, modules.ManifestFile), []byte(`{"susynth":1,"name":"knock","kind":"language","version":"1","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	if _, err := Open(ctx, modules.Module{Dir: other}, Options{}); err == nil || !strings.Contains(err.Error(), `it calls itself "taps", and its module knock`) {
		t.Errorf("another's reader: %v", err)
	}
	// a reader of files its module does not name
	if _, err := Open(ctx, module(t, "taps", ".tap"), Options{}); err == nil || !strings.Contains(err.Error(), "it reads .taps files, which its module does not say") {
		t.Errorf("unnamed endings: %v", err)
	}
	// a file that is no WebAssembly
	os.WriteFile(filepath.Join(m.Dir, "reader.wasm"), []byte("not wasm"), 0o644)
	if _, err := Open(ctx, m, Options{}); err == nil || !strings.Contains(err.Error(), "the taps module's reader is not loaded") {
		t.Errorf("not wasm: %v", err)
	}
	// a module that is not there
	if _, err := Open(ctx, modules.Module{Dir: filepath.Join(t.TempDir(), "none")}, Options{}); err == nil {
		t.Error("opened nothing")
	}
}

// BenchmarkGlicolRead is how long Glicol's reader takes to read a set as
// a module, beside the same reader built in.
func BenchmarkGlicolRead(b *testing.B) {
	code, err := os.ReadFile("../templates/sets/house.glicol")
	if err != nil {
		files, _ := filepath.Glob("../templates/sets/*.glicol")
		code, _ = os.ReadFile(files[0])
	}
	dir := filepath.Join(b.TempDir(), "glicol")
	os.Mkdir(dir, 0o755)
	wasm, _ := os.ReadFile(built["glicol"])
	os.WriteFile(filepath.Join(dir, "reader.wasm"), wasm, 0o644)
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(`{"susynth":1,"name":"glicol","kind":"language","version":"1","extensions":[".glicol"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	start := time.Now()
	r, err := Open(context.Background(), modules.Module{Dir: dir}, Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close()
	b.Logf("opened in %v; the set has %d lines", time.Since(start).Round(time.Millisecond), lines(string(code)))
	b.Run("module", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			r.Read(string(code) + fmt.Sprintf("\n// %d", i)) // new text each time, as typing gives
		}
	})
	b.Run("built-in", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			glicol.Lang.Read(string(code) + fmt.Sprintf("\n// %d", i))
		}
	})
}

// A reading asked for again is given from what is kept, and is the
// taker's own: changing it does not change what is given next.
func TestAReadingAskedForAgainIsKept(t *testing.T) {
	r := open(t, module(t, "taps", ".taps"), Options{})
	set := "# a song\ntempo 96\nlead: 60 _ 64 67\n"
	first := r.Read(set)
	first.Parts[0].Name = "changed"
	if again := r.Read(set); again.Parts[0].Name != "lead" || !same(again, langtest.Taps.Reader.Read(set)) {
		t.Errorf("read again: %+v", again)
	}
	for i := range keptReadings + 3 { // more texts than are kept
		code := set + fmt.Sprintf("p%d: 60\n", i)
		if got := r.Read(code); !same(got, langtest.Taps.Reader.Read(code)) {
			t.Errorf("%d: %+v", i, got)
		}
	}
	if len(r.kept.codes) != keptReadings || r.kept.codes[0] != set+fmt.Sprintf("p%d: 60\n", keptReadings+2) {
		t.Errorf("kept %d", len(r.kept.codes))
	}
	// after the reader has stopped, what was read is still known, and
	// what was not is a mistake that is not kept
	r.Close()
	if got := r.Read(set + "p3: 60\n"); len(got.Mistakes) != 0 && strings.Contains(got.Mistakes[0].Text, "gave no answer") {
		t.Errorf("a kept reading was lost: %+v", got)
	}
	if got := r.Read("new: 60"); len(got.Mistakes) != 1 || len(r.kept.codes) != keptReadings {
		t.Errorf("after closing: %+v", got)
	}
}
