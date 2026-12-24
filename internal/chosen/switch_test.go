package chosen

import (
	"os"
	"strings"
	"testing"
)

// With the switch on, the language is the module's and not the one
// compiled in: a run of the tests that is meant to prove the module (the
// as-module job) does not pass by quietly asking the Glicol compiled in.
func TestTheSwitchIsTaken(t *testing.T) {
	from := os.Getenv(Env)
	want := from == "module" || strings.HasPrefix(from, "module:")
	if Module() != want {
		t.Fatalf("%s is %q, and the language is the module's: %v", Env, from, Module())
	}
}
