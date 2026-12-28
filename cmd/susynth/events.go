package main

import (
	"flag"
	"fmt"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// events prints what a set does as it plays (live.Events): the whole
// program's side of it, where the Rust events tool shows the engine's.
func events(args []string) int {
	fs := flag.NewFlagSet("events", flag.ExitOnError)
	secs := fs.Float64("seconds", 8, "seconds of the set to play")
	thenPath := fs.String("then", "", "a set to run halfway through")
	fs.Parse(args)
	if fs.NArg() != 1 || !(*secs > 0 && *secs <= 3600) {
		fmt.Fprint(stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	then := ""
	if *thenPath != "" {
		if was, now := languageOf(in), languageOf(*thenPath); was != now {
			fmt.Fprintf(stderr, "susynth events: %s is a set in %s, and %s one in %s: -then runs a set in the language that is playing\n", in, was, *thenPath, now)
			return 1
		}
		if then, ok = readSet(*thenPath); !ok {
			return 1
		}
	}
	e := engine.New()
	closePlugins := openPlugins(stderr, e, paths.Expand(in), songOf(code).UsesPlugins() || songOf(then).UsesPlugins(), nil)
	defer closePlugins()
	lines, err := live.EventsIn(playing, e, paths.CacheDir(), code, *secs, then)
	for _, l := range lines {
		fmt.Fprintln(stdout, l)
	}
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	return 0
}
