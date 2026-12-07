package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/susynth/susynth/internal/audio"
	"github.com/susynth/susynth/internal/engine"
	"github.com/susynth/susynth/internal/live"
	"github.com/susynth/susynth/internal/paths"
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
	fs.Parse(args)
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
	sink, err := audio.Open(*sinkName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth:", err)
		return 1
	}
	defer sink.Close()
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
	if p, ok := sink.(audio.Pulling); ok { // as the editor sets the engine up
		e.SetPulledFrom(p.Pulled)
	}
	if h, ok := sink.(audio.Heard); ok {
		e.SetHeardFrom(h.Heard, sink.Latency())
	}
	plugs, closePlugins := openPluginSession(vm, e, nil, paths.Expand(in), false, *answers == "text")
	defer closePlugins()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	seq := live.New(vm, e)
	seq.Start(ctx)
	runErr := make(chan error, 1)
	go func() { runErr <- e.Run(ctx, sink.Write, sink.Latency()) }()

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
	if *prof != "" {
		f, err := os.Create(*prof)
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth:", err)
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
	select {
	case err := <-runErr:
		fmt.Fprintln(os.Stderr, "susynth: the output stopped:", err)
		return 1
	case <-time.After(time.Duration(*secs * float64(time.Second))):
	}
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
	errs := printNotes(in, seq.Notes())

	ms := func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) }
	if *brief {
		rt := "rt"
		if !st.Realtime {
			rt = "--"
		}
		fmt.Printf("%s x%d  load %3.0f%%  p99 %s  longest %s  setup %s  stalled %s  over %d  dropouts %d%s  lock %s  wake %s  late %d  allocs %.1f  gc %s  plug-late %d  heard-in %s\n",
			rt, st.Threads, 100*st.Load, ms(st.Render99), ms(st.RenderMax), ms(st.SetupMax), ms(st.StallMax), st.OverBudget, st.Underruns, dropsBy(st), ms(st.LockWaitMax), ms(st.WakeLateMax),
			st.LateHits, st.AllocsPerBlock, ms(st.GCPauseMax), plugLate, ms(heardIn))
	} else {
		soakReport(in, sink.Name(), *secs, st, plugBlocks, plugLate)
	}
	made := float64(st.Blocks) * st.Budget.Seconds() / *secs
	switch {
	case st.Blocks == 0:
		fmt.Fprintf(os.Stderr, "susynth: no sound was made: the %s output took none\n", sink.Name())
		return 1
	case made < 0.98:
		fmt.Fprintln(os.Stderr, "susynth: the engine fell behind: it made less sound than the time that passed")
		return 1
	case errs > 0 || st.Underruns > 0 || st.LateHits > 0 || plugLate > 0:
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
