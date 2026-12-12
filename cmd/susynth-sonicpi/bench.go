package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/paths"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// bench measures the Ruby side of a set, with no sound: how long Ruby takes
// to start, to take a run, to say its first note, to take the code again
// while it plays (what ^E costs), and each step of time. These are the
// figures the work on starting and running Ruby faster is measured by.
func bench(args []string) int {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	secs := fs.Float64("seconds", 16, "seconds of the set to run")
	step := fs.Float64("step", 0.01, "seconds between advances (a render's is 0.01)")
	cold := fs.Bool("cold", false, "start with no compiled Ruby on disk, as a first run does")
	fs.Parse(args)
	// written so that NaN fails them too
	if fs.NArg() != 1 || !(*secs > 1 && *secs <= 3600) || !(*step > 0 && *step <= 1) {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	cache := paths.CacheDir()
	if *cold {
		dir, err := os.MkdirTemp("", "susynth-sonicpi-bench")
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
			return 1
		}
		defer os.RemoveAll(dir)
		cache = dir
	}

	t0 := time.Now()
	vm := rubyvm.Start(cache)
	vm.SetTables(synth.SynthNames(), synth.SampleTable())
	<-vm.Ready()
	start := time.Since(t0)
	if err := vm.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	defer vm.Close()

	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	if _, err := vm.StopAll(); err != nil {
		return fail(err)
	}
	g := engine.New().Grid()
	if _, err := vm.Grid(g.At, g.Beat, g.BPM); err != nil {
		return fail(err)
	}

	// the run, then time until Ruby says its first note
	t1 := time.Now()
	ms, err := vm.Run(1, 0, 0, code)
	run := time.Since(t1)
	if err != nil {
		return fail(err)
	}
	first := time.Duration(-1)
	if hasEvent(ms) {
		first = run
	}

	var steps []time.Duration
	// a slow step, and whether Ruby collected its garbage in it
	slow, slowGC, slowEv, lastGC := 0, 0, 0, -1
	n := int(*secs / *step + 0.5)
	again := max(1, n/2) // halfway through, take the code again, as ^E does
	var edit time.Duration
	for i := 1; i <= n; i++ {
		at := float64(i)**step + 0.05
		if i == again {
			t := time.Now()
			if _, err := vm.RunMode(2, 0, at+0.5, "pass", code); err != nil {
				return fail(err)
			}
			edit = time.Since(t)
		}
		t := time.Now()
		ms, err := vm.Advance(at)
		d := time.Since(t)
		if err != nil {
			return fail(err)
		}
		steps = append(steps, d)
		gcs := gcCount(ms)
		if d > 5*time.Millisecond {
			slow++
			if lastGC >= 0 && gcs > lastGC {
				slowGC++
			}
			if hasEvent(ms) {
				slowEv++
			}
		}
		if gcs >= 0 {
			lastGC = gcs
		}
		if first < 0 && hasEvent(ms) {
			first = time.Since(t1)
		}
	}
	vm.StopAll()

	slices.Sort(steps)
	pct := func(p float64) time.Duration { return steps[min(len(steps)-1, int(p*float64(len(steps))))] }
	kind := "warm"
	if *cold {
		kind = "cold"
	}
	ms2 := func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) }
	fmt.Printf("set           %s (%.0fs, steps of %.0f ms)\n", in, *secs, *step*1000)
	fmt.Printf("start (%s)  %s\n", kind, ms2(start))
	fmt.Printf("run           %s\n", ms2(run))
	if first >= 0 {
		fmt.Printf("first note    %s after the run began\n", ms2(first))
	} else {
		fmt.Printf("first note    none\n")
	}
	fmt.Printf("run again     %s (while playing, as ^E)\n", ms2(edit))
	fmt.Printf("step          median %s, 99%% %s, worst %s (%d steps)\n", ms2(pct(0.5)), ms2(pct(0.99)), ms2(steps[len(steps)-1]), len(steps))
	fmt.Printf("slow steps    %d over 5 ms: %d with a garbage collection, %d with notes\n", slow, slowGC, slowEv)
	fmt.Printf("ruby memory   %.1f MB\n", float64(vm.Memory())/(1<<20))
	return 0
}

// gcCount is how many collections Ruby had made by the end of a step, or -1.
func gcCount(ms []rubyvm.Msg) int {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].Kind() == "gc" {
			var n int
			if _, err := fmt.Sscan(ms[i].Arg(0), &n); err == nil {
				return n
			}
		}
	}
	return -1
}

func hasEvent(ms []rubyvm.Msg) bool {
	for _, m := range ms {
		if m.Kind() == "ev" {
			return true
		}
	}
	return false
}
