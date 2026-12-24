package find

import (
	"fmt"
	"os"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modsamples"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// What is found is found among the samples there are, and the program
// holds none of its own: these tests run with the Glicol module's, as a
// susynth with that module added does.
func TestMain(m *testing.M) {
	b, err := modtest.GlicolSamples()
	var samples *modsamples.Archive
	if err == nil {
		samples, err = modsamples.Read(b)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "these tests need the Glicol module's samples, which could not be had:", err)
		os.Exit(1)
	}
	synth.AddSampleSet(samples)
	os.Exit(m.Run())
}
