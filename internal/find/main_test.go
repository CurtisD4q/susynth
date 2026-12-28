package find

import (
	"os"
	"testing"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/testsamples"
)

// What is found is found among the samples there are, and the program
// holds none of its own: these tests run with some made for them.
func TestMain(m *testing.M) {
	synth.AddSampleSet(testsamples.Set{})
	os.Exit(m.Run())
}
