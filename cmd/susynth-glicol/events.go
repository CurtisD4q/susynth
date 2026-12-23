package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/paths"
)

// events prints what a set does as it plays (live.Events): the whole
// program's side of it, where the Rust events tool shows the engine's.
func events(args []string) int {
	fs := flag.NewFlagSet("events", flag.ExitOnError)
	secs := fs.Float64("seconds", 8, "seconds of the set to play")
	thenPath := fs.String("then", "", "a set to run halfway through")
	fs.Parse(args)
	if fs.NArg() != 1 || !(*secs > 0 && *secs <= 3600) {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	then := ""
	if *thenPath != "" {
		if then, ok = readSet(*thenPath); !ok {
			return 1
		}
	}
	e := engine.New()
	closePlugins := openPlugins(os.Stderr, e, paths.Expand(in), glicol.UsesPlugins(code) || glicol.UsesPlugins(then), nil)
	defer closePlugins()
	lines, err := live.Events(e, paths.CacheDir(), code, *secs, then)
	for _, l := range lines {
		fmt.Println(l)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
		return 1
	}
	return 0
}
