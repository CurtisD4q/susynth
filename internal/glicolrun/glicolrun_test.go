package glicolrun

import (
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/glicolvm"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// cache is where the compiled engine is kept between the tests.
var cache = filepath.Join(os.TempDir(), "susynth-test-cache")

// plays is Glicol's engine, from the files the program carries.
var plays = EngineFrom(glicol.Lang, func(version string) ([]byte, error) {
	gz, ok := glicolvm.Carried(version)
	if !ok {
		return nil, errors.New("there is no Glicol " + version)
	}
	return gz, nil
})

func opts() lang.Options {
	return lang.Options{Version: glicol.DefaultVersion, SampleRate: 44100, CacheDir: cache}
}

// Glicol plays as the interface's Player does: each heard chain's sound,
// and its notes with the drum each strikes.
func TestThePlayerPlays(t *testing.T) {
	p, err := runner.Start(plays, opts(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if have, busy := p.Engines(); have != 2 || busy != 0 {
		t.Errorf("engines %d, busy %d", have, busy)
	}
	code := "lead: seq 60 62 >> sawsynth 0.01 0.1 >> mul 0.2\nkick: seq 60 _ >> bd 0.1"
	if err := p.SetTempo(120); err != nil {
		t.Fatal(err)
	}
	if err := p.UpdateParts([]string{code}, nil); err != nil {
		t.Fatal(err)
	}
	var parts []string
	loud, notes, drums := false, 0, 0
	for i := 0; i < 200; i++ { // about a second
		b, err := p.Render(256)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts[:0], b.Parts...)
		for _, s := range b.Sound {
			for _, v := range s {
				loud = loud || v > 0.01 || v < -0.01
			}
		}
		for _, n := range b.Notes {
			notes++
			if n.Part == "kick" && n.Drum != "" {
				drums++
			}
		}
	}
	if len(parts) != 2 || !loud || notes < 3 || drums == 0 {
		t.Errorf("parts %v, loud %v, %d notes, %d of them a drum", parts, loud, notes, drums)
	}
	if err := p.Send("lead", 2, 0, 0.1); err != nil {
		t.Errorf("a number sent to lead's mul: %v", err)
	}
	if err := p.Restart(); err != nil {
		t.Error(err)
	}
}

// The trial Glicol takes code first: what it refuses is said with its
// line, and it goes on trying after.
func TestTheTrialSaysWhatGlicolRefuses(t *testing.T) {
	tr, err := runner.StartTrial(runner.Conducted(runner.Conduct{Reader: glicol.Lang, Conductor: glicol.Conductor, Engine: plays, Refused: Refused}), opts())
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if err := tr.Try("o: sin 440 >> mul 0.1", true, nil); err != nil {
		t.Fatalf("good code: %v", err)
	}
	bad := "o: sin 440\n  >> nosuchnode 1"
	err = tr.Try(bad, true, nil)
	line, _, _, refused := Refused(err)
	if err == nil || !refused || line != 2 {
		t.Fatalf("bad code: %v (refused %v, line %d)", err, refused, line)
	}
	if _, _, _, ok := Refused(os.ErrClosed); ok {
		t.Error("an error that is no refusal is taken for one")
	}
	given := 0
	err = tr.Try("o: sin 440 >> mul 0.1", false, func(has map[string]bool, add runner.AddSample) error {
		given++
		has["x"] = true
		return nil
	})
	if err != nil || given != 1 {
		t.Errorf("after a refusal: %v, asked for samples %d times", err, given)
	}
	var none *runner.Trial
	if err := none.Try("o: sin 440", false, nil); err == nil {
		t.Error("no trial Glicol, and code is taken")
	}
	none.Close()
}

// A set shared among engines sounds as it does in one: the same parts,
// and every sample of each the same. The engines are the kit's Players,
// and the pool that plays them as one is the same for every language.
func TestEnginesBesideEachOtherPlayAsOne(t *testing.T) {
	code := "lead: seq 60 62 _ 67 >> sawsynth 0.01 0.1 >> mul 0.2\nkick: seq 60 _ 60 _ >> bd 0.1\nhat: seq _ 60 _ 60 >> hh 0.05 >> mul 0.3\nbass: seq 33 _ 45 _ >> sawsynth 0.01 0.2 >> mul 0.2\n"
	play := func(engines int) (map[string][]float32, int) {
		p, err := runner.Start(plays, opts(), engines)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		// its chains use none of each other: a line or two an engine
		lines := strings.SplitAfter(code, "\n")
		parts := []string{code}
		if engines == 3 {
			parts = []string{lines[0] + lines[3], lines[1], lines[2]}
		}
		if err := p.UpdateParts(parts, nil); err != nil {
			t.Fatal(err)
		}
		if have, busy := p.Engines(); have != engines || busy != engines {
			t.Errorf("%d engines: have %d, busy %d", engines, have, busy)
		}
		out, notes := map[string][]float32{}, 0
		for range 150 {
			b, err := p.Render(441)
			if err != nil {
				t.Fatal(err)
			}
			for i, name := range b.Parts {
				out[name] = append(out[name], b.Sound[i]...)
			}
			last := 0
			for _, n := range b.Notes {
				if n.Frame < last {
					t.Errorf("%d engines: notes out of order", engines)
				}
				last = n.Frame
			}
			notes += len(b.Notes)
		}
		return out, notes
	}
	one, oneNotes := play(1)
	three, threeNotes := play(3)
	if len(one) != 4 || len(three) != 4 || oneNotes != threeNotes || oneNotes < 5 {
		t.Fatalf("parts %d and %d, notes %d and %d", len(one), len(three), oneNotes, threeNotes)
	}
	for name, a := range one {
		b := three[name]
		if len(a) != len(b) {
			t.Fatalf("%s: %d samples in one engine, %d in three", name, len(a), len(b))
		}
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("%s: sample %d is %v in one engine and %v in three", name, i, a[i], b[i])
			}
		}
	}
}

// One Glicol is the kit's Player with what else it may be, and an engine
// that is none of those is still played: what it cannot do is said.
func TestAPlayerOfTheKitIsEnough(t *testing.T) {
	p, err := runner.Start(bare{}, opts(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.UpdateParts([]string{"a", "b"}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := p.Render(64)
	if err != nil || len(b.Parts) != 2 || len(b.Sound[0]) != 128 {
		t.Fatalf("rendered %v: %v", b.Parts, err)
	}
	if err := p.SetTempo(90); err != nil {
		t.Error(err)
	}
	if p.Restart() == nil || p.WaitForBar(true) == nil || p.Send("a", 0, 0, 1) == nil {
		t.Error("an engine that cannot start again, wait for a bar or take a number did")
	}
	if p.HandVoices() != 0 || p.HandNote(60, 1) || p.Pending() != 0 || p.NotNumbers() != 0 {
		t.Error("an engine with no hand notes and no count gave some")
	}
	p.SetInput(nil)
	p.RenameUntilTaken(map[string]string{"a": "b"})
}

// bare is an engine that is the kit's Player and nothing more: each
// plays one part, called by its code.
type bare struct{}

func (bare) Start(lang.Options) (lang.Player, error) { return &barePlayer{}, nil }

type barePlayer struct{ code string }

func (p *barePlayer) Update(code string) error                          { p.code = code; return nil }
func (p *barePlayer) SetTempo(float64) error                            { return nil }
func (p *barePlayer) AddSample(string, []float32, []float32, int) error { return nil }
func (p *barePlayer) Close() error                                      { return nil }
func (p *barePlayer) Render(frames int) (lang.Block, error) {
	if p.code == "" {
		return lang.Block{}, nil
	}
	return lang.Block{Parts: []string{p.code}, Sound: [][]float32{make([]float32, 2*frames)}}, nil
}

// Whether code asks for the fixed filters is read without the reader, on
// the thread that renders, and as the reader reads it.
func TestFixedIsReadAsTheReaderReadsIt(t *testing.T) {
	var sets []string
	for _, glob := range []string{"../live/testdata/sound/*.glicol", "../live/testdata/compat/ok/*.glicol", "../glicol/starters/*.glicol"} {
		files, _ := filepath.Glob(glob)
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			sets = append(sets, string(b))
		}
	}
	if len(sets) < 76 {
		t.Fatalf("%d sets", len(sets))
	}
	for _, line := range []string{
		"// glicol: fixed", "//glicol:fixed", "  // glicol:  0.13.5 ,FIXED  ", "// glicol: 0.13.4,fixed", "// glicol: vFixed",
		"// glicol: unfixed", "// glicol fixed", "// Glicol: fixed", "// glicol :fixed", "// so glicol: fixed", "// glicol: fixed\r",
		"// glicol: 0.13.5", "// glicol:", "//// glicol: fixed", "o: sin 1 // glicol: fixed", "// glicol:\u00a0fixed", "// glicol: fixed.",
		"// glicol: `fixed`", "// a glicol: b, glicol: fixed", "// glicol:\tfixed", "// glicol: is fixed: today",
	} {
		sets = append(sets, line, "o: sin 440\n"+line+"\np: saw 100", "a: script `\n"+line+"\n`")
	}
	fixed, yes := Fixed(glicol.Lang.Describe().CommentMark), 0
	for _, s := range sets {
		got, want := fixed(s), glicol.FixedFilters(s)
		if got != want {
			t.Errorf("fixed is %v, and the reader says %v, of %.200q", got, want, s)
		}
		if want {
			yes++
		}
	}
	if yes < 10 {
		t.Errorf("only %d sets ask for it: the test says little", yes)
	}
}

// What runs an engine file needs nothing of the Glicol compiled in: it
// plays a module's engine with none of it there.
func TestTheEngineIsRunWithoutTheReader(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Fields(string(out)) {
		switch path.Base(p) {
		case "glicol", "glicoljs", "builtinglicol", "glicolmodule":
			t.Errorf("internal/glicolrun comes with %s", p)
		}
	}
}
