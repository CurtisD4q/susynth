package soundfile

import (
	"os"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

// What a sound file's lines come to in a set is asked of the Glicol
// module.
func TestMain(m *testing.M) {
	glicoltest.Use()
	os.Exit(m.Run())
}
