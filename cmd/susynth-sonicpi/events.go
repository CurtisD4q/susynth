package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
)

// events prints every message Ruby sends Go while a set plays, one line each,
// as Ruby wrote it. Time moves on as a render moves it (in 10 ms steps, 50 ms
// ahead), but nothing is played, so the output depends only on Ruby and the
// set. Ruby's garbage collection counts ("gc") are left out unless asked
// for: they are a measurement, not something the set does. Kept as golden
// files, it shows whether a change to how Ruby is run changes what Ruby
// says: scripts/golden.sh records and compares them.
func events(args []string) int {
	fs := flag.NewFlagSet("events", flag.ExitOnError)
	out := fs.String("o", "", "output file (default: standard output)")
	secs := fs.Float64("seconds", 16, "seconds of the set to run")
	step := fs.Float64("step", 0.01, "seconds between advances (a render's is 0.01)")
	gc := fs.Bool("gc", false, "keep the gc lines (Ruby's collection counts, which change with how Ruby is run)")
	fs.Parse(args)
	// written so that NaN fails them too
	if fs.NArg() != 1 || !(*secs > 0 && *secs <= 3600) || !(*step > 0 && *step <= 1) {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	vm, ok := startRuby()
	if !ok {
		return 1
	}
	defer vm.Close()

	f := os.Stdout
	if *out != "" {
		var err error
		if f, err = os.Create(*out); err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
			return 1
		}
		defer f.Close()
	}
	w := bufio.NewWriter(f)
	defer w.Flush()

	err := dumpEvents(vm, code, *secs, *step, func(at float64, ms []rubyvm.Msg) {
		for _, m := range ms {
			if m.Kind() == "gc" && !*gc {
				continue
			}
			fmt.Fprintf(w, "%.2f\t%s\n", at, strings.Join(m, "\t"))
		}
	})
	if err != nil {
		w.Flush()
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	return 0
}

// dumpEvents runs code from time 0 as live.Render does, without an engine to
// play it, and hands each exchange's messages to emit with the time Ruby was
// asked to reach (0 for the run itself).
func dumpEvents(vm *rubyvm.VM, code string, seconds, step float64, emit func(at float64, ms []rubyvm.Msg)) error {
	if _, err := vm.StopAll(); err != nil {
		return err
	}
	g := engine.New().Grid()
	if _, err := vm.Grid(g.At, g.Beat, g.BPM); err != nil {
		return err
	}
	ms, err := vm.Run(1, 0, 0, code)
	emit(0, ms)
	if err != nil {
		return err
	}
	// whole steps counted, not added up, so every run asks for the same times
	n := int(seconds/step + 0.5)
	for i := 1; i <= n; i++ {
		at := float64(i)*step + 0.05
		ms, err := vm.Advance(at)
		emit(at, ms)
		if err != nil {
			return err
		}
	}
	_, err = vm.StopAll()
	return err
}
