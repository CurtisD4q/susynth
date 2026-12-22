package main

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plan"
	"github.com/susynth/susynth-glicol/internal/synth"
)

// Every sample the dictionary's sounds play comes with the program.
func TestThePlansSoundsAreHere(t *testing.T) {
	own := map[string]bool{}
	for _, n := range synth.BuiltinSamples() {
		own[n] = true
	}
	for _, w := range plan.Words("sound") {
		if n, ok := strings.CutPrefix(w.Means, "sample "); ok && !own[n] {
			t.Errorf("%s plays %s, which is not one of Glicol's samples", w.Name, n)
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
