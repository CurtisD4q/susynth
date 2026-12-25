// Package fxtest gives a package's tests the effects susynth's sets are
// written with. susynth holds no effect that changes sound: they are the
// Sonic Pi module's, in a repository of its own, and run in that module's
// helper program. A test that plays a set through one needs the helper,
// and gets it here: built from the module's source, at the commit pinned
// below, against the kit as it is in this tree.
//
// SUSYNTH_TEST_FX_HELPER names a helper already built, to use as it is;
// otherwise the module's source is had as internal/modtest has it. The
// tests are given Glicol's samples too, which are the Glicol module's.
//
// A package's TestMain calls Main. If the helper cannot be had, the
// package's tests fail and say why: the sound of every set is held by
// them, and they are not passed over quietly.
package fxtest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/CurtisD4q/susynth/internal/modules"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/fxhost"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/internal/modsamples"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Helper is the Sonic Pi module's effects helper, built for this
// computer, in a folder of its own that the caller removes.
func Helper() (path, dir string, err error) {
	if h := os.Getenv("SUSYNTH_TEST_FX_HELPER"); h != "" {
		return h, "", nil
	}
	repo, err := modtest.Root()
	if err != nil {
		return "", "", err
	}
	src, err := modtest.SonicPi.Source()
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

// Main runs a package's tests with the Glicol module as the language
// (internal/glicoltest) and with the Sonic Pi module's effects added to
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
	glicoltest.Use()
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
	// and Glicol's samples, which are the Glicol module's
	samples, err := glicolSamples()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fxtest: these tests need the Glicol module's samples, which could not be had:\n"+strings.TrimSpace(err.Error()))
		return 1
	}
	synth.AddSampleSet(samples)
	return m.Run()
}

// Install adds the Sonic Pi module and the Glicol module to the modules
// folder dir, as a person adds them, for a test that runs the program
// itself: the program then has their effects and samples as any susynth
// with them added has.
func Install(dir string) error {
	glicol, err := modtest.Glicol.Source()
	if err != nil {
		return err
	}
	if _, err := modules.Add(dir, glicol, true); err != nil {
		return fmt.Errorf("adding the Glicol module: %w", err)
	}
	path, built, err := Helper()
	if built != "" {
		defer os.RemoveAll(built)
	}
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	src, err := os.MkdirTemp("", "susynth-fxtest-module-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(src)
	sum := sha256.Sum256(b)
	man, _ := json.Marshal(modules.Manifest{
		Susynth: modules.Format, Name: "sonicpi", Kind: modules.KindEffects, Version: "0.0.0",
		Files: map[string]modules.File{modules.HelperRole(runtime.GOOS, runtime.GOARCH): {Name: "helper", SHA256: hex.EncodeToString(sum[:])}},
	})
	if err := os.WriteFile(filepath.Join(src, "helper"), b, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(src, modules.ManifestFile), man, 0o644); err != nil {
		return err
	}
	if _, err := modules.Add(dir, src, true); err != nil {
		return fmt.Errorf("adding the Sonic Pi module: %w", err)
	}
	return nil
}

// glicolSamples is the Glicol module's samples, read.
func glicolSamples() (*modsamples.Archive, error) {
	b, err := modtest.GlicolSamples()
	if err != nil {
		return nil, err
	}
	return modsamples.Read(b)
}
