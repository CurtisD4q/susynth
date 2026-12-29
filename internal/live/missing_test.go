package live

import (
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// A set that asks for an effect no added module brings is not played, and
// is told what was not found and which module brings it; with the effect
// there, it plays.
func TestASetThatNeedsWhatIsNotHereIsNotPlayed(t *testing.T) {
	const set = "// bpm 120\n// lead through reverb room 0.8\n// bus space echo phase 0.25\n// pad sends 0.3 to space\nlead: seq 60 _ 67 _ >> sawsynth 0.01 0.2 >> mul 0.3\npad: seq 48 >> sawsynth 0.1 0.5 >> mul 0.1\n"
	if got := Missing(main.Reader(), set); len(got) != 0 {
		t.Fatalf("with the effects here: %+v", got)
	}
	// a susynth with no effects but its own routing, as one is with no
	// effects module added
	old := engine.UseEffects(fx.Join(synth.Routing{}))
	oldNames := songmodel.EffectNames
	songmodel.EffectNames = engine.EffectNames
	t.Cleanup(func() { engine.UseEffects(old); songmodel.EffectNames = oldNames })

	got := Missing(main.Reader(), set)
	if len(got) != 2 || got[0].Line != 2 || got[1].Line != 3 ||
		!strings.Contains(got[0].Text, "reverb is not found: it is an effect the sonicpi module brings") ||
		!strings.Contains(got[1].Text, "echo is not found") || !strings.Contains(got[0].Text, "susynth-sonicpi-module") {
		t.Fatalf("missing: %+v", got)
	}
	// with no module added at all, that is said first, once
	NoModules = func() bool { return true }
	t.Cleanup(func() { NoModules = nil })
	if first := Missing(main.Reader(), set); len(first) != 3 || first[0].Line != 0 || !strings.Contains(first[0].Text, "this susynth has no modules added") ||
		!strings.Contains(first[0].Text, "sonicpi (the language of .rb sets, its synths and samples, 40 effects: https://github.com/CurtisD4q/susynth-sonicpi-module)") ||
		!strings.Contains(first[0].Text, "glicol (the language of .glicol sets, its synths, and starter songs: ") {
		t.Errorf("with no modules: %+v", first)
	}
	if got := Missing(main.Reader(), "lead: seq 60 >> sawsynth 0.01 0.2\n"); len(got) != 0 {
		t.Errorf("a set that lacks nothing is told of modules: %+v", got)
	}
	NoModules = nil
	// checking the set says the same, and no more: it would not be played
	seq := New(engine.New(), t.TempDir())
	defer seq.Close()
	checked := seq.Check(set)
	if len(checked) != 2 || checked[0].Kind != "err" || checked[0].Line != 2 || !strings.Contains(checked[1].Text, "echo is not found") {
		t.Errorf("checked: %+v", checked)
	}
	// a plug-in is not an effect a module brings, and neither is a set with none
	if got := Missing(main.Reader(), "// lead through sfizz\nlead: seq 60 >> sawsynth 0.01 0.2\n"); len(got) != 0 {
		t.Errorf("a plug-in: %+v", got)
	}
	// a sample there is none of is not of a module: a set that names one plays
	if got := Missing(main.Reader(), "kick: seq 60 _ 60 _ >> sp \\nosuch\n"); len(got) != 0 {
		t.Errorf("a sample that is not here: %+v", got)
	}
	var out int
	notes, err := Render(engine.New(), t.TempDir(), set, 1, func(b []float32) error { out += len(b); return nil })
	if err != nil {
		t.Fatal(err)
	}
	said := 0
	for _, n := range notes {
		if n.Kind == "err" && strings.Contains(n.Text, "is not found") {
			said++
		}
	}
	if out != 0 || said != 2 {
		t.Errorf("rendered %d samples, said %d times: %+v", out, said, notes)
	}
	// the same set with nothing asked for that is missing plays
	notes, err = Render(engine.New(), t.TempDir(), "// bpm 120\nlead: seq 60 _ 67 _ >> sawsynth 0.01 0.2 >> mul 0.3\n", 1, func(b []float32) error { out += len(b); return nil })
	if err != nil || out == 0 {
		t.Errorf("a set that needs nothing: %d samples, %v, %+v", out, err, notes)
	}
}

// An effects module that is added and whose program would not start: a
// set that asks for one of its effects, or for an effect susynth cannot
// place, is not played, and is told why the module's effects are not here.
// A set that asks for no such effect plays.
func TestASetIsNotPlayedPastAModuleWhoseEffectsDidNotStart(t *testing.T) {
	old := engine.UseEffects(fx.Join(synth.Routing{}))
	oldNames := songmodel.EffectNames
	songmodel.EffectNames = engine.EffectNames
	t.Cleanup(func() { engine.UseEffects(old); songmodel.EffectNames = oldNames; BrokenEffects = nil })
	const known = "// bpm 120\n// lead through reverb room 0.8\nlead: seq 60 _ 67 _ >> sawsynth 0.01 0.2 >> mul 0.2\n"
	const other = "// bpm 120\n// lead through duller amount 0.5\nlead: seq 60 _ 67 _ >> sawsynth 0.01 0.2 >> mul 0.2\n"
	const none = "// bpm 120\nlead: seq 60 _ 67 _ >> sawsynth 0.01 0.2 >> mul 0.2\n"
	if got := Missing(main.Reader(), other); len(got) != 0 {
		t.Fatalf("a name susynth cannot place, with nothing broken, is a plug-in's to find: %+v", got)
	}
	BrokenEffects = func() []string {
		return []string{"the sonicpi module's effects ended before it greeted: exit status 1"}
	}
	got := Missing(main.Reader(), known)
	if len(got) != 2 || got[0].Line != 0 || !strings.Contains(got[0].Text, "ended before it greeted") || !strings.Contains(got[0].Text, "susynth modules remove") ||
		got[1].Line != 2 || !strings.Contains(got[1].Text, "that module's effects are not here (susynth modules check sonicpi says why)") || strings.Contains(got[1].Text, "is not added") {
		t.Errorf("an effect of the module that did not start: %+v", got)
	}
	BrokenEffects = func() []string { return []string{"the dull module's effects ended before it greeted: exit status 1"} }
	if got := Missing(main.Reader(), other); len(got) != 2 || !strings.Contains(got[1].Text, "duller is not found: it may be an effect of a module whose effects are not here") {
		t.Errorf("a name susynth cannot place, past a module that did not start: %+v", got)
	}
	if got := Missing(main.Reader(), none); len(got) != 0 {
		t.Errorf("a set with no effect is played: %+v", got)
	}
}

// A set that says its effects are optional is played without those that are
// not here: its chains are heard as they are, a bus on one gives nothing, and
// what it goes without is said once, however often it is run.
func TestASetPlaysWithoutItsOptionalEffects(t *testing.T) {
	old, oldNames := engine.UseEffects(fx.Join(synth.Routing{})), songmodel.EffectNames
	songmodel.EffectNames = func() []string { return modules.EffectNames(engine.EffectNames()) }
	t.Cleanup(func() { engine.UseEffects(old); songmodel.EffectNames = oldNames })
	const plain = "a: sin 440 >> mul 0.1\nb: sin 220 >> mul 0.1\n"
	const code = "// effects: optional\n// a through reverb room 0.9\n// bus far echo\n// a sends 1 to far\n// b through echo phase 0.25\n" + plain
	sound := func(code string) (out []float32) {
		notes, err := Render(engine.New(), testCache, code, 0.5, func(b []float32) error { out = append(out, b...); return nil })
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range notes {
			if n.Kind == "err" {
				t.Errorf("%+v", n)
			}
		}
		return out
	}
	if a, b := sound(code), sound(plain); len(a) == 0 || !slices.Equal(a, b) {
		t.Error("it does not sound as the set does with no effects")
	}
	// written without its space it is the same line, and of other words it is none
	l := main.Reader()
	for line, want := range map[string]bool{"// effects:optional": true, "//effects:  optional since then": true, "// effects: optionally": false, "// effects: none": false} {
		if got := Without(l, line+"\n// a through reverb\n"+plain) != ""; got != want {
			t.Errorf("%s: %v", line, got)
		}
	}
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run(code, 1)
	s.Run(code+"// a level 0.9\n", 2)
	var said []string
	for _, n := range s.Notes() {
		if n.Warn {
			said = append(said, n.Text)
		}
	}
	if len(said) != 1 || !strings.HasPrefix(said[0], "the set plays without reverb, echo: effects the sonicpi module brings") {
		t.Errorf("said: %q", said)
	}
	if n := s.Check(code); len(n) != 1 || !n[0].Warn || n[0].Kind != "log" || n[0].Text != said[0] {
		t.Errorf("checked: %+v", n)
	}
	if got := Without(main.Reader(), strings.Replace(code, ": optional", ": optionally", 1)); got != "" {
		t.Errorf("another line is taken for it: %q", got)
	}
}

// Of an effect that the language would refuse with every module here, no module
// is said to bring it: what the language has to say of it is said instead.
func TestAnEffectThatIsTheLanguagesOwnIsNoModules(t *testing.T) {
	old, oldNames := engine.UseEffects(fx.Join(synth.Routing{})), songmodel.EffectNames
	songmodel.EffectNames = func() []string { return modules.EffectNames(engine.EffectNames()) }
	t.Cleanup(func() { engine.UseEffects(old); songmodel.EffectNames = oldNames })
	const code = "// bus b lpf\n// a sends 0.3 to b\n// a through hpf\na: sin 440 >> mul 0.1\n"
	if got := Missing(main.Reader(), code); len(got) != 0 {
		t.Errorf("said to be a module's: %+v", got)
	}
	var said string
	notes, err := Render(engine.New(), testCache, code, 0.2, func([]float32) error { return nil })
	for _, n := range notes {
		said += n.Kind + ": " + n.Text + "\n"
	}
	if err != nil || !strings.Contains(said, "lpf is Glicol's own node") || strings.Contains(said, "module") {
		t.Errorf("%v, says:\n%s", err, said)
	}
	if got := Missing(main.Reader(), "// bus c reverb\n"+code); len(got) != 1 || !strings.Contains(got[0].Text, "the sonicpi module brings") {
		t.Errorf("one that a module does bring: %+v", got)
	}
}

// An effect that the language has something of its own for is not said to be missing:
// with the module that brings it the set would be refused all the same. The checker
// says what is wrong, with the module and without it.
func TestAnEffectTheLanguageWouldRefuse(t *testing.T) {
	main := mainLanguage()
	old, oldNames := engine.UseEffects(fx.Join(synth.Routing{})), songmodel.EffectNames
	songmodel.EffectNames = func() []string { return modules.EffectNames(engine.EffectNames()) }
	t.Cleanup(func() { engine.UseEffects(old); songmodel.EffectNames = oldNames })
	got := Missing(main.Reader(), "// bus a reverb\n// bus b ixi_techno\n// bus c nbpf\nk: seq 60 >> bd 0.2\n")
	if len(got) != 1 || got[0].Line != 1 {
		t.Errorf("missing: %+v", got)
	}
	for name, want := range map[string]bool{"reverb": false, "ixi_techno": true} {
		if refuses(main.Reader(), name) != want {
			t.Errorf("%s: refused %v", name, !want)
		}
		if refuses(taker{main.Reader()}, name) == want {
			t.Errorf("%s: a language that is asked is not listened to", name)
		}
	}
}

// taker is a language that takes ixi_techno, and no reverb.
type taker struct{ lang.Reader }

func (taker) TakesEffects(names []string) (out []lang.Taken) {
	for _, n := range names {
		out = append(out, lang.Taken{Name: n, Taken: n != "reverb"})
	}
	return out
}
