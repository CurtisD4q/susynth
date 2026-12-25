package ui

import (
	"os"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
)

// The tests are of a susynth whose Glicol is the module's: unless the
// environment says otherwise, nothing of a Glicol compiled in is asked.
func TestTheTestsAreRunWithTheGlicolModule(t *testing.T) {
	if from := os.Getenv(chosen.Env); from != "built-in" && !chosen.Module() {
		t.Fatalf("%s is %q, and the language is not a module's", chosen.Env, from)
	}
}
