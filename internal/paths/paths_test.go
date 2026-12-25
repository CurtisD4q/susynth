package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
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

// A set or a plan is so big at most, and what has no end is no set.
func TestReadSet(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.glicol")
	for n, ok := range map[int]bool{0: true, MaxSet: true, MaxSet + 1: false} {
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
		if b, err := ReadSet(p); (err == nil) != ok || ok && len(b) != n {
			t.Errorf("%d bytes: %d are read, %v", n, len(b), err)
		}
	}
	if _, err := ReadSet("/dev/zero"); err == nil {
		t.Error("a file with no end is read")
	}
	if _, err := ReadSet(p + "x"); !os.IsNotExist(err) {
		t.Errorf("one that is not there: %v", err)
	}
}

// A pipe under a file's name is refused, and not waited for; the shell's own
// are read.
func TestASetThatIsAPipe(t *testing.T) {
	p := filepath.Join(t.TempDir(), "set.glicol")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() { _, err := ReadSet(p); done <- err }()
	select {
	case err := <-done:
		if err == nil || err.Error() != "set.glicol is not a file" {
			t.Errorf("%v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it is waited for")
	}
	for file, shell := range map[string]bool{"/dev/stdin": true, "/dev/fd/63": true, "/proc/self/fd/5": true, "/dev/shm/a.glicol": false, "/dev/fd/../shm/a.glicol": false, "/proc/7/a": false} {
		if fromShell(filepath.Clean(file)) != shell {
			t.Errorf("%s: the shell's is %v", file, !shell)
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	fmt.Fprint(w, "o: sin 440")
	w.Close()
	if b, err := ReadSet(fmt.Sprintf("/dev/fd/%d", r.Fd())); err != nil || string(b) != "o: sin 440" {
		t.Errorf("the shell's pipe: %q, %v", b, err)
	}
}
