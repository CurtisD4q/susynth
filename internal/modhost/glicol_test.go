package modhost

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// These tests ask the Glicol module's reader, the file it gives out at the
// commit pinned in internal/modtest, everything susynth asks of a language,
// over a hundred sets and more, and hold each answer to what is written down
// in testdata/glicol_answers.txt.
//
// What is written down was what the Glicol compiled into susynth answered,
// before it left: every line was the same from it, asked directly, and from
// the module, asked across the sandbox. So a line that differs is a change in
// what crosses, or in Glicol. Where a new Glicol module is meant to answer
// otherwise, UPDATE_GLICOL_ANSWERS=1 writes the file again; say in the
// change what is different and why.

const answersFile = "testdata/glicol_answers.txt"

// answers is what a language was asked and what it said: a line for each
// question, with a hash of the answer, and the answers themselves to show.
type answers struct {
	asked []string
	said  map[string]string
}

// say keeps what was answered to a question. A list with nothing in it and
// no list are one answer, as they are to whoever asks.
func (a *answers) say(asked string, said ...any) {
	for i, v := range said {
		if err, ok := v.(error); ok {
			said[i] = "error: " + err.Error()
		}
	}
	b, err := json.Marshal(said)
	if err != nil {
		panic(err)
	}
	if a.said == nil {
		a.said = map[string]string{}
	}
	for a.said[asked] != "" { // of a part a set has twice
		asked += ", again"
	}
	a.asked = append(a.asked, asked)
	a.said[asked] = strings.ReplaceAll(string(b), "[]", "null")
}

func (a *answers) line(asked string) string {
	sum := sha256.Sum256([]byte(a.said[asked]))
	return hex.EncodeToString(sum[:8]) + " " + asked
}

// asWrittenDown holds a test's answers to the ones in answersFile, whose
// lines for this test begin with its name.
func asWrittenDown(t *testing.T, a *answers) {
	t.Helper()
	b, err := os.ReadFile(answersFile)
	update := os.Getenv("UPDATE_GLICOL_ANSWERS") != ""
	if err != nil && !update {
		t.Fatal(err)
	}
	head := "# " + t.Name()
	var others []string // the other tests' parts, each with its heading
	want := map[string]string{}
	for _, part := range strings.Split(strings.TrimSpace(string(b)), "\n\n") {
		lines := strings.Split(part, "\n")
		if lines[0] != head {
			if part != "" {
				others = append(others, part)
			}
			continue
		}
		for _, l := range lines[1:] {
			sum, asked, _ := strings.Cut(l, " ")
			want[asked] = sum + " " + asked
		}
	}
	if update {
		mine := head
		for _, q := range a.asked {
			mine += "\n" + a.line(q)
		}
		if err := os.WriteFile(answersFile, []byte(strings.Join(append(others, mine), "\n\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, q := range a.asked {
		if a.line(q) != want[q] {
			said := a.said[q]
			if len(said) > 1500 {
				said = said[:1500] + "…"
			}
			t.Errorf("%s: it is not answered as it is written down. It is now\n%s", q, said)
		}
		delete(want, q)
	}
	for q := range want {
		t.Errorf("%s: it is written down, and was not asked", q)
	}
}

// glicolModule is the Glicol module at the pinned commit, and where its
// source is.
func glicolModule(t testing.TB) (modules.Module, string) {
	t.Helper()
	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	m, err := modules.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	return m, src
}

// aSet is a set the reader is asked about: the file it is in, and its code.
type aSet struct{ name, code string }

// setsIn are the sets in some folders. Those that begin with "glicol/" are
// the module's own.
func setsIn(t *testing.T, src string, folders ...string) []aSet {
	t.Helper()
	var out []aSet
	for _, f := range folders {
		dir := filepath.Join("..", "..", f)
		if strings.HasPrefix(f, "glicol/") {
			dir = filepath.Join(src, f)
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*.glicol"))
		if len(files) == 0 {
			t.Fatalf("no sets in %s", dir)
		}
		for _, file := range files {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, aSet{f + "/" + filepath.Base(file), string(b)})
		}
	}
	return out
}

// Glicol's reader, run as a module, reads every set as it is written down:
// its parts, its comments, its samples, its mistakes, its hints.
func TestGlicolAsAModuleReadsEverySet(t *testing.T) {
	m, src := glicolModule(t)
	l := open(t, m, Options{CacheDir: t.TempDir()}).Lang()
	asWrittenDown(t, askedToRead(t, l, src))
}

func askedToRead(t *testing.T, l lang.Reader, src string) *answers {
	a := &answers{}
	a.say("what it is", l.Describe())
	check, ok := l.(lang.Checker)
	if !ok {
		t.Fatal("Glicol has no checker")
	}
	sets := setsIn(t, src, "internal/live/testdata/compat/ok", "internal/live/testdata/compat/refused", "internal/live/testdata/compat/missing", "internal/live/testdata/sound", "glicol/presets", "glicol/starters", "examples")
	if len(sets) < 100 {
		t.Fatalf("%d sets to read", len(sets))
	}
	for _, s := range sets {
		for _, c := range []aSet{s, {s.name + ", cut off mid-way", s.code[:len(s.code)/2]}} {
			a.say(c.name+": read", l.Read(c.code))
			a.say(c.name+": checked", check.Mistakes(c.code), check.Hints(c.code), check.Aimless(c.code))
		}
	}
	return a
}

// Glicol as a module answers every ability that is plain data: what it
// shows, its presets, the effects it names, a set written for its site, and
// a set's variations.
func TestGlicolAsAModuleHasGlicolsAbilities(t *testing.T) {
	m, src := glicolModule(t)
	l := open(t, m, Options{CacheDir: t.TempDir()}).Lang()
	asWrittenDown(t, askedWhatItHas(t, l, src))
}

func askedWhatItHas(t *testing.T, l lang.Reader, src string) *answers {
	a := &answers{}
	cat, ok := lang.As[lang.Catalog](l)
	if !ok {
		t.Fatal("no catalog")
	}
	sounds := cat.Sounds()
	if len(sounds) < 20 {
		t.Errorf("%d sounds", len(sounds))
	}
	a.say("its sounds", sounds)
	for _, name := range []string{"808bd", "bd", "piano", "no such thing", ""} {
		a.say(fmt.Sprintf("examples of %q", name), cat.SampleExample(name), cat.AliasExample(name), cat.BuiltinExample(name), cat.InstrumentExample(name, false), cat.InstrumentExample(name, true))
	}
	if cat.FirstSet() == "" {
		t.Error("no first set")
	}
	a.say("its first set", cat.FirstSet())
	sh, ok := lang.As[lang.Shelf](l)
	if !ok || len(sh.Presets()) < 10 {
		t.Fatalf("presets: %v", ok)
	}
	a.say("its presets", sh.Presets())
	fx, ok := lang.As[lang.FXNamer](l)
	if !ok || len(fx.FXNames()) == 0 {
		t.Fatalf("effect names: %v", ok)
	}
	a.say("the effects it names", fx.FXNames())
	help, ok := lang.As[lang.Helper](l)
	if !ok || len(help.Help()) < 50 {
		t.Fatalf("Glicol's part of the help page: %v", ok)
	}
	a.say("its part of the help page", help.Help())
	ex, ok := lang.As[lang.Exampler](l)
	if !ok {
		t.Fatal("no examples")
	}
	for _, kind := range []string{lang.ExamplePart, lang.ExampleSample, lang.ExampleSampleWord, lang.ExampleSlices, lang.ExampleGuideSet, lang.ExampleGuideTraps, "no such kind"} {
		got := ex.Example(kind, "guitar")
		if (got == "") != (kind == "no such kind") {
			t.Errorf("the example of a %s: %q", kind, got)
		}
		a.say("the example of a "+kind, got)
	}
	st, ok := lang.As[lang.Starter](l)
	if !ok {
		t.Fatal("no starter sets")
	}
	version, starters := st.Starters()
	if len(starters) != 5 {
		t.Errorf("%d starter sets", len(starters))
	}
	a.say("its starter sets", version, starters)
	drums, ok := lang.As[lang.DrumNamer](l)
	if !ok || len(drums.DrumNames().Names) == 0 {
		t.Fatalf("drum names: %v", ok)
	}
	a.say("its drum names", drums.DrumNames())
	pd, ok := lang.As[lang.PlanDrummer](l)
	if !ok {
		t.Fatal("no drums for a plan")
	}
	planned, others := pd.PlanDrums()
	a.say("its drums for a plan", planned, others)
	site, ok := lang.As[lang.SiteWriter](l)
	if !ok {
		t.Fatal("no site")
	}
	a.say("its site", site.Site())
	vary, ok := lang.As[lang.Varier](l)
	if !ok {
		t.Fatal("no variations")
	}
	// sets that say a part plays otherwise on some bars: one that can be
	// written so, and one that cannot
	sets := []aSet{
		{"a set that varies", "// bpm 120\n// hat every 4: 60 60 60 60\nhat: seq 60 _ 60 _ >> hh 0.05 >> mul 0.3\nbass: seq 33 _ 45 _ >> sawsynth 0.01 0.2\n"},
		{"a set that cannot vary as it says", "// bass every 4: 36 _\nbass: seq 33 _ 45 _\n"},
	}
	files := setsIn(t, src, "internal/live/testdata/compat/ok", "internal/live/testdata/sound", "glicol/starters", "examples")
	varied := 0
	for _, s := range append(sets, files...) {
		text, notes := site.ForSite(s.code)
		a.say(s.name+": for the site", text, notes)
		if vary.Varies(s.code) {
			varied++
		}
		text, notes = vary.Vary(s.code)
		a.say(s.name+": varied", vary.Varies(s.code), text, notes)
	}
	if len(files) < 70 || varied != 2 {
		t.Errorf("%d sets, %d of them with variations", len(files), varied)
	}
	return a
}

// The abilities that are asked about a set and change it cross as plain
// data: the set as its text, a change as line edits.
func TestGlicolAsAModuleChangesASet(t *testing.T) {
	m, src := glicolModule(t)
	l := open(t, m, Options{CacheDir: t.TempDir()}).Lang()
	asWrittenDown(t, askedToChange(t, l, src))
}

func askedToChange(t *testing.T, l lang.Reader, src string) *answers {
	a := &answers{}
	steps, ok1 := lang.As[lang.Stepper](l)
	notes, ok2 := lang.As[lang.NoteWriter](l)
	keeper, ok3 := lang.As[lang.TakeKeeper](l)
	mover, ok4 := lang.As[lang.PartMover](l)
	solo, ok5 := lang.As[lang.Soloist](l)
	if !(ok1 && ok2 && ok3 && ok4 && ok5) {
		t.Fatalf("its abilities: steps %v, notes %v, takes %v, parts %v, solo %v", ok1, ok2, ok3, ok4, ok5)
	}
	sets := append([]aSet{
		{"a set with a lead", "// bpm 100\n// midi notes play lead\n// lead vel 100 60\nlead: speed 2 >> seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3 // mine\n\nkick: seq 60 60 >> bd 0.2\n"},
		{"a song", "// bpm 120\n// section a 2 bars: kick\n// section b 2 bars: kick bass\n~lfo: sin 2 >> mul 0.2 >> add 0.5\nkick: seq 60 _ 60 _ >> bd 0.3\nbass: seq 33 _ 45 _ >> sawsynth 0.01 0.2 >> mul ~lfo\n"},
		{"not a set", "한국어 🎹\nnot: a set (("},
		{"nothing", ""},
	}, setsIn(t, src, "glicol/starters", "examples")...)
	if len(sets) < 9 {
		t.Fatalf("%d sets", len(sets))
	}
	grids, changes, sections := 0, 0, 0
	for _, s := range sets {
		code := s.code
		n := lines(code)
		for _, p := range append(l.Read(code).Parts, lang.Part{Name: "nobody"}) {
			of := s.name + ", " + p.Name + ": "
			g := steps.Grid(code, p.Name)
			a.say(of+"its steps", g)
			if len(g.Cells) > 0 {
				grids++
				half, ok := steps.GridHalved(g)
				before, all := steps.GridNotesBefore(g, len(g.Cells)/2)
				a.say(of+"its steps doubled, halved and counted", steps.GridDoubled(g), half, ok, before, all)
			}
			a.say(of+"its notes counted, a free name, what it uses", notes.NoteCount(code, p.Name), notes.FreeName(code, p.Name), mover.Uses(code, p.Name))
			lifted, ok := mover.Lift(code, p.Name)
			a.say(of+"lifted, and fitted in", lifted, ok, mover.FitIn(lifted, code))
			alone, with, ok := mover.Alone(code, sets[0].code, p.Name)
			a.say(of+"alone", alone, with, ok)
			takes, now := keeper.KeptTakes(code, p.Name)
			a.say(of+"its takes", takes, now)
			edits, take, err := keeper.AddTake(code, p.Name, "seq 64 _ 67 _", []int{90, 70}, 2)
			a.say(of+"a take added", edits, take, err)
			if err == nil {
				changes++
				added, _ := lang.Apply(code, edits)
				back, err := keeper.UseTake(added, p.Name, 0)
				if len(back) == 0 {
					t.Errorf("%sthe first take again: %v", of, err)
				}
				a.say(of+"the first take again", back, err)
			}
			for _, at := range [][2]int{{p.First, 0}, {p.First, len(p.Name) + 7}, {p.Last, 30}, {n + 2, 1}} {
				here := fmt.Sprintf("%sat %v: ", of, at)
				parts, index, text, ok := notes.NoteAt(code, at[0], at[1])
				a.say(here+"the note", parts, index, text, ok)
				edits, ok := notes.TypeNotes(code, at[0], at[1], []int{48, 52})
				a.say(here+"notes typed", edits, ok)
				edits, said, ok := notes.SlideNotes(code, at[0], at[1], at[1]+9)
				a.say(here+"a slide", edits, said, ok)
				if ok {
					changes++
				}
			}
		}
		for _, by := range []int{2, -12} {
			edits, moved, err := notes.Transpose(code, 1, n, by)
			a.say(fmt.Sprintf("%s: transposed by %d", s.name, by), edits, moved, err)
			if err == nil && moved > 0 {
				changes++
			}
		}
		a.say(s.name+": whether its parts can be told apart", solo.Apart(code))
		for section := range songmodel.For(l, code).Song.Sections { // a section the set has: it is asked of no other
			sections++
			text, ok := solo.OnlyOf(code, section, []string{"kick", "lead"})
			a.say(fmt.Sprintf("%s: section %d alone", s.name, section), solo.Only(code, section), text, ok)
		}
	}
	if grids < 10 || changes < 10 || sections < 2 {
		t.Errorf("%d grids, %d changes and %d sections were asked for", grids, changes, sections)
	}
	// what is of no set
	most, bars, voices := keeper.TakeLimits()
	hand := []lang.HandNote{{Beat: 0, Note: 60, Velocity: 100}, {Beat: 1.5, Note: 64, Velocity: 70}, {Beat: 1.5, Note: 67, Velocity: 70}}
	code, vel, lost := keeper.TakeCode(hand, 1, 4)
	if most == 0 || code == "" {
		t.Errorf("takes: limits %d %d %d, code %q", most, bars, voices, code)
	}
	a.say("takes: the limits, and one played by hand", most, bars, voices, keeper.TakeBars(5.5, 4), code, vel, lost, keeper.TakeNotes(code))
	chords := [][]int{{60, 64, 67}, {65, 69, 72}}
	scale, chorded := notes.ScaleCode("s", "C major", chords[0]), notes.ChordsCode("c", "C  F", chords)
	plays, through := mover.PlugExample("p", false, "Kars", "soft"), mover.PlugExample("p", true, "Kars", "soft")
	if scale == "" || chorded == "" || plays == "" || through == "" {
		t.Errorf("a scale %q, chords %q, a plug-in's examples %q and %q", scale, chorded, plays, through)
	}
	a.say("a scale's code, and chords'", scale, chorded)
	a.say("a plug-in's examples", plays, through)
	return a
}
