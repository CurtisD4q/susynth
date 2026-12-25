package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Whoever updates from 1.5.2 has their sets, samples and settings under
// the program's old name. Installing writes a list into the folder of the
// new name, and a folder of the old name is moved only while there is none
// of the new: so it has to be moved before the installer writes. Were it
// not, their sets would be left where susynth does not look.
func TestInstallingMovesTheOldFolderFirst(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the folders are named here as on Linux")
	}
	home := t.TempDir()
	share := filepath.Join(home, ".local", "share")
	old := filepath.Join(share, "susynth-glicol")
	for _, f := range []string{"sets/mine.glicol", "samples/kick.wav", "installed.txt"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(old, f)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(old, f), []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(os.Args[0], "install")
	cmd.Env = []string{"SUSYNTH_IS_PROGRAM=1", "HOME=" + home, "PATH=" + os.Getenv("PATH")}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	for _, f := range []string{"sets/mine.glicol", "samples/kick.wav"} {
		if b, err := os.ReadFile(filepath.Join(share, "susynth", f)); err != nil || string(b) != f {
			t.Errorf("%s did not come along: %q, %v", f, b, err)
		}
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("the folder under the old name is still there (%v)", err)
	}
}

// Installing with no language added ends with what to add. Taking susynth
// away does not: it said "susynth has no language yet ... Then start
// susynth again" to someone who had just removed it.
func TestOnlyInstallingSaysWhichLanguageToAdd(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the folders are named here as on Linux")
	}
	home := t.TempDir()
	run := func(what string) string {
		t.Helper()
		cmd := exec.Command(os.Args[0], what)
		cmd.Env = []string{"SUSYNTH_IS_PROGRAM=1", "HOME=" + home, "PATH=" + os.Getenv("PATH")}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", what, err, out)
		}
		return string(out)
	}
	if out := run("install"); !strings.Contains(out, "susynth modules add") {
		t.Errorf("install does not say what to add:\n%s", out)
	}
	if out := run("uninstall"); strings.Contains(out, "language") {
		t.Errorf("uninstall speaks of a language:\n%s", out)
	}
}
