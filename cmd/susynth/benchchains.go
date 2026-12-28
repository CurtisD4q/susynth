package main

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// bench -chains says how many chains Glicol can play at once on this
// computer: copies of one chain are played together, more each time, until
// its blocks take too long to make. It is the figure that work on playing
// more chains is measured by.

// benchChain is a chain to play copies of: N in it is the copy's number.
type benchChain struct{ name, code string }

// benchChains are the chains copies are played of unless -chain gives one:
// a plain voice, and one with Glicol's reverb on it, which costs far more.
var benchChains = []benchChain{
	{"synth", "cN: seq 60 _ 67 _ 72 _ 67 _ >> sawsynth 0.01 0.2 >> lpf 1200.0 1.0 >> mul 0.01"},
	{"synth and plate", "cN: seq 60 _ 67 _ 72 _ 67 _ >> sawsynth 0.01 0.2 >> lpf 1200.0 1.0 >> plate 0.1 >> mul 0.01"},
}

// chainsLimit is the share of a block's time Glicol may take, at its 99th
// slowest block in a hundred, and still be counted as playing: the mixer,
// the effects and the rest of the computer need the other half.
const chainsLimit = 0.5

// chainsMax is the most copies tried.
const chainsMax = 4096

// copies is n copies of a chain, each with a name of its own.
func copies(chain string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(strings.ReplaceAll(chain, "N", fmt.Sprint(i)))
		b.WriteByte('\n')
	}
	return b.String()
}

// chainsLoad plays n copies of chain for secs and gives how long its
// 99th-slowest block in a hundred took, as a share of the block's time.
// The copies are shared among cores engines as a set's chains are when it
// plays (Runner.Split).
func chainsLoad(cache, chain string, n, cores int, secs float64) (float64, error) {
	code := copies(chain, n)
	run := chosen.Runner()
	vm, err := runner.Start(run.Engine(), lang.Options{SampleRate: engine.SampleRate, CacheDir: cache}, cores)
	if err != nil {
		return 0, err
	}
	defer vm.Close()
	parts, _ := run.Split(code, cores, nil)
	add := func(part string, _ map[string]bool, add runner.AddSample) error {
		absent, err := live.AddSamples(run, add, part)
		if err == nil && len(absent) > 0 { // what silence costs is not what was asked
			err = errors.New(strings.Join(absent, "\n"))
		}
		return err
	}
	if err := vm.UpdateParts(parts, add); err != nil {
		return 0, err
	}
	const frames = engine.SampleRate / 100 // the engine's block
	budget := time.Second / 100
	var steps []time.Duration
	for i := 0; i < int(secs*100); i++ {
		t := time.Now()
		if _, err := vm.Render(frames); err != nil {
			return 0, err
		}
		if i >= 20 { // past the start, where the code is taken in
			steps = append(steps, time.Since(t))
		}
	}
	slices.Sort(steps)
	return float64(steps[len(steps)*99/100]) / float64(budget), nil
}

// mostChains is the most copies of chain whose load is within chainsLimit,
// and the load at that many: found by doubling, then halving the gap.
func mostChains(cache, chain string, cores int, secs float64) (int, float64, error) {
	lo, loLoad, hi := 0, 0.0, 0
	for n := 1; n <= chainsMax; n *= 2 {
		load, err := chainsLoad(cache, chain, n, cores, secs)
		if err != nil {
			return 0, 0, err
		}
		if load > chainsLimit {
			hi = n
			break
		}
		lo, loLoad = n, load
	}
	if hi == 0 {
		return lo, loLoad, nil
	}
	for hi-lo > max(1, lo/32) { // to within about 3%
		mid := (lo + hi) / 2
		load, err := chainsLoad(cache, chain, mid, cores, secs)
		if err != nil {
			return 0, 0, err
		}
		if load > chainsLimit {
			hi = mid
		} else {
			lo, loLoad = mid, load
		}
	}
	return lo, loLoad, nil
}

func benchChainCount(chain string, cores int, secs float64) int {
	cores = live.Engines(cores)
	loadSamples()
	chains := benchChains
	if chain != "" {
		if !strings.Contains(chain, "N") || !strings.Contains(chain, ":") {
			fmt.Fprintln(stderr, `susynth: -chain is one chain with N in its name, for each copy's number: -chain 'cN: sin 220 >> mul 0.01'`)
			return 2
		}
		chains = []benchChain{{"-chain", chain}}
	}
	on := "one core"
	if cores > 1 {
		on = fmt.Sprintf("%d cores (this computer has %d)", cores, runtime.NumCPU())
	}
	fmt.Fprintf(stdout, inWords("{parts} at once, {Lang} alone on %s: its slowest blocks within %.0f%% of their time\n"), on, chainsLimit*100)
	for _, c := range chains {
		n, load, err := mostChains(paths.CacheDir(), c.code, cores, secs)
		if err != nil {
			fmt.Fprintln(stderr, "susynth:", err)
			return 1
		}
		more := ""
		if n >= chainsMax {
			more = " or more"
		}
		fmt.Fprintf(stdout, "%-16s %d%s (%.0f%% of a block's time at that many)\n", c.name, n, more, load*100)
		fmt.Fprintf(stdout, "%-16s %s\n", "", strings.ReplaceAll(c.code, "N", "1"))
	}
	return 0
}
