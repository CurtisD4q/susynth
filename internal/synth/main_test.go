package synth

import (
	"os"
	"testing"

	"github.com/CurtisD4q/susynth/internal/testsamples"
)

// The program holds no samples of its own, and these tests play some made
// for them, as a module would bring them.
func TestMain(m *testing.M) {
	AddSampleSet(testsamples.Set{})
	os.Exit(m.Run())
}
