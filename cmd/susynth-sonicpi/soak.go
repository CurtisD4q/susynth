package main

import (
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/audio"
	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/live"
	"github.com/susynth/susynth-sonicpi/internal/paths"
)

// soak plays a set live, as the editor does (Ruby kept ahead of the sound,
// the engine rendering against the clock, plug-ins not waited for), and
// reports what the engine measured: whether the sound was ever at risk.
// It fails when sound was lost.
func soak(args []string) int {
	fs := flag.NewFlagSet("soak", flag.ExitOnError)
	secs := fs.Float64("seconds", 60, "seconds to play")
	sinkName := fs.String("sink", "none", "audio output")
	low := fs.Bool("low", false, "render close to what is heard")
	buffer := fs.Duration("buffer", 0, "the lowlatency output's buffer, and the engine's with -low (0: the default)")
	aheadBy := fs.Duration("ahead", 0, "with -low, how far ahead the engine renders, whatever the buffer (0: the buffer's)")
	screen := fs.Bool("screen", true, "read the engine as the editor's screen does, 60 times a second")
	clock := fs.String("clock", "device", "device: keep time by what the sound device takes, where the output can say; computer: by the computer's clock")
	answers := fs.String("answers", "wake", "wake: plug-ins answer a block by waking the render directly; text: with a line of text")
	share := fs.String("share", "auto", "auto: share the render's work over the cores with 4 or more; on; off")
	brief := fs.Bool("brief", false, "report on one line")
	prof := fs.String("cpuprofile", "", "write a CPU profile of the measured time to this file")
	var o churnOpts
	fs.DurationVar(&o.edit, "edit", 0, "run the code again this often, as ^E does; now and then stop a loop and bring it back, or mix the set in beside itself and fade the old one")
	fs.DurationVar(&o.mix, "mix", 0, "move the mixer this often: levels, mutes, solos, filters, the master")
	fs.DurationVar(&o.plugs, "plugs", 0, "turn a plug-in control this often; one in ten loads a preset")
	fs.DurationVar(&o.crash, "crash", 0, "stop a plug-in's helper program this often, as a crash does, and check it comes back")
	fs.DurationVar(&o.swap, "switch", 0, "close the sound output and open it again this often, as Alt+a does")
	fs.BoolVar(&o.record, "record", false, "record the whole time, as ^R does, and check the recording's length")
	fs.DurationVar(&o.every, "every", 0, "print a line of figures this often")
	all := fs.Bool("thorough", false, "all of -edit -mix -plugs -crash -switch -record, at a player's pace; a flag given as well wins")
	fs.Parse(args)
	if *all {
		given := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
		for name, set := range map[string]func(){
			"edit": func() { o.edit = thorough.edit }, "mix": func() { o.mix = thorough.mix },
			"plugs": func() { o.plugs = thorough.plugs }, "crash": func() { o.crash = thorough.crash },
			"switch": func() { o.swap = thorough.swap }, "record": func() { o.record = thorough.record },
		} {
			if !given[name] {
				set()
			}
		}
	}
	if fs.NArg() != 1 || *secs <= 0 || *secs > 24*3600 {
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
	audio.SetLowLatencyBuffer(*buffer)
	e := engine.New()
	e.SetLowLatency(*low)
	e.SetLowLatencyBuffer(audio.LowLatencyBuffer())
	e.SetLowLatencyAhead(*aheadBy)
	e.KeepComputerClock(*clock == "computer")
	switch *share {
	case "on":
		e.ShareWork(engine.ShareAlways)
	case "off":
		e.ShareWork(engine.ShareNever)
	}
	out := newPlayer(e, *sinkName)
	plugs, closePlugins := openPluginSession(vm, e, nil, paths.Expand(in), false, *answers == "text")
	defer closePlugins()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	seq := live.New(vm, e)
	seq.Start(ctx)
	if err := out.start(); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	defer func() {
		if err := out.stop(5 * time.Second); err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		}
	}()
	sinkLabel := out.sink.Name()

	seq.Run(code, 0)
	if *screen {
		// what the editor's pages ask of the engine every frame: they wait
		// for the same lock the render does
		go func() {
			t := time.NewTicker(time.Second / 60)
			defer t.Stop()
			for ctx.Err() == nil {
				<-t.C
				e.Snapshot()
				e.Roll(8, 2)
				e.Mixer()
				e.LitLines(0.1)
				e.Heard()
			}
		}()
	}
	// the first seconds load samples and start plug-ins: let them pass
	settle := min(5*time.Second, time.Duration(*secs*float64(time.Second))/5)
	time.Sleep(settle)
	// a real plug-in can take longer than that to load (a synth reading its
	// presets): the measuring starts once every one is playing, or 30 s on
	if plugs != nil {
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			loading := false
			for _, v := range plugs.Plugs() {
				loading = loading || v.State == "loading" || v.State == "restarting"
			}
			if !loading {
				break
			}
		}
	}
	if *prof != "" {
		f, err := os.Create(*prof)
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
			return 1
		}
		defer f.Close()
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	e.ResetStats()
	// how late what is rendered is heard, on average over the run
	var heardSum time.Duration
	var heardN int
	heardCtx, heardStop := context.WithCancel(ctx)
	defer heardStop()
	heardDone := make(chan struct{})
	go func() {
		defer close(heardDone)
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-heardCtx.Done():
				return
			case <-t.C:
				heardSum += e.HeardIn()
				heardN++
			}
		}
	}()
	var plugBlocks0, plugLate0 int64
	if plugs != nil {
		plugBlocks0, plugLate0 = plugs.Stats()
	}
	measured := time.Duration(*secs * float64(time.Second))
	ch := &churn{o: o, e: e, seq: seq, plugs: plugs, code: code, p: out, rng: rand.New(rand.NewSource(time.Now().UnixNano()))}
	churnCtx, churnStop := context.WithCancel(ctx)
	defer churnStop()
	ch.run(churnCtx)
	var tick <-chan time.Time
	if o.every > 0 {
		t := time.NewTicker(o.every)
		defer t.Stop()
		tick = t.C
	}
	t0, end := time.Now(), time.After(measured)
	prevSt, prevT, prevGaps := e.Stats(), ch.trouble(), time.Duration(0)
wait:
	for {
		select {
		case err := <-out.failed:
			fmt.Fprintln(os.Stderr, "susynth-sonicpi: the output stopped:", err)
			return 1
		case <-tick:
			st, t := e.Stats(), ch.trouble()
			ch.mu.Lock()
			gaps := ch.gaps
			ch.mu.Unlock()
			fmt.Println(ch.line(time.Since(t0), st, prevSt, t, prevT, gaps-prevGaps))
			prevSt, prevT, prevGaps = st, t, gaps
		case <-end:
			break wait
		}
	}
	churnStop()
	ch.finish()
	st := e.Stats()
	heardStop()
	<-heardDone
	heardIn := heardSum / time.Duration(max(heardN, 1))
	var plugBlocks, plugLate int64
	if plugs != nil {
		b, l := plugs.Stats()
		plugBlocks, plugLate = b-plugBlocks0, l-plugLate0
	}
	cancel()
	seq.Wait()
	errs := printNotes(in, onceEach(seq.Notes()))
	// what was expected (just after a switch or a crash) is not held against the sound
	ch.mu.Lock()
	ex, gaps := ch.excused.plus(ch.machines), ch.gaps
	ch.mu.Unlock()
	underruns, lateHits := st.Underruns-ex.dropouts, st.LateHits-ex.late
	plugLate -= ex.plugLate
	playedFor := *secs - gaps.Seconds()

	ms := func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) }
	if *brief {
		rt := "rt"
		if !st.Realtime {
			rt = "--"
		}
		fmt.Printf("%s x%d  load %3.0f%%  p99 %s  longest %s  setup %s  stalled %s  over %d  dropouts %d%s  lock %s  wake %s  late %d  allocs %.1f  gc %s  plug-late %d  heard-in %s\n",
			rt, st.Threads, 100*st.Load, ms(st.Render99), ms(st.RenderMax), ms(st.SetupMax), ms(st.StallMax), st.OverBudget, st.Underruns, dropsBy(st), ms(st.LockWaitMax), ms(st.WakeLateMax),
			st.LateHits, st.AllocsPerBlock, ms(st.GCPauseMax), plugLate, ms(heardIn))
		if o.any() {
			fmt.Println(ch.brief())
		}
	} else {
		soakReport(in, sinkLabel, playedFor, st, plugBlocks, plugLate)
		if o.any() {
			ch.report()
		}
	}
	failures := ch.failures(measured)
	for _, f := range failures {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", f)
	}
	made := float64(st.Blocks) * st.Budget.Seconds() / playedFor
	switch {
	case st.Blocks == 0:
		fmt.Fprintf(os.Stderr, "susynth-sonicpi: no sound was made: the %s output took none\n", sinkLabel)
		return 1
	case made < 0.98:
		fmt.Fprintln(os.Stderr, "susynth-sonicpi: the engine fell behind: it made less sound than the time that passed")
		return 1
	case errs > 0 || underruns > 0 || lateHits > 0 || plugLate > 0 || len(failures) > 0:
		return 1
	}
	return 0
}

func soakReport(in, sinkName string, secs float64, st engine.Stats, plugBlocks, plugLate int64) {
	ms := func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) }
	fmt.Printf("played %s for %.0f s through %s: %d blocks of %s, up to %d voices\n",
		in, secs, sinkName, st.Blocks, ms(st.Budget), st.VoicesPeak)
	// the sound made against the time that passed: under all of it, the
	// engine fell behind (too slow), or the output stopped taking sound
	made := float64(st.Blocks) * st.Budget.Seconds() / secs
	fmt.Printf("  kept up         %.0f%% of the time was filled with sound\n", 100*min(made, 1))
	fmt.Printf("  load            %.0f%% of one processor core\n", 100*st.Load)
	switch {
	case !st.DeviceClock:
		fmt.Println("  clock           the computer's")
	case st.DriftKnown:
		fmt.Printf("  clock           the sound device's: it runs %+.0f parts in a million against the computer's\n", st.Drift)
	default:
		fmt.Println("  clock           the sound device's")
	}
	if st.Threads > 1 {
		fmt.Printf("  threads         %d: the render's work shared over the processor cores\n", st.Threads)
	} else {
		fmt.Printf("  threads         1 (%d processor cores: too few to share a live render)\n", runtime.NumCPU())
	}
	if st.Realtime {
		fmt.Println("  priority        real-time: the render runs ahead of ordinary programs")
	} else {
		fmt.Printf("  priority        ordinary (%s)\n", st.RealtimeWhy)
	}
	fmt.Printf("  render time     half under %s · 99%% under %s · 99.9%% under %s · longest %s (%.0f%% of a block)\n",
		ms(st.Render50), ms(st.Render99), ms(st.Render999), ms(st.RenderMax), 100*float64(st.RenderMax)/float64(max(st.Budget, 1)))
	fmt.Printf("  stalled         longest %s off the processor in the middle of a block\n", ms(st.StallMax))
	fmt.Printf("  setup           longest %s starting notes and effects inside a block\n", ms(st.SetupMax))
	fmt.Printf("  over a block    %d renders took longer than the sound they made\n", st.OverBudget)
	fmt.Printf("  dropouts        %d%s (the output caught up with the render)\n", st.Underruns, dropsBy(st))
	fmt.Printf("  waits           longest for the engine's lock %s · latest wake-up %s\n", ms(st.LockWaitMax), ms(st.WakeLateMax))
	fmt.Printf("  events          %d started, %d late (worst %s) · least time in hand %s\n", st.Hits, st.LateHits, ms(st.LateWorst), ms(st.MarginMin))
	fmt.Printf("  memory          %.1f allocations a block · %d collections, longest pause %s\n", st.AllocsPerBlock, st.GCs, ms(st.GCPauseMax))
	if plugBlocks > 0 {
		fmt.Printf("  plug-ins        %d blocks, %d late\n", plugBlocks, plugLate)
	}
}

// dropsBy is the dropouts by cause, " (busy 2, output 1)", or nothing.
func dropsBy(st engine.Stats) string {
	var parts []string
	for c, n := range st.DropsBy {
		if n > 0 && c > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", engine.DropCause(c).Short(), n))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// onceEach is the notes with each said once: running the code again says
// the same things again (a warning about an instrument not installed, on
// every run), and a soak that runs it a hundred times would repeat them a
// hundred times. A note said more than once says how often.
func onceEach(ns []live.Note) []live.Note {
	type said struct {
		kind, text string
		line       int
		warn       bool
	}
	count := map[said]int{}
	var out []live.Note
	for _, n := range ns {
		k := said{n.Kind, n.Text, n.Line, n.Warn}
		if count[k]++; count[k] == 1 {
			out = append(out, n)
		}
	}
	for i, n := range out {
		if c := count[said{n.Kind, n.Text, n.Line, n.Warn}]; c > 1 {
			out[i].Text += fmt.Sprintf(" (%d times)", c)
		}
	}
	return out
}
