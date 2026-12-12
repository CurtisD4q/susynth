package main

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/paths"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
)

// warm compiles Ruby into the cache now, so the first launch does not wait
// for it. `susynth-sonicpi install` runs it; running it again does no harm (with
// the cache in place it only starts Ruby once and stops).
func warm(args []string) int {
	if len(args) != 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	t := time.Now()
	vm := rubyvm.Start(paths.CacheDir())
	defer vm.Close()
	select {
	case <-vm.Ready():
	case <-time.After(2 * time.Second):
		fmt.Println("Compiling Ruby for this computer, once, so susynth-sonicpi starts quickly (10–15 s)…")
		<-vm.Ready()
	}
	if err := vm.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi warm:", err)
		return 1
	}
	fmt.Printf("Ruby is ready (%.1f s); it is kept in %s.\n", time.Since(t).Seconds(), paths.CacheDir())
	return 0
}

// warmAfterInstall runs warm once `susynth-sonicpi install` has put susynth-sonicpi in
// place. The cache is the person's own, so an install for everyone
// (--system) or through sudo leaves it to each person's first launch. A
// failure here does not fail the install: the first launch compiles Ruby
// as before.
func warmAfterInstall(args []string) {
	if len(args) == 0 || args[0] != "install" || os.Getenv("SUDO_USER") != "" || slices.Contains(args[1:], "--system") {
		return
	}
	fmt.Println()
	warm(nil)
}
