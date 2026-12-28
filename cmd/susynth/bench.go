package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// startEngine is one engine of the sets' language by itself, with nothing
// of the sequencer or the mixer around it, at a tempo: the engine that
// plays code, from the module when the language is the added module's.
func startEngine(code string, bpm float64, cache string) (lang.Player, error) {
	run := playing
	p, err := run.Engine().Start(lang.Options{Version: run.VersionOf(code), SampleRate: engine.SampleRate, CacheDir: cache})
	if err != nil {
		return nil, err
	}
	if err := p.SetTempo(bpm); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

// sayRefused says why an engine did not take in's code, on its line when
// that is known.
func sayRefused(in, code string, err error) {
	line, text, ok := playing.Explain(code, err)
	switch {
	case ok && line > 0:
		fmt.Fprintf(stderr, "%s:%d: %s\n", in, line, text)
	case ok:
		fmt.Fprintf(stderr, "%s: %s\n", in, text)
	default:
		fmt.Fprintln(stderr, "susynth:", err)
	}
}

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
			fmt.Fprint(stderr, usage)
			return 2
		}
		secs, given := 4.0, false // each try is short: there are many
		fs.Visit(func(f *flag.Flag) { given = given || f.Name == "seconds" })
		if given {
			secs = *secsFlag
		}
		if !(secs >= 1 && secs <= 60) {
			fmt.Fprint(stderr, usage)
			return 2
		}
		return benchChainCount(*chain, *cores, secs)
	}
	// written so that NaN fails them too
	if fs.NArg() != 1 || !(*secs > 1 && *secs <= 3600) || !(*step > 0 && *step <= 1) {
		fmt.Fprint(stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	if err := soundless("time (susynth soak says how a set keeps up as it plays)"); err != nil {
		fmt.Fprintln(stderr, "susynth bench:", err)
		return 1
	}
	code = withJS(in, code)
	cache := paths.CacheDir()
	if *cold {
		dir, err := os.MkdirTemp("", "susynth-bench")
		if err != nil {
			fmt.Fprintln(stderr, "susynth:", err)
			return 1
		}
		defer os.RemoveAll(dir)
		cache = dir
	}
	fail := func(err error) int {
		sayRefused(in, code, err)
		return 1
	}
	bpm, ok := tempoOf(code)
	if !ok {
		bpm = live.DefaultBPM
	}

	t0 := time.Now()
	vm, err := startEngine(code, bpm, cache)
	start := time.Since(t0)
	if err != nil {
		return fail(err)
	}
	defer vm.Close()
	t1 := time.Now()
	absent, err := live.AddSamples(playing, vm.AddSample, code)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s\n", in, strings.ReplaceAll(err.Error(), "\n", "\n"+in+": "))
		return 1
	}
	for _, a := range absent {
		fmt.Fprintf(stderr, "warning: %s: %s\n", in, a)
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
		block, err := vm.Render(frames)
		d := time.Since(t)
		if err != nil {
			return fail(err)
		}
		steps = append(steps, d)
		if d > budget/2 {
			slow++
		}
		if first < 0 {
			for _, b := range block.Sound {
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
	fmt.Fprintf(stdout, "set           %s (%.0fs, steps of %.0f ms)\n", in, *secs, *step*1000)
	fmt.Fprintf(stdout, "start (%s)  %s\n", kind, ms(start))
	fmt.Fprintf(stdout, "samples       %s\n", ms(samples))
	fmt.Fprintf(stdout, "run           %s\n", ms(run))
	if first >= 0 {
		fmt.Fprintf(stdout, "first sound   %.1f ms into the sound\n", first*1000)
	} else {
		fmt.Fprintf(stdout, "first sound   none\n")
	}
	fmt.Fprintf(stdout, "run again     %s (while playing, as ^E)\n", ms(edit))
	fmt.Fprintf(stdout, "step          median %s, 99%% %s, worst %s (%d steps)\n", ms(pct(0.5)), ms(pct(0.99)), ms(steps[len(steps)-1]), len(steps))
	fmt.Fprintf(stdout, "load          %.1f%% of real time; %d steps took over half their time\n", 100*total.Seconds() / *secs, slow)
	if w, ok := vm.(runner.Weigher); ok {
		fmt.Fprintf(stdout, "glicol memory %.1f MB\n", float64(w.Memory())/(1<<20))
	}
	return 0
}
