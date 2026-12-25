// Package modtest gets the tests what susynth no longer holds: the
// modules made beside it, each in a repository of its own. A set is
// written with the Sonic Pi module's effects and with Glicol's samples,
// and a test that plays one needs them.
//
// Where a module's files come from, in order:
//
//	a checkout named in the environment (SUSYNTH_TEST_FX_SOURCE for the
//	Sonic Pi module, SUSYNTH_TEST_GLICOL_SOURCE for the Glicol module)
//	a checkout beside this repository, if it is there
//	otherwise the module's repository, fetched at the commit pinned here
//
// Nothing of a module is kept in this repository.
package modtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Module is a module made beside susynth, as the tests fetch it.
type Module struct {
	Repo   string // where it is
	Commit string // the commit the tests are run with
	Folder string // what a checkout of it is called
	Has    string // a path in it, by which a checkout is known
	Env    string // the environment variable that names a checkout to use
}

// The modules the tests are run with.
var (
	SonicPi = Module{
		Repo: "https://github.com/CurtisD4q/susynth-sonicpi-module", Commit: "9d6d02ee09ba349322ba07176e93856f22b0e540",
		Folder: "susynth-sonicpi-module", Has: "effects", Env: "SUSYNTH_TEST_FX_SOURCE",
	}
	Glicol = Module{
		Repo: "https://github.com/CurtisD4q/susynth-glicol-module", Commit: "2c71a9040950a1ea146d42eb085492cc3c807b51",
		Folder: "susynth-glicol-module", Has: "samples.zip", Env: "SUSYNTH_TEST_GLICOL_SOURCE",
	}
)

// Root is this repository's folder, found from this file.
func Root() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("where this repository is cannot be told")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file))), nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Source is a checkout of the module.
func (m Module) Source() (string, error) {
	if dir := os.Getenv(m.Env); dir != "" {
		return dir, nil
	}
	if root, err := Root(); err == nil {
		if beside := filepath.Join(filepath.Dir(root), m.Folder); exists(filepath.Join(beside, m.Has)) {
			return beside, nil
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	dir := filepath.Join(cache, "susynth-test", m.Folder+"-"+m.Commit[:12])
	if exists(filepath.Join(dir, m.Has)) {
		return dir, nil
	}
	// fetched beside where it will be, and put in place whole: two
	// packages' tests may want it at once
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), "fetching-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	for _, args := range [][]string{
		{"init", "-q", tmp},
		{"-C", tmp, "fetch", "-q", "--depth", "1", m.Repo, m.Commit},
		{"-C", tmp, "checkout", "-q", "FETCH_HEAD"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("fetching %s at %s: %v\n%s", m.Repo, m.Commit[:12], err, out)
		}
	}
	if err := os.Rename(tmp, dir); err != nil && !exists(filepath.Join(dir, m.Has)) {
		return "", err
	}
	return dir, nil
}

// GlicolSamples is the Glicol module's archive of samples, as its file:
// the ones glicol.org loads, which a Glicol set is written with
// (internal/modsamples reads it).
func GlicolSamples() ([]byte, error) {
	dir, err := Glicol.Source()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, "samples.zip"))
}
