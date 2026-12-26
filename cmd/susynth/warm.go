package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// warm compiles the language's engine into the cache now, so the first
// launch does not wait for it: the engine that plays, which is the added
// module's when the language is. `susynth install` runs it; running it again
// does no harm. Where it cannot be kept, warm has not done what it is for:
// it says why, and gives 1.
func warm(args []string) int {
	if len(args) != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	t := time.Now()
	vm, err := startEngine("", live.DefaultBPM, paths.CacheDir())
	if err != nil {
		fmt.Fprintln(stderr, "susynth warm:", err)
		return 1
	}
	vm.Close()
	took := time.Since(t).Seconds()
	switch err := wasmcache.Lost(); {
	case errors.Is(err, wasmcache.ErrDamaged):
		fmt.Fprintf(stderr, inWords("{Lang} is ready (%.1f s), but %s has a damaged file that susynth could not delete, so each start compiles it again. Delete the folder compiled in it, then: susynth warm\n"), took, paths.CacheDir())
		return 1
	case err != nil:
		fmt.Fprintf(stderr, inWords("{Lang} is ready (%.1f s), but it could not be kept in %s: %v. Until it can be, each start compiles it again.\n"), took, paths.CacheDir(), err)
		return 1
	}
	fmt.Fprintf(stdout, inWords("{Lang} is ready (%.1f s); it is kept in %s.\n"), took, paths.CacheDir())
	return 0
}

// compileAdded compiles the language just added, so that the first set does
// not wait for it. The module is added whatever comes of it: what is not
// compiled now is at the first start, as before. Through sudo it is left to
// that, as warmAfterInstall leaves it.
func compileAdded(out io.Writer) {
	if os.Getenv("SUDO_USER") != "" {
		return
	}
	fmt.Fprintln(out, "compiling it for this computer, once: a few seconds, or longer on a slow one. Ctrl+C leaves it to the first start")
	t := time.Now()
	// this program may have looked for a language before there was this one
	run, err := chosen.FromModule(modulesDir(), paths.CacheDir())
	if err == nil {
		var vm lang.Player
		if vm, err = run.Engine().Start(lang.Options{Version: run.VersionOf(""), SampleRate: engine.SampleRate, CacheDir: paths.CacheDir()}); err == nil {
			vm.Close()
			err = wasmcache.Lost()
		}
	}
	if err != nil {
		fmt.Fprintf(out, "it is added, and will be compiled at the first start: that could not be done now (%v)\n", err)
		return
	}
	fmt.Fprintf(out, "compiled in %.1f s\n", time.Since(t).Seconds())
}

// warmAfterInstall runs warm once `susynth install` has put susynth in
// place. The cache is the person's own, so an install for everyone
// (--system) or through sudo leaves it to each person's first launch. A
// failure here does not fail the install: the first launch compiles it
// as before.
func warmAfterInstall(args []string) {
	if len(args) == 0 || args[0] != "install" || os.Getenv("SUDO_USER") != "" || slices.Contains(args[1:], "--system") {
		return
	}
	fmt.Fprintln(stdout)
	warm(nil)
}
