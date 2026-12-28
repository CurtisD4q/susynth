package main

import (
	"context"
	"flag"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// soak plays a set live for a while, as the editor would, and reports how
// safely: whether the sound kept up, how long Glicol took over each block,
// and whether running the code again while it plays disturbs it.
func soak(args []string) int {
	fs := flag.NewFlagSet("soak", flag.ExitOnError)
	secs := fs.Float64("seconds", 60, "how long to play")
	sinkName := fs.String("sink", "none", "the output to play through")
	low := fs.Bool("low", false, "render close to what is heard")
	buffer := fs.Duration("buffer", 0, "the lowlatency output's buffer")
	screen := fs.Bool("screen", true, "read the engine as the editor's screen does")
	edit := fs.Duration("edit", 0, "run the code again this often")
	fs.Parse(args)
	if fs.NArg() != 1 || *secs <= 0 || *secs > 24*3600 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	audio.SetLowLatencyBuffer(*buffer)
	e := engine.New()
	e.SetLowLatency(*low)
	e.SetLowLatencyBuffer(audio.LowLatencyBuffer())
	out := newPlayer(e, *sinkName)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	seq := live.NewIn(playing, e, paths.CacheDir())
	defer seq.Close()
	if !waitForEngine(seq) {
		return 1
	}
	seq.Start(ctx)
	if err := out.start(); err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	defer func() {
		if err := out.stop(5 * time.Second); err != nil {
			fmt.Fprintln(stderr, "susynth:", err)
		}
	}()

	if !runUntilItPlays(seq, in, code) {
		return 1
	}
	if *screen {
		// what the editor's pages ask of the engine every frame: they wait
		// for the same lock the render does
		go func() {
			t := time.NewTicker(time.Second / 60)
			defer t.Stop()
			for ctx.Err() == nil {
				<-t.C
				e.Snapshot()
				e.Mixer()
				e.Heard()
			}
		}()
	}
	if *edit > 0 {
		// a player's hands: the same code again, which Glicol must take in
		// without a gap
		go func() {
			t := time.NewTicker(*edit)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					seq.Run(code+"\n", 0)
					code += "\n"
				}
			}
		}()
	}
	// the first moments start Glicol's clock: let them pass
	time.Sleep(min(2*time.Second, time.Duration(*secs*float64(time.Second))/5))
	e.ResetStats()
	seq.TakeTiming()
	select {
	case err := <-out.failed:
		fmt.Fprintln(stderr, "susynth: the output stopped:", err)
		return 1
	case <-time.After(time.Duration(*secs * float64(time.Second))):
	}
	st, gt := e.Stats(), seq.TakeTiming()
	tracks := len(e.Snapshot().Tracks)
	errs := printNotes(in, seq.Notes())
	soakReport(in, out.sink.Name(), *secs, st, gt)
	fmt.Fprintf(stdout, "  tracks          %d\n", tracks)
	if errs > 0 || gt.Crashes > 0 || st.Underruns > 0 || tracks == 0 {
		return 1
	}
	return 0
}

// player plays the engine into an output and can switch it for a new one,
// as Alt+a does in the editor.
type player struct {
	e      *engine.Engine
	name   string
	sink   audio.Sink
	cancel context.CancelFunc
	done   chan struct{}
	failed chan error // the output stopped on its own
	open   func(name string) (audio.Sink, error)
}

func newPlayer(e *engine.Engine, name string) *player {
	return &player{e: e, name: name, failed: make(chan error, 1), open: audio.Open}
}

func (p *player) start() error {
	s, err := p.open(p.name)
	if err != nil {
		return err
	}
	p.sink = s
	if pl, ok := s.(audio.Pulling); ok { // as the editor sets the engine up
		p.e.SetPulledFrom(pl.Pulled)
	} else {
		p.e.SetPulledFrom(nil)
	}
	if h, ok := s.(audio.Heard); ok {
		p.e.SetHeardFrom(h.Heard, s.Latency())
	} else {
		p.e.SetHeardFrom(nil, 0)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	done := p.done
	go func() {
		defer close(done)
		if err := p.e.Run(ctx, s.Write, s.Latency()); err != nil && ctx.Err() == nil {
			select {
			case p.failed <- err:
			default:
			}
		}
	}()
	return nil
}

// stop stops the sound as the editor does: the output is closed, then the
// engine is waited for. An engine that has not stopped within limit has
// frozen.
func (p *player) stop(limit time.Duration) error {
	if p.cancel == nil {
		return nil
	}
	p.cancel()
	p.cancel = nil // asked once only, whatever happens: the output is closed
	p.sink.Close()
	select {
	case <-p.done:
	case <-time.After(limit):
		return fmt.Errorf("the sound did not stop within %s of being asked to: it froze", limit)
	}
	return nil
}

// runUntilItPlays runs a set, and runs it again when what it waited for is
// there: long sounds that are read, or another version of its engine. It
// says what is said of the set, and reports whether that is no mistake.
func runUntilItPlays(seq *live.Seq, in, code string) bool {
	seq.Run(code, 0)
	for until := time.Now().Add(2 * time.Minute); ; time.Sleep(20 * time.Millisecond) {
		notes := seq.Notes()
		if printNotes(in, notes) > 0 {
			return false
		}
		has := func(kind string) bool {
			return slices.ContainsFunc(notes, func(n live.Note) bool { return n.Kind == kind })
		}
		if has("ran") || has("ask") || time.Now().After(until) {
			return true
		}
		if has("again") {
			seq.Run(code, 0)
		}
	}
}

func soakReport(in, sinkName string, secs float64, st engine.Stats, gt live.Timing) {
	ms := func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) }
	fmt.Fprintf(stdout, "played %s for %.0f s through %s: %d blocks of %s\n",
		in, secs, sinkName, st.Blocks, ms(st.Budget))
	// the sound made against the time that passed: under all of it, the
	// engine fell behind (too slow), or the output stopped taking sound
	made := float64(st.Blocks) * st.Budget.Seconds() / secs
	fmt.Fprintf(stdout, "  kept up         %.0f%% of the time was filled with sound\n", 100*min(made, 1))
	fmt.Fprintf(stdout, "  load            %.0f%% of one processor core\n", 100*st.Load)
	switch {
	case !st.DeviceClock:
		fmt.Fprintln(stdout, "  clock           the computer's")
	case st.DriftKnown:
		fmt.Fprintf(stdout, "  clock           the sound device's: it runs %+.0f parts in a million against the computer's\n", st.Drift)
	default:
		fmt.Fprintln(stdout, "  clock           the sound device's")
	}
	if st.Threads > 1 {
		fmt.Fprintf(stdout, "  threads         %d: the render's work shared over the processor cores\n", st.Threads)
	} else {
		fmt.Fprintf(stdout, "  threads         1 (%d processor cores: too few to share a live render)\n", runtime.NumCPU())
	}
	if st.Realtime {
		fmt.Fprintln(stdout, "  priority        real-time: the render runs ahead of ordinary programs")
	} else {
		fmt.Fprintf(stdout, "  priority        ordinary (%s)\n", st.RealtimeWhy)
	}
	fmt.Fprintf(stdout, "  render time     half under %s · 99%% under %s · 99.9%% under %s · longest %s (%.0f%% of a block)\n",
		ms(st.Render50), ms(st.Render99), ms(st.Render999), ms(st.RenderMax), 100*float64(st.RenderMax)/float64(max(st.Budget, 1)))
	fmt.Fprintf(stdout, "  stalled         longest %s off the processor in the middle of a block\n", ms(st.StallMax))
	fmt.Fprintf(stdout, "  over a block    %d renders took longer than the sound they made\n", st.OverBudget)
	fmt.Fprintf(stdout, "  dropouts        %d%s (the output caught up with the render)\n", st.Underruns, dropsBy(st))
	fmt.Fprintf(stdout, "  waits           longest for the engine's lock %s · latest wake-up %s\n", ms(st.LockWaitMax), ms(st.WakeLateMax))
	fmt.Fprintf(stdout, "  memory          %.1f allocations a block · %d collections, longest pause %s\n", st.AllocsPerBlock, st.GCs, ms(st.GCPauseMax))
	fmt.Fprintf(stdout, "  %-16s%d blocks, longest %s · longest taking new code in %s · failed %d times\n", inWords("{Lang}"), gt.Blocks, ms(gt.BlockMax), ms(gt.TakeMax), gt.Crashes)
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
