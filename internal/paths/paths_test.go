package paths

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder the program made under the name it had before is moved to its
// new name the first time it is asked for, with what is in it; one that is
// there already is left alone, and the old variables are still read.
func TestFoldersOfTheOldNameAreKept(t *testing.T) {
	for _, name := range []string{"SUSYNTH_DATA", "SUSYNTH_CONFIG", "SUSYNTH_GLICOL_DATA", "SUSYNTH_GLICOL_CONFIG"} {
		t.Setenv(name, "")
	}
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	old := filepath.Join(base, "susynth-glicol", "sets")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "mine.glicol"), []byte("o: sin 440"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := DataDir(), filepath.Join(base, "susynth"); got != want {
		t.Fatalf("the data folder is %s, want %s", got, want)
	}
	if b, err := os.ReadFile(filepath.Join(SetsDir(), "mine.glicol")); err != nil || string(b) != "o: sin 440" {
		t.Errorf("the set did not come with its folder: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(base, "susynth-glicol")); !os.IsNotExist(err) {
		t.Errorf("the old folder is still there: %v", err)
	}

	// both there: the new one is used, and the old is not touched
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := DataDir(); got != filepath.Join(base, "susynth") {
		t.Errorf("with both folders, the data folder is %s", got)
	}
	if _, err := os.Stat(old); err != nil {
		t.Errorf("the old folder was touched: %v", err)
	}

	// neither there: the new name, and nothing is made
	fresh := t.TempDir()
	t.Setenv("XDG_DATA_HOME", fresh)
	if got := DataDir(); got != filepath.Join(fresh, "susynth") {
		t.Errorf("a fresh data folder is %s", got)
	}

	t.Setenv("SUSYNTH_GLICOL_DATA", filepath.Join(fresh, "elsewhere"))
	if got := DataDir(); got != filepath.Join(fresh, "elsewhere") {
		t.Errorf("the old variable is not read: %s", got)
	}
	t.Setenv("SUSYNTH_DATA", filepath.Join(fresh, "here"))
	if got := DataDir(); got != filepath.Join(fresh, "here") {
		t.Errorf("the new variable does not come first: %s", got)
	}
}
