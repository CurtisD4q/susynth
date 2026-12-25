package modhost

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// built are the readers the tests run, each built once as a module's
// reader is: a WebAssembly file, a WASI reactor.
var built = map[string]string{}

func TestMain(m *testing.M) {
	// the effects there are, as a susynth with the Sonic Pi module added
	// has them: a reader, built in or a module, reads with these
	known, _ := modules.BringsEffect("reverb")
	songmodel.EffectNames = func() []string { return known.Effects }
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
	for _, glob := range []string{"../live/testdata/compat/ok/*.glicol", "../live/testdata/compat/refused/*.glicol", "../live/testdata/sound/*.glicol", "../glicol/presets/*.glicol", "../glicol/starters/*.glicol", "../../examples/*.glicol"} {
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

// A language's abilities cross as its reading does: the tests' language,
// run as a module, has the abilities it has compiled in and no others,
// and answers each as it does there.
func TestAbilitiesOfALanguageAsAModule(t *testing.T) {
	r := open(t, module(t, "taps", ".taps"), Options{})
	l := r.Lang()
	in := langtest.TapsShown
	if _, ok := lang.As[lang.SiteWriter](l); ok {
		t.Error("taps has no site, and as a module has one")
	}
	if _, ok := lang.As[lang.Varier](l); ok {
		t.Error("taps has no variations, and as a module has them")
	}
	if _, ok := lang.As[lang.PartWriter](l); !ok {
		t.Error("the part writer is not among its abilities")
	}
	cat, ok := lang.As[lang.Catalog](l)
	if !ok {
		t.Fatal("taps has things to show, and as a module has none")
	}
	inCat := in.(lang.Catalog)
	if got := cat.Sounds(); len(got) != 2 || !same(got, inCat.Sounds()) {
		t.Errorf("sounds: %+v", got)
	}
	for _, name := range []string{"kick", "", "한국어"} {
		if cat.SampleExample(name) != inCat.SampleExample(name) || cat.AliasExample(name) != inCat.AliasExample(name) || cat.BuiltinExample(name) != inCat.BuiltinExample(name) {
			t.Errorf("examples of %q differ", name)
		}
		for _, drums := range []bool{false, true} {
			if got, want := cat.InstrumentExample(name, drums), inCat.InstrumentExample(name, drums); got != want {
				t.Errorf("instrument %q, drums %v: %q, want %q", name, drums, got, want)
			}
		}
	}
	if got := cat.FirstSet(); got != inCat.FirstSet() || !strings.Contains(got, "\n") {
		t.Errorf("first set: %q", got)
	}
	sh, ok := lang.As[lang.Shelf](l)
	if !ok || !same(sh.Presets(), in.(lang.Shelf).Presets()) || len(sh.Presets()) != 1 {
		t.Errorf("presets: %v", ok)
	}
	fx, ok := lang.As[lang.FXNamer](l)
	if !ok || !same(fx.FXNames(), in.(lang.FXNamer).FXNames()) {
		t.Errorf("effect names: %v", ok)
	}
	help, ok := lang.As[lang.Helper](l)
	if !ok || len(help.Help()) != 3 || !same(help.Help(), in.(lang.Helper).Help()) {
		t.Errorf("its part of the help page: %v, %d lines, and built in %d", ok, len(help.Help()), len(in.(lang.Helper).Help()))
	}
	ex, ok := lang.As[lang.Exampler](l)
	inEx := in.(lang.Exampler)
	if !ok || ex.Example(lang.ExamplePart, "") != inEx.Example(lang.ExamplePart, "") || ex.Example(lang.ExampleSample, "kick") != "kick!: x _ x _" || ex.Example(lang.ExampleGuideSet, "") != "" {
		t.Errorf("examples: %v", ok)
	}
	// what a language has to show is asked of the module once: what is
	// given is the taker's own, and is still there when the reader is not
	got := cat.Sounds()
	got[0].Name = "changed"
	r.Close()
	if again := cat.Sounds(); !same(again, inCat.Sounds()) {
		t.Errorf("sounds asked again: %+v", again)
	}
	if got := cat.SampleExample("never asked"); got != "" {
		t.Errorf("an example from a reader that is closed: %q", got)
	}
}

// Glicol as a module answers every ability that is plain data as the
// Glicol that is built in does: what it shows, its presets, the effects
// it names, a set written for its site, and a set's variations.
func TestGlicolAsAModuleHasGlicolsAbilities(t *testing.T) {
	r := open(t, module(t, "glicol", ".glicol"), Options{CacheDir: t.TempDir()})
	l := r.Lang()
	var in any = glicol.Lang
	cat, ok := lang.As[lang.Catalog](l)
	if !ok {
		t.Fatal("no catalog")
	}
	inCat := in.(lang.Catalog)
	sounds := cat.Sounds()
	if len(sounds) < 20 || !same(sounds, inCat.Sounds()) {
		t.Errorf("%d sounds, and built in %d", len(sounds), len(inCat.Sounds()))
	}
	for _, name := range []string{"808bd", "bd", "piano", "no such thing", ""} {
		if cat.SampleExample(name) != inCat.SampleExample(name) || cat.AliasExample(name) != inCat.AliasExample(name) || cat.BuiltinExample(name) != inCat.BuiltinExample(name) ||
			cat.InstrumentExample(name, false) != inCat.InstrumentExample(name, false) || cat.InstrumentExample(name, true) != inCat.InstrumentExample(name, true) {
			t.Errorf("examples of %q differ", name)
		}
	}
	if got := cat.FirstSet(); got == "" || got != inCat.FirstSet() {
		t.Errorf("first set: %q", got)
	}
	sh, ok := lang.As[lang.Shelf](l)
	if !ok || len(sh.Presets()) < 10 || !same(sh.Presets(), in.(lang.Shelf).Presets()) {
		t.Errorf("presets: %v", ok)
	}
	fx, ok := lang.As[lang.FXNamer](l)
	if !ok || len(fx.FXNames()) == 0 || !same(fx.FXNames(), in.(lang.FXNamer).FXNames()) {
		t.Errorf("effect names: %v", ok)
	}
	gHelp, ok := lang.As[lang.Helper](l)
	if !ok || len(gHelp.Help()) < 50 || !same(gHelp.Help(), in.(lang.Helper).Help()) {
		t.Errorf("Glicol's part of the help page: %v, %d lines", ok, len(gHelp.Help()))
	}
	ex, ok := lang.As[lang.Exampler](l)
	if !ok {
		t.Fatal("no examples")
	}
	for _, kind := range []string{lang.ExamplePart, lang.ExampleSample, lang.ExampleSampleWord, lang.ExampleSlices, lang.ExampleGuideSet, lang.ExampleGuideTraps, "no such kind"} {
		if got, want := ex.Example(kind, "guitar"), in.(lang.Exampler).Example(kind, "guitar"); got != want || (got == "") != (kind == "no such kind") {
			t.Errorf("the example of a %s: %q, want %q", kind, got, want)
		}
	}
	st, ok := lang.As[lang.Starter](l)
	version, starters := in.(lang.Starter).Starters()
	if !ok {
		t.Fatal("no starter sets")
	}
	if gotVersion, got := st.Starters(); gotVersion != version || len(got) != 5 || !same(got, starters) {
		t.Errorf("starter sets: version %d and %d of them, built in version %d and %d", gotVersion, len(got), version, len(starters))
	}
	drums, ok := lang.As[lang.DrumNamer](l)
	if got, want := drums.DrumNames(), in.(lang.DrumNamer).DrumNames(); !ok || !slices.Equal(got.Names, want.Names) || !slices.Equal(got.Prefixes, want.Prefixes) || len(got.Names) == 0 {
		t.Errorf("drum names: %v, built in %v", got, want)
	}
	site, ok := lang.As[lang.SiteWriter](l)
	inSite := in.(lang.SiteWriter)
	if !ok || site.Site() != inSite.Site() {
		t.Fatalf("site: %v", ok)
	}
	vary, ok := lang.As[lang.Varier](l)
	inVary := in.(lang.Varier)
	if !ok {
		t.Fatal("no variations")
	}
	var files []string
	for _, glob := range []string{"../live/testdata/compat/ok/*.glicol", "../live/testdata/sound/*.glicol", "../glicol/starters/*.glicol", "../../examples/*.glicol"} {
		got, _ := filepath.Glob(glob)
		files = append(files, got...)
	}
	// and sets that say a part plays otherwise on some bars: one that can
	// be written so, and one that cannot
	sets := []string{
		"// bpm 120\n// hat every 4: 60 60 60 60\nhat: seq 60 _ 60 _ >> hh 0.05 >> mul 0.3\nbass: seq 33 _ 45 _ >> sawsynth 0.01 0.2\n",
		"// bass every 4: 36 _\nbass: seq 33 _ 45 _\n",
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sets = append(sets, string(b))
	}
	varied := 0
	for f, code := range sets {
		text, notes := site.ForSite(code)
		wantText, wantNotes := inSite.ForSite(code)
		if text != wantText || !same(notes, wantNotes) {
			t.Errorf("set %d is written for the site differently", f)
		}
		if vary.Varies(code) != inVary.Varies(code) {
			t.Errorf("set %d: varies differently", f)
		}
		if inVary.Varies(code) {
			varied++
		}
		text, notes = vary.Vary(code)
		wantText, wantNotes = inVary.Vary(code)
		if text != wantText || !same(notes, wantNotes) {
			t.Errorf("set %d is varied differently", f)
		}
	}
	if len(files) < 70 || varied != 2 {
		t.Errorf("%d sets, %d of them with variations", len(files), varied)
	}
}

// The abilities that are asked about a set and change it cross as plain
// data: the set as its text, a change as line edits. Glicol as a module
// answers each as the Glicol that is built in does.
func TestGlicolAsAModuleChangesASetAsGlicolBuiltIn(t *testing.T) {
	r := open(t, module(t, "glicol", ".glicol"), Options{CacheDir: t.TempDir()})
	l := r.Lang()
	var in any = glicol.Lang
	steps, ok1 := lang.As[lang.Stepper](l)
	notes, ok2 := lang.As[lang.NoteWriter](l)
	keeper, ok3 := lang.As[lang.TakeKeeper](l)
	mover, ok4 := lang.As[lang.PartMover](l)
	solo, ok5 := lang.As[lang.Soloist](l)
	if !(ok1 && ok2 && ok3 && ok4 && ok5) {
		t.Fatalf("its abilities: steps %v, notes %v, takes %v, parts %v, solo %v", ok1, ok2, ok3, ok4, ok5)
	}
	inSteps, inNotes, inKeeper, inMover, inSolo := in.(lang.Stepper), in.(lang.NoteWriter), in.(lang.TakeKeeper), in.(lang.PartMover), in.(lang.Soloist)
	errs := func(a, b error) bool { return (a == nil) == (b == nil) && (a == nil || a.Error() == b.Error()) }

	sets := []string{
		"// bpm 100\n// midi notes play lead\n// lead vel 100 60\nlead: speed 2 >> seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3 // mine\n\nkick: seq 60 60 >> bd 0.2\n",
		"// bpm 120\n// section a 2 bars: kick\n// section b 2 bars: kick bass\n~lfo: sin 2 >> mul 0.2 >> add 0.5\nkick: seq 60 _ 60 _ >> bd 0.3\nbass: seq 33 _ 45 _ >> sawsynth 0.01 0.2 >> mul ~lfo\n",
		"한국어 🎹\nnot: a set ((",
		"",
	}
	for _, glob := range []string{"../glicol/starters/*.glicol", "../../examples/*.glicol"} {
		files, _ := filepath.Glob(glob)
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			sets = append(sets, string(b))
		}
	}
	if len(sets) < 9 {
		t.Fatalf("%d sets", len(sets))
	}
	grids, changes, sections := 0, 0, 0
	for i, code := range sets {
		n := lines(code)
		for _, p := range append(in.(lang.Reader).Read(code).Parts, lang.Part{Name: "nobody"}) {
			g, want := steps.Grid(code, p.Name), inSteps.Grid(code, p.Name)
			if !same(g, want) {
				t.Errorf("set %d, %s: its steps\n%+v\n%+v", i, p.Name, g, want)
				continue
			}
			if len(g.Cells) > 0 {
				grids++
				half, ok := steps.GridHalved(g)
				wantHalf, wantOK := inSteps.GridHalved(want)
				before, all := steps.GridNotesBefore(g, len(g.Cells)/2)
				wantBefore, wantAll := inSteps.GridNotesBefore(want, len(g.Cells)/2)
				if !same(steps.GridDoubled(g), inSteps.GridDoubled(want)) || !same(half, wantHalf) || ok != wantOK || before != wantBefore || all != wantAll {
					t.Errorf("set %d, %s: its steps doubled, halved or counted differ", i, p.Name)
				}
			}
			if notes.NoteCount(code, p.Name) != inNotes.NoteCount(code, p.Name) || notes.FreeName(code, p.Name) != inNotes.FreeName(code, p.Name) || !same(mover.Uses(code, p.Name), inMover.Uses(code, p.Name)) {
				t.Errorf("set %d, %s: its notes counted, a free name or what it uses differ", i, p.Name)
			}
			lifted, ok := mover.Lift(code, p.Name)
			wantLifted, wantOK := inMover.Lift(code, p.Name)
			if lifted != wantLifted || ok != wantOK || mover.FitIn(lifted, code) != inMover.FitIn(wantLifted, code) {
				t.Errorf("set %d, %s: lifted or fitted in differently", i, p.Name)
			}
			alone, with, ok := mover.Alone(code, sets[0], p.Name)
			wantAlone, wantWith, wantOK := inMover.Alone(code, sets[0], p.Name)
			if alone != wantAlone || !same(with, wantWith) || ok != wantOK {
				t.Errorf("set %d, %s: alone differently", i, p.Name)
			}
			takes, now := keeper.KeptTakes(code, p.Name)
			wantTakes, wantNow := inKeeper.KeptTakes(code, p.Name)
			if !same(takes, wantTakes) || now != wantNow {
				t.Errorf("set %d, %s: takes %+v (%d), want %+v (%d)", i, p.Name, takes, now, wantTakes, wantNow)
			}
			edits, take, err := keeper.AddTake(code, p.Name, "seq 64 _ 67 _", []int{90, 70}, 2)
			wantEdits, wantTake, wantErr := inKeeper.AddTake(code, p.Name, "seq 64 _ 67 _", []int{90, 70}, 2)
			if !same(edits, wantEdits) || take != wantTake || !errs(err, wantErr) {
				t.Errorf("set %d, %s: a take added: %+v %d %v, want %+v %d %v", i, p.Name, edits, take, err, wantEdits, wantTake, wantErr)
			}
			if err == nil {
				changes++
				with, _ := lang.Apply(code, edits)
				back, err := keeper.UseTake(with, p.Name, 0)
				wantBack, wantErr := inKeeper.UseTake(with, p.Name, 0)
				if !same(back, wantBack) || !errs(err, wantErr) || len(back) == 0 {
					t.Errorf("set %d, %s: the first take again: %+v %v, want %+v %v", i, p.Name, back, err, wantBack, wantErr)
				}
			}
			for _, at := range [][2]int{{p.First, 0}, {p.First, len(p.Name) + 7}, {p.Last, 30}, {n + 2, 1}} {
				parts, index, text, ok := notes.NoteAt(code, at[0], at[1])
				wantParts, wantIndex, wantText, wantOK := inNotes.NoteAt(code, at[0], at[1])
				if !same(parts, wantParts) || index != wantIndex || text != wantText || ok != wantOK {
					t.Errorf("set %d, %v: the note there: %v %d %q %v, want %v %d %q %v", i, at, parts, index, text, ok, wantParts, wantIndex, wantText, wantOK)
				}
				edits, ok := notes.TypeNotes(code, at[0], at[1], []int{48, 52})
				wantEdits, wantOK := inNotes.TypeNotes(code, at[0], at[1], []int{48, 52})
				if !same(edits, wantEdits) || ok != wantOK {
					t.Errorf("set %d, %v: notes typed: %+v %v, want %+v %v", i, at, edits, ok, wantEdits, wantOK)
				}
				edits, said, ok := notes.SlideNotes(code, at[0], at[1], at[1]+9)
				wantEdits, wantSaid, wantOK := inNotes.SlideNotes(code, at[0], at[1], at[1]+9)
				if !same(edits, wantEdits) || said != wantSaid || ok != wantOK {
					t.Errorf("set %d, %v: a slide: %+v %q %v, want %+v %q %v", i, at, edits, said, ok, wantEdits, wantSaid, wantOK)
				}
				if ok {
					changes++
				}
			}
		}
		for _, by := range []int{2, -12} {
			edits, moved, err := notes.Transpose(code, 1, n, by)
			wantEdits, wantMoved, wantErr := inNotes.Transpose(code, 1, n, by)
			if !same(edits, wantEdits) || moved != wantMoved || !errs(err, wantErr) {
				t.Errorf("set %d transposed by %d: %+v %d %v, want %+v %d %v", i, by, edits, moved, err, wantEdits, wantMoved, wantErr)
			}
			if err == nil && moved > 0 {
				changes++
			}
		}
		if solo.Apart(code) != inSolo.Apart(code) {
			t.Errorf("set %d: apart differently", i)
		}
		for section := range glicol.Parse(code).Song.Sections { // a section the set has: it is asked of no other
			sections++
			mine := []string{"kick", "lead"}
			text, ok := solo.OnlyOf(code, section, mine)
			wantText, wantOK := inSolo.OnlyOf(code, section, mine)
			if solo.Only(code, section) != inSolo.Only(code, section) || text != wantText || ok != wantOK {
				t.Errorf("set %d: section %d alone differently", i, section)
			}
		}
	}
	if grids < 10 || changes < 10 || sections < 2 {
		t.Errorf("%d grids, %d changes and %d sections were compared", grids, changes, sections)
	}
	// what is of no set
	a, b, c := keeper.TakeLimits()
	wa, wb, wc := inKeeper.TakeLimits()
	hand := []lang.HandNote{{Beat: 0, Note: 60, Velocity: 100}, {Beat: 1.5, Note: 64, Velocity: 70}, {Beat: 1.5, Note: 67, Velocity: 70}}
	code, vel, lost := keeper.TakeCode(hand, 1, 4)
	wantCode, wantVel, wantLost := inKeeper.TakeCode(hand, 1, 4)
	if a != wa || b != wb || c != wc || a == 0 || keeper.TakeBars(5.5, 4) != inKeeper.TakeBars(5.5, 4) || code != wantCode || code == "" || !same(vel, wantVel) || lost != wantLost || keeper.TakeNotes(code) != inKeeper.TakeNotes(code) {
		t.Errorf("takes: limits %d %d %d, code %q %v %d, want %d %d %d, %q %v %d", a, b, c, code, vel, lost, wa, wb, wc, wantCode, wantVel, wantLost)
	}
	chords := [][]int{{60, 64, 67}, {65, 69, 72}}
	if got := notes.ScaleCode("s", "C major", chords[0]); got == "" || got != inNotes.ScaleCode("s", "C major", chords[0]) {
		t.Errorf("a scale's code: %q", got)
	}
	if got := notes.ChordsCode("c", "C  F", chords); got == "" || got != inNotes.ChordsCode("c", "C  F", chords) {
		t.Errorf("chords' code: %q", got)
	}
	for _, effect := range []bool{false, true} {
		if got := mover.PlugExample("p", effect, "Kars", "soft"); got == "" || got != inMover.PlugExample("p", effect, "Kars", "soft") {
			t.Errorf("a plug-in's example: %q", got)
		}
	}
}

// The tests' language has its parts as steps, and as a module too; what
// is asked again of the same set is answered from what is kept.
func TestStepsOfALanguageAsAModule(t *testing.T) {
	r := open(t, module(t, "taps", ".taps"), Options{})
	l := r.Lang()
	steps, ok := lang.As[lang.Stepper](l)
	if !ok {
		t.Fatal("taps has steps, and as a module has none")
	}
	if _, ok := lang.As[lang.TakeKeeper](l); ok {
		t.Error("taps keeps no takes, and as a module keeps them")
	}
	in := langtest.TapsShown.(lang.Stepper)
	set := "# a song\ntempo 96\nléad: 60 _ 64 67\nkick!: x _ x _\n"
	for _, part := range []string{"léad", "kick", "nobody"} {
		g, want := steps.Grid(set, part), in.Grid(set, part)
		if !same(g, want) || (part != "nobody") != (len(g.Cells) == 4) {
			t.Errorf("%s: %+v, want %+v", part, g, want)
		}
		half, ok := steps.GridHalved(g)
		wantHalf, wantOK := in.GridHalved(want)
		if !same(steps.GridDoubled(g), in.GridDoubled(want)) || !same(half, wantHalf) || ok != wantOK {
			t.Errorf("%s: doubled or halved differently", part)
		}
	}
	g := steps.Grid(set, "léad")
	if before, all := steps.GridNotesBefore(g, 3); before != 2 || all != 3 {
		t.Errorf("notes before: %d of %d", before, all)
	}
	g.Cells[0].Text = "changed"
	r.Close()
	if again := steps.Grid(set, "léad"); !same(again, in.Grid(set, "léad")) {
		t.Errorf("steps asked again: %+v", again)
	}
	if g := steps.Grid(set+"new: 60\n", "new"); len(g.Cells) != 0 || !strings.Contains(g.Why, "gave no answer") {
		t.Errorf("steps from a reader that is closed: %+v", g)
	}
}

// Steps that are not in the set and changes that do not fit it are the
// reader's error, and do not reach the program.
func TestWhatAReaderChangesIsChecked(t *testing.T) {
	r := open(t, module(t, "bad", ".bad"), Options{})
	l := r.Lang()
	steps, _ := lang.As[lang.Stepper](l)
	if g := steps.Grid("one line", "lead"); len(g.Cells) != 0 || g.Part != "lead" || !strings.Contains(g.Why, "steps that are not in the set") {
		t.Errorf("steps beyond the set: %+v", g)
	}
	g := steps.Grid("one line", "fine")
	if g.Part != "fine" || g.Speed != 1 || g.Why != "be[1mcause" || len(g.Cells) != 1 {
		t.Errorf("steps: %+v", g)
	}
	if got := steps.GridDoubled(g); len(got) != 2 || got[1] != "_" {
		t.Errorf("doubled: %q", got)
	}
	if got, ok := steps.GridHalved(g); ok || got != nil {
		t.Errorf("halved: %q %v", got, ok)
	}
	if before, all := steps.GridNotesBefore(g, 0); before != 0 || all != maxCount {
		t.Errorf("notes before: %d of %d", before, all)
	}
	notes, _ := lang.As[lang.NoteWriter](l)
	if edits, ok := notes.TypeNotes("one\ntwo", 2, 0, []int{60}); !ok || len(edits) != 1 {
		t.Errorf("notes typed where the set has a line: %+v %v", edits, ok)
	}
	if edits, ok := notes.TypeNotes("one\ntwo", 5, 0, []int{60}); ok || edits != nil {
		t.Errorf("notes typed where the set has none: %+v %v", edits, ok)
	}
	if edits, said, ok := notes.SlideNotes("one", 1, 0, 2); !ok || said != "they[1m slide" || len(edits) != 1 {
		t.Errorf("a slide: %+v %q %v", edits, said, ok)
	}
	if edits, said, ok := notes.SlideNotes("one", 3, 0, 2); ok || edits != nil || !strings.Contains(said, "does not fit the set") {
		t.Errorf("a slide beyond the set: %+v %q %v", edits, said, ok)
	}
	if edits, n, err := notes.Transpose("one\ntwo", 1, 2, 1); err != nil || n != 3 || len(edits) != 1 {
		t.Errorf("transposed: %+v %d %v", edits, n, err)
	}
	if _, _, err := notes.Transpose("one\ntwo", 2, 9, 1); err == nil || !strings.Contains(err.Error(), "the bad module's reader gave a change that does not fit the set") {
		t.Errorf("transposed beyond the set: %v", err)
	}
	if parts, index, text, ok := notes.NoteAt("one", 1, 0); !ok || len(parts) != 1 || parts[0] != "lead" || index != 0 || text != "6[c0" {
		t.Errorf("the note there: %q %d %q %v", parts, index, text, ok)
	}
	if n := notes.NoteCount("one", "lead"); n != 0 {
		t.Errorf("%d notes", n)
	}
	if got := notes.FreeName("one", "scale"); got != "scale" {
		t.Errorf("a free name: %q", got)
	}
	if got := notes.ScaleCode("s", "", nil); got != "s: 60" {
		t.Errorf("a scale's code: %q", got)
	}
}

// What a reader shows is checked as what it reads is: an entry with no
// name is left out, words are kept plain and code to code, and a reader
// that fails while it is asked gives nothing, or the mistake that says so.
func TestWhatAReaderShowsIsChecked(t *testing.T) {
	r := open(t, module(t, "bad", ".bad"), Options{Answer: 3 * time.Second})
	l := r.Lang()
	cat, _ := lang.As[lang.Catalog](l)
	got := cat.Sounds()
	if len(got) != 2 || got[0] != (lang.Entry{Name: "good", Group: "a[1mgroup", Desc: "two lines", Example: "one\n\ttwo[2J"}) || got[1].Name != "huge" || got[1].Example != "" {
		t.Errorf("sounds: %+v", got)
	}
	if got := cat.SampleExample("kick"); got != "sample kick" {
		t.Errorf("an example: %q", got)
	}
	if got := cat.SampleExample("panic"); got != "" {
		t.Errorf("an example from a panic: %q", got)
	}
	if got := cat.SampleExample(strings.Repeat("n", maxText+1)); got != "" {
		t.Errorf("an example of a name too long to be one: %q", got)
	}
	fx, _ := lang.As[lang.FXNamer](l)
	if got := fx.FXNames(); len(got) != 2 || got[0] != "echo" || got[1] != "wide" {
		t.Errorf("effect names: %q", got)
	}
	site, _ := lang.As[lang.SiteWriter](l)
	if got := site.Site(); got != "a[31m.site here" {
		t.Errorf("site: %q", got)
	}
	if text, notes := site.ForSite("one line"); text != "one line" || len(notes) != 1 || notes[0].Text != "kept" {
		t.Errorf("for the site: %q %+v", text, notes)
	}
	vary, _ := lang.As[lang.Varier](l)
	if text, notes := vary.Vary("one"); text != "one\nvaried" || len(notes) != 0 {
		t.Errorf("varied: %q %+v", text, notes)
	}
	// a reader that never answers: the set as it was, and why
	text, notes := vary.Vary("loop\nplease")
	if text != "loop\nplease" || len(notes) != 1 || !strings.Contains(notes[0].Text, "gave no answer") {
		t.Errorf("varied by a reader that hangs: %q %+v", text, notes)
	}
	// and one that is stopped for good
	r.Close()
	if vary.Varies("x") {
		t.Error("a reader that has stopped says a set varies")
	}
	if text, notes := site.ForSite("x"); text != "" || len(notes) != 1 {
		t.Errorf("for the site, of a reader that has stopped: %q %+v", text, notes)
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
		// it is started again for another text, and not for the same one
		if again := r.Read("fine, and new"); len(again.Parts) != 1 || r.Stopped() != nil {
			t.Errorf("%s: another text after it: %+v", how, again)
		}
		start = time.Now()
		if again := r.Read(how + " now"); len(again.Mistakes) != 1 || !strings.Contains(again.Mistakes[0].Text, "stopped on this text before") || time.Since(start) > time.Second {
			t.Errorf("%s: the same text: %+v after %v", how, again, time.Since(start))
		}
		if again := r.Read("fine still"); len(again.Parts) != 1 {
			t.Errorf("%s: after the same text: %+v", how, again)
		}
	}
}

// A reader that goes on stopping is left for some minutes, so that a text
// it cannot read does not hold the person up at every key. One that is
// closed stays closed.
func TestAReaderThatGoesOnStoppingIsLeft(t *testing.T) {
	r := open(t, module(t, "bad", ".bad"), Options{Answer: 300 * time.Millisecond})
	for i := range maxStops + 1 {
		if got := r.Read(fmt.Sprintf("loop %d", i)); len(got.Mistakes) != 1 {
			t.Fatalf("%d: %+v", i, got)
		}
	}
	if got := r.Read("fine"); len(got.Mistakes) != 1 || !strings.Contains(got.Mistakes[0].Text, "asked again in some minutes") {
		t.Errorf("after stopping %d times: %+v", maxStops+1, got)
	}
	for i := range r.stops { // the minutes go by
		r.stops[i] = r.stops[i].Add(-stopsWithin)
	}
	if got := r.Read("fine"); len(got.Parts) != 1 {
		t.Errorf("some minutes later: %+v", got)
	}
	r.Close()
	if got := r.Read("fine, closed"); len(got.Mistakes) != 1 {
		t.Errorf("closed, it answers: %+v", got)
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
	if _, err := Open(ctx, m, Options{}); err == nil || !strings.Contains(err.Error(), "reader.wasm is not a WebAssembly file") {
		t.Errorf("not wasm: %v", err)
	}
	// one that starts as WebAssembly does and is not
	os.WriteFile(filepath.Join(m.Dir, "reader.wasm"), []byte("\x00asm and no more"), 0o644)
	if _, err := Open(ctx, m, Options{}); err == nil || !strings.Contains(err.Error(), "the taps module's reader is not loaded") || strings.Contains(err.Error(), "\n") {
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
	code, err := os.ReadFile("../glicol/starters/house.glicol")
	if err != nil {
		files, _ := filepath.Glob("../glicol/starters/*.glicol")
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
