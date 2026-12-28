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
//	a checkout beside this repository, if it is there: the tests then say so on
//	their standard error, with its commit, and in CI they fail. (go test shows what a
//	package writes when it fails, or with -v, and not when it passes)
//	otherwise the module's repository, fetched at the commit pinned here
//
// Nothing of a module is kept in this repository.
package modtest

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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
		Repo: "https://github.com/CurtisD4q/susynth-sonicpi-module", Commit: "54187c87794138bf6e08683ac08391fb0ca71ad9",
		Folder: "susynth-sonicpi-module", Has: "effects", Env: "SUSYNTH_TEST_FX_SOURCE",
	}
	Glicol = Module{
		Repo: "https://github.com/CurtisD4q/susynth-glicol-module", Commit: "41c170e844c2360c8541e03385fed8b6c956cf61",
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

// said is the folders that beside has told of, in this program.
var said sync.Map

// beside is the checkout beside this repository, which the tests take in place of the
// pinned commit. It may be an old one, or have changes in it, and the tests are then of
// another module than the one everybody else tries: so that is said, once. In CI nobody
// is there to have put it there, and it is an error.
func (m Module) beside(dir string, ci bool, out io.Writer) (string, error) {
	at := "which commit it is at cannot be told"
	if head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output(); err == nil {
		at = "at " + strings.TrimSpace(string(head))[:12]
		if at == "at "+m.Commit[:12] {
			at += ", the pinned commit"
		} else {
			at += ", and not at the pinned " + m.Commit[:12]
		}
		if changed, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output(); err != nil || len(changed) > 0 {
			at += ", with changes of its own"
		}
	}
	text := fmt.Sprintf("the tests use the module in %s, beside this repository, %s", dir, at)
	if ci {
		return "", fmt.Errorf("%s: in CI they are to use the pinned commit", text)
	}
	if _, was := said.LoadOrStore(dir, true); !was {
		fmt.Fprintf(out, "modtest: %s (%s names another folder)\n", text, m.Env)
	}
	return dir, nil
}

// Source is a checkout of the module.
func (m Module) Source() (string, error) {
	if dir := os.Getenv(m.Env); dir != "" {
		return dir, nil
	}
	if root, err := Root(); err == nil {
		if beside := filepath.Join(filepath.Dir(root), m.Folder); exists(filepath.Join(beside, m.Has)) {
			return m.beside(beside, os.Getenv("CI") != "", os.Stderr)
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
