package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// soak runs a set again once what it waited for is there: here the other
// version of Glicol it asks for, as long sounds are waited for too.
func TestSoakPlaysASetThatHasToWait(t *testing.T) {
	if testing.Short() {
		t.Skip("another version of the engine is compiled")
	}
	set := filepath.Join(t.TempDir(), "older.glicol")
	os.WriteFile(set, []byte("// glicol: 0.13.5\na: sin 440 >> mul 0.1\n"), 0o644)
	cmd := exec.Command(os.Args[0], "soak", "-seconds", "1", set)
	cmd.Env = append(os.Environ(), "SUSYNTH_IS_PROGRAM=1")
	out, _ := cmd.CombinedOutput()
	if !strings.Contains(string(out), "tracks          1") {
		t.Errorf("it does not play:\n%s", out)
	}
}
