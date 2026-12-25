package glicolrun

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// cache is where the compiled engine is kept between the tests.
var cache = filepath.Join(os.TempDir(), "susynth-test-cache")

// reader is what an engine asks of the reader that goes with it, and no
// more: these tests need no module's reader started.
type reader struct{}

func (reader) Describe() lang.Description {
	return lang.Description{Name: "glicol", Version: "0.13.4", CommentMark: "//"}
}
func (reader) Read(string) lang.Reading { return lang.Reading{} }
func (reader) DrumNames() lang.DrumNames {
	return lang.DrumNames{Names: []string{"bd", "sn", "hh"}, Prefixes: []lang.DrumPrefix{{Prefix: "sp:", Shown: "@sp."}}}
}

// explains is what a trial asks of a language's road.
type explains struct{ lang.Conductor }

func (explains) Explain(_ string, _, _ int, said string) string { return said }

// plays is Glicol's engine, from the module the tests are pinned to.
var plays = EngineFrom(reader{}, func(version string) ([]byte, error) {
	src, err := modtest.Glicol.Source()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(src, map[string]string{"0.13.4": "engine.wasm", "0.13.5": "engine-0-13-5.wasm"}[version]))
})

func opts() lang.Options {
	return lang.Options{Version: "0.13.4", SampleRate: 44100, CacheDir: cache}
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
	tr, err := runner.StartTrial(runner.Conducted(runner.Conduct{Reader: reader{}, Conductor: explains{}, Engine: plays, Refused: Refused}), opts())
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
// the thread that renders, as Glicol's reader reads it: this is what the
// one that was compiled in said of each of these lines.
func TestFixedIsReadAsTheReaderReadsIt(t *testing.T) {
	fixed := Fixed("//")
	for line, want := range map[string]bool{
		"// glicol: fixed":              true,
		"//glicol:fixed":                true,
		"  // glicol:  0.13.5 ,FIXED  ": true,
		"// glicol: 0.13.4,fixed":       true,
		"// glicol: vFixed":             true,
		"// glicol: unfixed":            false,
		"// glicol fixed":               false,
		"// Glicol: fixed":              false,
		"// glicol :fixed":              false,
		"// so glicol: fixed":           false,
		"// glicol: fixed\r":            true,
		"// glicol: 0.13.5":             false,
		"// glicol:":                    false,
		"//// glicol: fixed":            false,
		"o: sin 1 // glicol: fixed":     false,
		"// glicol:\u00a0fixed":         false,
		"// glicol: fixed.":             false,
		"// glicol: `fixed`":            false,
		"// a glicol: b, glicol: fixed": false,
		"// glicol:\tfixed":             true,
		"// glicol: is fixed: today":    false,
	} {
		for _, code := range []string{line, "o: sin 440\n" + line + "\np: saw 100", "a: script `\n" + line + "\n`"} {
			if got := fixed(code); got != want {
				t.Errorf("fixed is %v of %q, and is to be %v", got, code, want)
			}
		}
	}
	// the sets that ask for it, and no other
	asks, sets := map[string]bool{"comments_song.glicol": true, "fixed_filters.glicol": true, "fixed_synths.glicol": true}, 0
	for _, glob := range []string{"../live/testdata/sound/*.glicol", "../live/testdata/compat/ok/*.glicol"} {
		files, _ := filepath.Glob(glob)
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if sets++; fixed(string(b)) != asks[filepath.Base(f)] {
				t.Errorf("%s: fixed is %v", f, fixed(string(b)))
			}
		}
	}
	if sets < 60 {
		t.Errorf("%d sets", sets)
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
