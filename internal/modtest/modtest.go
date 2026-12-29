// Package modtest gets the tests what susynth no longer holds: the
// modules made beside it, each in a repository of its own. A set is
// written in the Glicol module's language and with the Sonic Pi module's
// effects, and a test that plays one needs them. (Neither brings samples:
// internal/testsamples has the tests'.)
//
// Where a module's files come from, in order:
//
//	a checkout named in the environment (SUSYNTH_TEST_FX_SOURCE for the
//	Sonic Pi module, SUSYNTH_TEST_GLICOL_SOURCE for the Glicol module)
//	a checkout beside this repository, if it is there: it has to be at the commit
//	pinned here, with no changes of its own, and in CI there is to be none. Any
//	other is refused, and the tests fail and say how to have it used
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
	"strings"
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
		Repo: "https://github.com/CurtisD4q/susynth-sonicpi-module", Commit: "ab6165c5ba113c4120463c434c95c8cd252ad5e6",
		Folder: "susynth-sonicpi-module", Has: "effects", Env: "SUSYNTH_TEST_FX_SOURCE",
	}
	Glicol = Module{
		Repo: "https://github.com/CurtisD4q/susynth-glicol-module", Commit: "bca68616d02fdf232bd48da6610cf44e581990ff",
		Folder: "susynth-glicol-module", Has: "glicol", Env: "SUSYNTH_TEST_GLICOL_SOURCE",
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

// beside says whether the checkout beside this repository is one the tests may use:
// the pinned commit, as it is. An old one, or one with changes in it, would have them try
// another module than everybody else does, and nothing would show it: go test keeps
// what a package writes to itself where the package passes. So it is an error,
// unless m.Env names the folder. In CI there is nobody to have put one there.
func (m Module) beside(dir string, ci bool) error {
	why := ""
	head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	switch at := strings.TrimSpace(string(head)); {
	case err != nil || len(at) < 12:
		why = "which commit it is at cannot be told"
	case at != m.Commit:
		why = fmt.Sprintf("it is at %s, and not at the pinned %s", at[:12], m.Commit[:12])
	default:
		if changed, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output(); err != nil || len(changed) > 0 {
			why = "it is at the pinned commit " + m.Commit[:12] + ", with changes of its own"
		}
	}
	if why == "" && !ci {
		return nil
	}
	if ci {
		return fmt.Errorf("a module lies beside this repository, in %s: in CI the tests are to fetch the pinned commit %s", dir, m.Commit[:12])
	}
	return fmt.Errorf(`the module beside this repository, in %s, is not the one the tests are pinned to: %s.
To test with it all the same:    %s=%s go test ./...
To test with the pinned commit:  git -C %s checkout %s, with nothing changed in it; or move the folder away, and the commit is fetched`,
		dir, why, m.Env, dir, dir, m.Commit)
}

// Source is a checkout of the module.
func (m Module) Source() (string, error) {
	if dir := os.Getenv(m.Env); dir != "" {
		return dir, nil
	}
	if root, err := Root(); err == nil {
		if beside := filepath.Join(filepath.Dir(root), m.Folder); exists(filepath.Join(beside, m.Has)) {
			if err := m.beside(beside, os.Getenv("CI") != ""); err != nil {
				return "", err
			}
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
