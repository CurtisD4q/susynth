package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/glicolvm"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/paths"
)

// bench measures Glicol's side of a set, with no sound: how long its
// engine takes to start, to take the code, to make its first sound, to
// take the code again while it plays (what ^E costs), and each block of
// sound against the time it stands for. These are the figures the work on
// running Glicol faster is measured by.
func bench(args []string) int {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	secsFlag := fs.Float64("seconds", 16, "seconds of the set to run")
	secs := secsFlag
	step := fs.Float64("step", 0.01, "seconds of sound a step makes (the engine's blocks are 0.01)")
	cold := fs.Bool("cold", false, "start with no compiled engine on disk, as a first run does")
	chains := fs.Bool("chains", false, "how many chains play at once: copies of one chain, more each time")
	chain := fs.String("chain", "", "with -chains, the chain to play copies of, N in its name")
	cores := fs.Int("cores", 1, "with -chains, how many cores Glicol plays them on (0: as a set is played here)")
	fs.Parse(args)
	if *chains || *chain != "" {
		if fs.NArg() != 0 {
			fmt.Fprint(os.Stderr, usage)
			return 2
		}
		secs, given := 4.0, false // each try is short: there are many
		fs.Visit(func(f *flag.Flag) { given = given || f.Name == "seconds" })
		if given {
			secs = *secsFlag
		}
		if !(secs >= 1 && secs <= 60) {
			fmt.Fprint(os.Stderr, usage)
			return 2
		}
		return benchChainCount(*chain, *cores, secs)
	}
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
	code = withJS(in, code)
	cache := paths.CacheDir()
	if *cold {
		dir, err := os.MkdirTemp("", "susynth-glicol-bench")
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
			return 1
		}
		defer os.RemoveAll(dir)
		cache = dir
	}
	fail := func(err error) int {
		var ge *glicolvm.Error
		if errors.As(err, &ge) && ge.Line > 0 {
			fmt.Fprintf(os.Stderr, "%s:%d: %s\n", in, ge.Line, ge.Text)
		} else {
			fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
		}
		return 1
	}
	bpm, ok := tempoOf(code)
	if !ok {
		bpm = live.DefaultBPM
	}

	t0 := time.Now()
	vm, err := glicolvm.New(context.Background(), glicolvm.Options{SampleRate: engine.SampleRate, BPM: bpm, Seed: 42, CacheDir: cache, Version: glicol.Version(code)})
	start := time.Since(t0)
	if err != nil {
		return fail(err)
	}
	defer vm.Close()
	t1 := time.Now()
	if err := live.AddSamples(vm.AddSample, code); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", in, strings.ReplaceAll(err.Error(), "\n", "\n"+in+": "))
		return 1
	}
	samples := time.Since(t1)

	t2 := time.Now()
	if err := vm.Update(code); err != nil {
		return fail(err)
	}
	run := time.Since(t2)

	frames := max(1, int(math.Round(*step*engine.SampleRate)))
	n := int(*secs / *step + 0.5)
	again := max(1, n/2) // halfway through, take the code again, as ^E does
	var steps []time.Duration
	var edit time.Duration
	first := -1.0 // seconds of sound before the first that is not silence
	slow := 0
	budget := time.Duration(*step * float64(time.Second))
	for i := 0; i < n; i++ {
		if i == again {
			t := time.Now()
			if err := vm.Update(code); err != nil {
				return fail(err)
			}
			edit = time.Since(t)
		}
		t := time.Now()
		_, bufs, err := vm.Chains(frames)
		d := time.Since(t)
		if err != nil {
			return fail(err)
		}
		steps = append(steps, d)
		if d > budget/2 {
			slow++
		}
		if first < 0 {
			for _, b := range bufs {
				if j := slices.IndexFunc(b, func(x float32) bool { return x != 0 }); j >= 0 {
					first = (float64(i*frames) + float64(j/2)) / engine.SampleRate
					break
				}
			}
		}
	}

	slices.Sort(steps)
	pct := func(p float64) time.Duration { return steps[min(len(steps)-1, int(p*float64(len(steps))))] }
	var total time.Duration
	for _, d := range steps {
		total += d
	}
	kind := "warm"
	if *cold {
		kind = "cold"
	}
	ms := func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) }
	fmt.Printf("set           %s (%.0fs, steps of %.0f ms)\n", in, *secs, *step*1000)
	fmt.Printf("start (%s)  %s\n", kind, ms(start))
	fmt.Printf("samples       %s\n", ms(samples))
	fmt.Printf("run           %s\n", ms(run))
	if first >= 0 {
		fmt.Printf("first sound   %.1f ms into the sound\n", first*1000)
	} else {
		fmt.Printf("first sound   none\n")
	}
	fmt.Printf("run again     %s (while playing, as ^E)\n", ms(edit))
	fmt.Printf("step          median %s, 99%% %s, worst %s (%d steps)\n", ms(pct(0.5)), ms(pct(0.99)), ms(steps[len(steps)-1]), len(steps))
	fmt.Printf("load          %.1f%% of real time; %d steps took over half their time\n", 100*total.Seconds() / *secs, slow)
	fmt.Printf("glicol memory %.1f MB\n", float64(vm.Memory())/(1<<20))
	return 0
}
