package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicolvm"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// warm compiles Glicol's engine into the cache now, so the first launch
// does not wait for it. `susynth install` runs it; running it again
// does no harm.
func warm(args []string) int {
	if len(args) != 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	t := time.Now()
	vm, err := glicolvm.New(context.Background(), glicolvm.Options{SampleRate: engine.SampleRate, BPM: live.DefaultBPM, CacheDir: paths.CacheDir()})
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth warm:", err)
		return 1
	}
	vm.Close()
	fmt.Printf(inWords("{Lang} is ready (%.1f s); it is kept in %s.\n"), time.Since(t).Seconds(), paths.CacheDir())
	return 0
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
	fmt.Println()
	warm(nil)
}
