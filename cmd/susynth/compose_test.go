package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

const smallPlan = `tempo: 140
key: A minor
title: Small ##alert(1)# one
section a 1 bar
  parts: bass kick
  level: -12 dB
  chords: Am
section b 1 bar
  parts: bass kick lead
  chords: F
  bass sound: saw, warm, decay 200 ms
part bass
  sound: sine, deep
  range: E1 to E2
  rhythm: R _ R R
  length: 90%
part kick
  sound: sample test_kick, dirty
  rhythm: X _ x _
  level: -3 dB
part lead
  sound: bell, glassy, pan -30%, echo 10%, echo time 1/2 beats
  range: A4 to A5
  notes: motif m
motif m: A4 _ C5 -
`

// A part whose sound needs an effects module that is not added is written into
// its set all the same, and the set says, on one line, that it plays without it.
func TestAPartIsMadeWithoutItsEffects(t *testing.T) {
	dir := t.TempDir()
	old, names := engine.UseEffects(nil), songmodel.EffectNames
	songmodel.EffectNames = func() []string { return modules.EffectNames(engine.EffectNames()) }
	t.Cleanup(func() { engine.UseEffects(old); songmodel.EffectNames = names })
	in := filepath.Join(dir, "small.plan")
	if err := os.WriteFile(in, []byte(smallPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"lead", "bass"} {
		if code := partCmd([]string{in, part}); code != 0 {
			t.Fatalf("%s: it ended with %d", part, code)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "small.glicol"))
	if err != nil || strings.Count(string(b), "\n// effects: optional\n") != 1 || !strings.Contains(string(b), "\nlead: ") || !strings.Contains(string(b), "\nbass: ") {
		t.Errorf("%v\n%s", err, b)
	}
}

// compose makes a set that checks out, says the plan's words as lines,
// levels each part to its job, and never loses a set that was there.
func TestCompose(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "small.plan"), filepath.Join(dir, "small.glicol")
	write := func(text string) {
		if err := os.WriteFile(in, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write(strings.Replace(smallPlan, "key: A minor\n", "", 1))
	if composeCmd([]string{in}) == 0 {
		t.Fatal("a plan with no key was made")
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("and written")
	}
	write(smallPlan)
	if composeCmd([]string{in}) != 0 {
		t.Fatal("not made")
	}
	set := read(out)
	for _, want := range []string{"// bpm 140\n", "// a level -12 dB\n", "// bass plays tone sine attack 5\n", "// bass through filter low_cut 25 high_cut 200\n",
		"// section b 1 bar: bass_b kick lead\n", "bass_b: seq", ">> sawsynth 0.005 0.2", `>> sp \test_kick`, "// kick through distortion distort 0.6\n",
		"// lead plays tone bell attack 2 decay 1200\n", "// lead through pan pan -0.3\n", "// lead through echo phase 0.5 decay 3 mix 0.1\n", "// bus room70 reverb room 0.7\n"} {
		if !strings.Contains(set, want) {
			t.Errorf("no %q in\n%s", want, set)
		}
	}
	if strings.Contains(set, "##") {
		t.Error("the title's JavaScript is in the set")
	}
	if check([]string{out}) != 0 {
		t.Error("the set does not check out")
	}
	// each part is where its job is, the kick 3 dB under
	rows, _, err := standing(out, sectionLevel.ReplaceAllString(set, ""), 4, func(string) (float64, bool) { return 0, true })
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"bass": -18, "bass_b": -18, "kick": -20, "lead": -23}
	for _, r := range rows {
		if d := r.at - want[r.name]; math.Abs(d) > 0.7 {
			t.Errorf("%s stands at %.1f dB, want %g", r.name, r.at, want[r.name])
		}
	}
	// a set that is there is kept
	if composeCmd([]string{in}) == 0 {
		t.Fatal("written over")
	}
	if err := os.WriteFile(out, []byte("// mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if composeCmd([]string{"-over", in}) != 0 {
		t.Fatal("-over did not write")
	}
	if read(filepath.Join(dir, "small.1.glicol")) != "// mine\n" || read(out) != set {
		t.Errorf("the old set was not kept, or the same plan made another:\n%s\n%s", set, read(out))
	}
}
