package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/testsamples"
	"github.com/CurtisD4q/susynth/kit/plan"
)

// A drum word of a plan is the drum of the set's language, or a sample of the
// person's own by the word's name. Where there is neither, the word is refused with
// what to do about it, and nothing is written.
func TestAPlansDrumWords(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_DATA", dir)
	t.Cleanup(func() { synth.LoadSamples(filepath.Join(dir, "none")) })
	in, set := filepath.Join(dir, "drum.plan"), filepath.Join(dir, "drum.glicol")
	made := func(sound string) (code string, said string) {
		t.Helper()
		text := "idea: a drum\nstyle: house\ntempo: 120\nkey: A minor\nsection a 1 bar\n  parts: kick\npart kick\n  sound: " + sound + "\n  rhythm: x _ x _\n"
		if err := os.WriteFile(in, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(set)
		out, err := os.Create(filepath.Join(dir, "said"))
		if err != nil {
			t.Fatal(err)
		}
		was := os.Stdout
		os.Stdout = out
		ok := composeCmd([]string{in}) == 0
		os.Stdout = was
		_ = out.Close()
		b, _ := os.ReadFile(out.Name())
		c, err := os.ReadFile(set)
		if ok != (err == nil) {
			t.Errorf("%s: made %v, and the set: %v", sound, ok, err)
		}
		if now, _ := os.ReadFile(in); string(now) != text {
			t.Errorf("%s: the plan was changed", sound)
		}
		return string(c), string(b)
	}
	for sound, want := range map[string]string{"kick": ">> bd ", "snare": ">> sn ", "closed hat": ">> hh 0.03", "open hat, decay 300 ms": ">> hh 0.3"} {
		if code, said := made(sound); !strings.Contains(code, want) {
			t.Errorf("%s, want %q: %s\n%s", sound, want, said, code)
		}
	}
	for _, word := range []string{"808 kick", "808 snare", "club kick", "clap", "crash", "ride", "cowbell", "low tom", "rim"} {
		code, said := made(word)
		for _, want := range []string{"drum.plan:8: error: part kick sounds " + word, "Glicol has no " + word + " of its own",
			"say one of Glicol's own (kick, snare, hat, closed hat, open hat)", "name the file " + strings.ReplaceAll(word, " ", "_") + ".wav", "add the community sounds: https://"} {
			if code != "" || !strings.Contains(said, want) {
				t.Errorf("%s does not say %q: %s", word, want, said)
			}
		}
	}
	kick, err := testsamples.Set{}.FLAC(testsamples.Kick)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.SamplesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, sound := range map[string]string{"808_kick": "808 kick", "clap": "clap", "kick": "kick"} {
		if err := os.WriteFile(filepath.Join(paths.SamplesDir(), name+".flac"), kick, 0o644); err != nil {
			t.Fatal(err)
		}
		if code, said := made(sound); !strings.Contains(code, `sp \`+name+" ") || !strings.Contains(said, "plays your sample "+name) {
			t.Errorf("%s, with the sample there: %s\n%s", sound, said, code)
		}
	}
	// a sample by its name that is not there
	if code, _ := made("sample nowhere"); code != "" {
		t.Errorf("made with a sample there is none of:\n%s", code)
	}
}

// Every plan in examples makes a set that plays where nothing is added but the
// Glicol module, and there are no samples. What it goes without is said once by
// each command: which effects, and which module has them.
func TestTheExamplePlansNeedGlicolAlone(t *testing.T) {
	if testing.Short() {
		t.Skip("composes, checks and plays each")
	}
	glicol, err := modtest.Glicol.Source()
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	if _, err := modules.Add(filepath.Join(dir, "data", "modules"), glicol, false); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command(os.Args[0], args...)
		cmd.Env = append(os.Environ(), "SUSYNTH_IS_PROGRAM=1", chosen.Env+"=module", "HOME="+dir,
			"SUSYNTH_DATA="+filepath.Join(dir, "data"), "SUSYNTH_CACHE="+filepath.Join(dir, "cache"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	plans, _ := filepath.Glob("../../examples/plans/*.plan")
	if len(plans) < 2 {
		t.Fatalf("%d plans", len(plans))
	}
	for _, p := range plans {
		set := filepath.Join(dir, strings.TrimSuffix(filepath.Base(p), ".plan")+".glicol")
		for _, args := range [][]string{{"compose", "-o", set, p}, {"check", "-listen", set}, {"render", "-seconds", "4", "-stems", set}} {
			out, err := run(args...)
			if err != nil || strings.Count(out, "plays without distortion, filter") != 1 || strings.Count(out, "the sonicpi module brings") != 1 ||
				strings.Count(out, "note: ")+strings.Count(out, "warning: ") != 1 {
				t.Fatalf("susynth %s: %v\n%s", strings.Join(args, " "), err, out)
			}
			// and what to do for its levels, where they are set
			if strings.Contains(out, "make the set again with susynth compose -over") != (args[0] == "compose") {
				t.Errorf("susynth %s says of its levels:\n%s", args[0], out)
			}
		}
		// a set that does not say so is refused, as any other is
		b, _ := os.ReadFile(set)
		text := strings.Replace(string(b), "// effects: optional\n", "", 1)
		if text == string(b) || os.WriteFile(set, []byte(text), 0o644) != nil {
			t.Fatal("the set does not say that its effects are optional")
		}
		if out, err := run("check", set); err == nil || !strings.Contains(out, "is not found: it is an effect the sonicpi module brings") {
			t.Errorf("without the line: %v\n%s", err, out)
		}
	}
}

// Every job a plan can give has a level to be balanced to.
func TestThePlansJobsHaveLevels(t *testing.T) {
	for job := range plan.Jobs {
		if _, ok := roleOf(job); !ok {
			t.Errorf("no level for the job %s", job)
		}
	}
}
