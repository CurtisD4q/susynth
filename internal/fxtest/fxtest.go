// Package fxtest gives a package's tests the effects susynth's sets are
// written with. susynth holds no effect that changes sound: they are the
// Sonic Pi module's, in a repository of its own, and run in that module's
// helper program. A test that plays a set through one needs the helper,
// and gets it here: built from the module's source, at the commit pinned
// below, against the kit as it is in this tree.
//
// Where the module's source comes from, in order:
//
//	SUSYNTH_TEST_FX_HELPER   a helper already built: it is used as it is
//	SUSYNTH_TEST_FX_SOURCE   a checkout of the module to build from
//	../susynth-sonicpi-module, beside this repository, if it is there
//	otherwise                the module's repository, cloned at Commit
//
// A package's TestMain calls Main. If the helper cannot be had, the
// package's tests fail and say why: the sound of every set is held by
// them, and they are not passed over quietly.
package fxtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/fxhost"
	"github.com/CurtisD4q/susynth/internal/songmodel"
)

// The Sonic Pi module the tests are run with.
const (
	Repo   = "https://github.com/CurtisD4q/susynth-sonicpi-module"
	Commit = "c955fe5cd2bca8b360ff93576513ae7746f09e8d"
)

// root is this repository's folder, found from this file.
func root() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("where this repository is cannot be told")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file))), nil
}

// source is a checkout of the module to build the helper from.
func source(repo string) (string, error) {
	if dir := os.Getenv("SUSYNTH_TEST_FX_SOURCE"); dir != "" {
		return dir, nil
	}
	if beside := filepath.Join(filepath.Dir(repo), "susynth-sonicpi-module"); isDir(filepath.Join(beside, "effects")) {
		return beside, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	dir := filepath.Join(cache, "susynth-test", "sonicpi-module-"+Commit[:12])
	if isDir(filepath.Join(dir, "effects")) {
		return dir, nil
	}
	// cloned beside where it will be, and put in place whole: two
	// packages' tests may want it at once
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), "cloning-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	for _, args := range [][]string{
		{"init", "-q", tmp},
		{"-C", tmp, "fetch", "-q", "--depth", "1", Repo, Commit},
		{"-C", tmp, "checkout", "-q", "FETCH_HEAD"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("fetching the Sonic Pi module (%s at %s): %v\n%s", Repo, Commit[:12], err, out)
		}
	}
	if err := os.Rename(tmp, dir); err != nil && !isDir(filepath.Join(dir, "effects")) {
		return "", err
	}
	return dir, nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Helper is the Sonic Pi module's effects helper, built for this
// computer, in a folder of its own that the caller removes.
func Helper() (path, dir string, err error) {
	if h := os.Getenv("SUSYNTH_TEST_FX_HELPER"); h != "" {
		return h, "", nil
	}
	repo, err := root()
	if err != nil {
		return "", "", err
	}
	src, err := source(repo)
	if err != nil {
		return "", "", err
	}
	if dir, err = os.MkdirTemp("", "susynth-fxtest-"); err != nil {
		return "", "", err
	}
	// the module's own go.mod names a susynth by its version; the helper
	// is built against the kit in this tree, so that the two speak alike
	mod := filepath.Join(dir, "go.mod")
	text := "module github.com/CurtisD4q/susynth-sonicpi-module\n\ngo 1.26.0\n\nrequire github.com/CurtisD4q/susynth v0.0.0\n\nreplace github.com/CurtisD4q/susynth => " + repo + "\n"
	if err := os.WriteFile(mod, []byte(text), 0o644); err != nil {
		return "", dir, err
	}
	path = filepath.Join(dir, "susynth-sonicpi-fx")
	cmd := exec.Command("go", "build", "-modfile="+mod, "-o", path, "./cmd/susynth-sonicpi-fx")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", dir, fmt.Errorf("building the Sonic Pi module's helper from %s: %v\n%s", src, err, out)
	}
	return path, dir, nil
}

// Main runs a package's tests with the Sonic Pi module's effects added to
// the engine's, as they are in a susynth that has the module. It is the
// whole of a TestMain:
//
//	func TestMain(m *testing.M) { fxtest.Main(m) }
func Main(m *testing.M) {
	os.Exit(Run(m))
}

// Run is Main for a TestMain that has more to do: it gives what m.Run
// gave, to exit with.
func Run(m *testing.M) int {
	if !fxhost.Supported() {
		fmt.Fprintln(os.Stderr, "fxtest: this system cannot run an effects helper, and the tests that need effects are not run")
		return 0
	}
	path, dir, err := Helper()
	if dir != "" {
		defer os.RemoveAll(dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fxtest: these tests need the Sonic Pi module's effects, which could not be had:\n"+strings.TrimSpace(err.Error()))
		return 1
	}
	host, err := fxhost.Open(fxhost.Config{Path: path, Name: "the Sonic Pi module's effects"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "fxtest:", err)
		return 1
	}
	defer host.Close()
	engine.AddEffects(host)
	songmodel.EffectNames = engine.EffectNames
	return m.Run()
}
