package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// warm says that the engine is kept only where it is, and what happened
// where it is not. Each case is a program of its own, as it is for a
// person: this test again, with warmTest set.
func TestWarmSaysWhatWasKept(t *testing.T) {
	const warmTest = "SUSYNTH_TEST_WARM"
	if os.Getenv(warmTest) != "" {
		os.Exit(warm(nil))
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := func(cache string) (string, int) {
		c := exec.Command(self, "-test.run=^TestWarmSaysWhatWasKept$")
		c.Env = append(os.Environ(), warmTest+"=1", "SUSYNTH_CACHE="+cache)
		out, _ := c.CombinedOutput()
		return string(out), c.ProcessState.ExitCode()
	}
	dir := t.TempDir()

	good := filepath.Join(dir, "good")
	if out, code := run(good); code != 0 || !strings.Contains(out, "it is kept in "+good) {
		t.Errorf("a folder that can be written gave %d: %s", code, out)
	}
	kept, _ := filepath.Glob(filepath.Join(good, "compiled", "*", "*", "*"))
	if len(kept) == 0 {
		t.Fatal("nothing was kept")
	}
	if raceOn {
		// each case compiles the engine anew, in a program that has the detector
		// too: half a minute each. The others are run without it
		return
	}
	for _, f := range kept {
		if err := os.Truncate(f, 1000); err != nil {
			t.Fatal(err)
		}
	}
	if out, code := run(good); code != 0 || !strings.Contains(out, "it is kept in "+good) || strings.Contains(out, "damaged") {
		t.Errorf("files cut short gave %d: %s", code, out)
	}
	for _, f := range kept {
		if st, err := os.Stat(f); err != nil || st.Size() <= 1000 {
			t.Errorf("%s was cut short, and is not compiled again: %v", f, err)
		}
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 { // root deletes what it likes
		for _, f := range kept {
			os.Truncate(f, 1000)
			os.Chmod(filepath.Dir(f), 0o500)
			defer os.Chmod(filepath.Dir(f), 0o700)
		}
		if out, code := run(good); code != 1 || !strings.Contains(out, "is ready") || !strings.Contains(out, "damaged") || strings.Contains(out, "it is kept") {
			t.Errorf("files cut short that cannot be deleted gave %d: %s", code, out)
		}
	}

	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cannot := map[string]string{"a folder that cannot be made": filepath.Join(file, "in")}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 { // root writes where it likes
		shut := filepath.Join(dir, "shut")
		if err := os.Mkdir(shut, 0o500); err != nil {
			t.Fatal(err)
		}
		cannot["a folder that cannot be written"] = shut
	}
	for what, cache := range cannot {
		out, code := run(cache)
		if code != 1 || !strings.Contains(out, "is ready") || !strings.Contains(out, "could not be kept in "+cache+": ") || strings.Contains(out, "it is kept") {
			t.Errorf("%s gave %d: %s", what, code, out)
		}
	}
}
