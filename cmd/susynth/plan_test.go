package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/testsamples"
	"github.com/CurtisD4q/susynth/kit/plan"
)

// A plan whose drum is a sample there is none of is not at fault: which one
// is said, and nothing is written. With a file of that name in the samples
// folder the set is made. (The plan's words for drums mean samples by the
// names glicol.org has for them, and no module brings those.)
func TestComposeSaysWhichSampleAPlanNeeds(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_DATA", dir)
	t.Cleanup(func() { synth.LoadSamples(filepath.Join(dir, "none")) })
	in := filepath.Join(dir, "drum.plan")
	const drum = "idea: a drum\nstyle: house\ntempo: 120\nkey: A minor\nsection a 1 bar\n  parts: kick\npart kick\n  sound: 808 kick\n  rhythm: x _ x _\n"
	if err := os.WriteFile(in, []byte(drum), 0o644); err != nil {
		t.Fatal(err)
	}
	said, err := os.Create(filepath.Join(dir, "said"))
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stderr
	os.Stderr = said
	code := composeCmd([]string{in})
	os.Stderr = was
	_ = said.Close()
	b, _ := os.ReadFile(said.Name())
	if code == 0 || !strings.Contains(string(b), `there is no sample called \808bd`) {
		t.Errorf("it ended with %d and said %q", code, b)
	}
	set := filepath.Join(dir, "drum.glicol")
	if _, err := os.Stat(set); err == nil {
		t.Error("a set was written")
	}
	kick, err := testsamples.Set{}.FLAC(testsamples.Kick)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.SamplesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.SamplesDir(), "808bd.flac"), kick, 0o644); err != nil {
		t.Fatal(err)
	}
	if composeCmd([]string{in}) != 0 {
		t.Error("not made, with the sample there")
	}
	if b, err := os.ReadFile(set); err != nil || !strings.Contains(string(b), `sp \808bd`) {
		t.Errorf("%v\n%s", err, b)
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
