package synth

import (
	"fmt"
	"os"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modsamples"
	"github.com/CurtisD4q/susynth/internal/modtest"
)

// glicolSamples is the Glicol module's samples, which these tests play.
var glicolSamples *modsamples.Archive

// The program holds no samples of its own: Glicol's are the Glicol
// module's, and the tests here that play one run with them, as a susynth
// with that module added does.
func TestMain(m *testing.M) {
	b, err := modtest.GlicolSamples()
	if err == nil {
		glicolSamples, err = modsamples.Read(b)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "these tests need the Glicol module's samples, which could not be had:", err)
		os.Exit(1)
	}
	AddSampleSet(glicolSamples)
	os.Exit(m.Run())
}
