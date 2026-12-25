package live

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fx"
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
		!strings.Contains(first[0].Text, "sonicpi (40 effects: https://github.com/CurtisD4q/susynth-sonicpi-module)") ||
		!strings.Contains(first[0].Text, "glicol (the language of .glicol sets and 54 samples") {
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
	// a sample the Glicol module brings, with no samples but a person's own
	const drums = "kick: seq 60 _ 60 _ >> sp \\808bd\n"
	if got := Missing(main.Reader(), drums); len(got) != 0 {
		t.Errorf("with the samples here: %+v", got)
	}
	oldSets := synth.UseSampleSets()
	t.Cleanup(func() { synth.UseSampleSets(oldSets...) })
	if got := Missing(main.Reader(), drums); len(got) != 1 || !strings.Contains(got[0].Text, `\808bd is not found: it is a sample the glicol module brings`) {
		t.Errorf("a sample that is not here: %+v", got)
	}
	synth.UseSampleSets(oldSets...)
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
