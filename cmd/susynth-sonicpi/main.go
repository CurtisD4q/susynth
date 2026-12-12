// susynth-sonicpi is a terminal instrument for live-coding music.
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/selfinstall"
	"github.com/susynth/susynth-sonicpi/internal/audio"
	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/instruments"
	"github.com/susynth/susynth-sonicpi/internal/link"
	"github.com/susynth/susynth-sonicpi/internal/live"
	"github.com/susynth/susynth-sonicpi/internal/midi"
	"github.com/susynth/susynth-sonicpi/internal/packs"
	"github.com/susynth/susynth-sonicpi/internal/paths"
	"github.com/susynth/susynth-sonicpi/internal/plughost"
	"github.com/susynth/susynth-sonicpi/internal/plugin"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

const usage = `susynth-sonicpi — live-code music in your terminal, in Sonic Pi's language

usage:
  susynth-sonicpi [flags] [set.rb]         open the live editor
  susynth-sonicpi render [flags] set.rb    render a set to a WAV file, no sound device needed
  susynth-sonicpi check set.rb             report syntax and runtime errors
  susynth-sonicpi soak [flags] set.rb      play a set live for a while and report how safely:
                                   render time against the time it had, dropouts, late notes
  susynth-sonicpi midi [flags] set.rb      export a set as a Standard MIDI File
  susynth-sonicpi events [flags] set.rb    print every message Ruby sends while a set runs,
                                   with no sound (for checking that Ruby's output is unchanged)
  susynth-sonicpi bench [-cold] set.rb     time Ruby's side of a set, with no sound: starting,
                                   the run, the first note, running it again, each step
  susynth-sonicpi samples                  list the sample banks found in the samples folder
  susynth-sonicpi samples packs            list free sample libraries that can be downloaded
  susynth-sonicpi samples install NAME     download one into the samples folder (tr808, vcsl, vsco)
  susynth-sonicpi devices                  list detected audio outputs and MIDI devices
  susynth-sonicpi link [-bpm n]            watch the Link session on the network: peers, tempo, beat
  susynth-sonicpi plugins [name]           list the CLAP and VST3 plug-ins found, or one's controls
  susynth-sonicpi instruments              list free SFZ instruments that can be downloaded
  susynth-sonicpi instruments install NAME download one (piano, rhodes, bass, bowed-bass, drums, or all)
  susynth-sonicpi instruments remove NAME  delete one
  susynth-sonicpi install [--system]       put susynth-sonicpi on your PATH (~/.local/bin, or /usr/local)
  susynth-sonicpi uninstall                take it off again; your sets and samples are kept
  susynth-sonicpi warm                     compile Ruby now, so the first launch starts quickly
                                   (install does this for you)
  susynth-sonicpi view PAGE [-to PID]      show one page of a running susynth-sonicpi in this
                                   window (tracks, roll, mixer, log, or
                                   plugin:NAME for a plug-in's controls): put it
                                   on another monitor. Alt+v opens one for you.
  susynth-sonicpi version                  print which release this is

flags (editor):
  -sink auto|native|pipewire|pulseaudio|alsa|none
  -theme default|large|contrast
  -no-recovery  keep no copy of unsaved code to offer back after a crash

flags (soak):
  -seconds N   how long to play (default 60)
  -sink NAME   the output to play through (default none: silent, same timing)
  -low         render close to what is heard, as the lowlatency output does
  -buffer D    the lowlatency output's buffer, e.g. 20ms (default 40ms; Settings › Low-latency buffer)
  -screen=false  do not read the engine as the editor's screen does
  -share on|off  share the render over the processor cores, or not (auto: with 4 or more cores)
  -answers text  plug-ins answer each block with a line of text, not the direct wake-up (to compare)
  -clock computer  keep time by the computer's clock, not the sound device's (to compare)
  -thorough    do what a player does while it plays, all of the below, and check the sound holds
  -edit D      run the code again this often (8s); now and then stop a loop, or mix the set in and fade the old
  -mix D       move the Mixer this often (250ms)
  -plugs D     turn a plug-in control this often (400ms); one in ten loads a preset
  -crash D     stop a plug-in's helper this often (20s) and check it comes back
  -switch D    close the sound output and open it again this often (30s), as Alt+a does
  -record      record the whole time and check the recording's length
  -every D     print a line of figures this often

flags (render, midi):
  -o FILE      output file (default: set name + .wav / .mid)
  -seconds N   how long to render or export (default 30)
  -stems       render: also write one WAV per live_loop or thread
               (set-name.TRACK.wav), lined up with the full mix

flags (events):
  -o FILE      output file (default: standard output)
  -seconds N   how long to run the set (default 16)
  -step S      seconds between advances (default 0.01, as a render)
  -gc          keep the gc lines (Ruby's collection counts)

flags (bench):
  -seconds N   how long to run the set (default 16; more than 1)
  -step S      seconds between advances (default 0.01, as a render)
  -cold        start with no compiled Ruby on disk, as a first run does

Code runs in real Ruby (4.0) inside a sandbox. The first run compiles Ruby,
which takes a while (susynth-sonicpi install does it for you); later runs start in
about half a second.
`

func main() {
	// `susynth-sonicpi install` puts this program on the PATH; `susynth-sonicpi uninstall`
	// takes it off again.
	if ok, code := selfinstall.Handle(selfinstall.Program{Name: "susynth-sonicpi", Helpers: []string{"susynth-sonicpi-plughost"}, Man: manPage}, os.Args[1:], os.Stdout, os.Stderr); ok {
		if code == 0 {
			warmAfterInstall(os.Args[1:])
		}
		os.Exit(code)
	}
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "plugins":
			os.Exit(listPlugins(args[1:]))
		case "instruments":
			os.Exit(instrumentsCmd(args[1:]))
		case "link":
			os.Exit(linkWatch(args[1:]))
		case "render":
			os.Exit(render(args[1:]))
		case "soak":
			os.Exit(soak(os.Args[2:]))
		case "check":
			os.Exit(check(args[1:]))
		case "midi":
			os.Exit(exportMIDI(args[1:]))
		case "events":
			os.Exit(events(args[1:]))
		case "bench":
			os.Exit(bench(args[1:]))
		case "warm":
			os.Exit(warm(args[1:]))
		case "samples":
			if len(args) > 1 {
				os.Exit(samplePacks(args[1:]))
			}
			loadSamples()
			banks := synth.Banks()
			fmt.Printf("built in: %d Sonic Pi samples (sample :loop_amen …)\n", len(synth.BuiltinSamples()))
			fmt.Printf("samples folder: %s\n", paths.SamplesDir())
			if len(banks) == 0 {
				fmt.Println("no banks found (make a sub-folder per bank and put .wav files in it)")
			}
			for _, b := range banks {
				fmt.Printf("  %-16s %d file(s), %.1fs\n", b.Name, len(b.Samples), b.Seconds())
			}
			return
		case "devices":
			fmt.Println("audio outputs:", audio.Available())
			fmt.Println("midi devices: ", midi.Devices())
			return
		case "view":
			os.Exit(view(args[1:]))
		case "version", "-version", "--version":
			fmt.Println("susynth-sonicpi", version())
			return
		case "help", "-h", "--help":
			fmt.Print(usage)
			return
		}
	}
	fs := flag.NewFlagSet("susynth-sonicpi", flag.ExitOnError)
	sink := fs.String("sink", "", "audio output")
	theme := fs.String("theme", "", "colour theme")
	noRec := fs.Bool("no-recovery", false, "keep no copy of unsaved code to offer back after a crash")
	fs.Usage = func() { fmt.Print(usage) }
	fs.Parse(args)
	if err := runEditor(fs.Arg(0), *sink, *theme, *noRec); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		os.Exit(1)
	}
}

// loadSamples makes user sample names valid before any set is parsed.
func loadSamples() {
	if _, _, err := synth.LoadSamples(paths.SamplesDir()); err != nil {
		fmt.Fprintln(os.Stderr, "samples:", err)
	}
}

// startRuby boots the sandbox and waits for it, telling the person the
// first start takes a while.
func startRuby() (*rubyvm.VM, bool) {
	vm := rubyvm.Start(paths.CacheDir())
	vm.SetTables(synth.SynthNames(), synth.SampleTable())
	select {
	case <-vm.Ready():
	case <-time.After(2 * time.Second):
		fmt.Fprintln(os.Stderr, "starting Ruby (the first run compiles it, which takes a while)…")
		<-vm.Ready()
	}
	if err := vm.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return nil, false
	}
	return vm, true
}

func readSet(path string) (string, bool) {
	loadSamples()
	b, err := os.ReadFile(paths.Expand(path))
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return "", false
	}
	return string(b), true
}

func printNotes(path string, ns []live.Note) (errs int) {
	for _, n := range ns {
		switch n.Kind {
		case "err":
			errs++
			if n.Line > 0 {
				fmt.Fprintf(os.Stderr, "%s:%d: %s\n", path, n.Line, n.Text)
			} else {
				fmt.Fprintf(os.Stderr, "%s: %s\n", path, n.Text)
			}
		case "log":
			if n.Warn { // the render scripts count these: what susynth-sonicpi could not play
				fmt.Fprintln(os.Stderr, "warning: "+n.Text)
			} else {
				fmt.Fprintln(os.Stderr, n.Text)
			}
		}
	}
	return
}

func check(args []string) int {
	if len(args) != 1 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	code, ok := readSet(args[0])
	if !ok {
		return 1
	}
	vm, ok := startRuby()
	if !ok {
		return 1
	}
	if printNotes(args[0], live.New(vm, engine.New()).Check(code)) > 0 {
		return 1
	}
	// run it silently for a few bars to catch mistakes that only show up running
	hits, _, notes, err := live.Collect(vm, code, 8)
	if printNotes(args[0], notes) > 0 || err != nil {
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		}
		return 1
	}
	fmt.Printf("ok: %d note(s) in the first 8 seconds\n", len(hits))
	return 0
}

func exportMIDI(args []string) int {
	fs := flag.NewFlagSet("midi", flag.ExitOnError)
	out := fs.String("o", "", "output .mid")
	secs := fs.Float64("seconds", 30, "seconds to export")
	fs.Parse(args)
	if fs.NArg() != 1 || *secs <= 0 || *secs > 3600 {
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
	hits, tempo, ns, err := live.Collect(vm, code, *secs)
	if printNotes(in, ns) > 0 || err != nil {
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		}
		return 1
	}
	notes, names, skipped := midi.FromHits(hits, tempo)
	if len(notes) == 0 {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi: nothing to export (no drum or note sounds)")
		return 1
	}
	if *out == "" {
		*out = in[:len(in)-len(filepath.Ext(in))] + ".mid"
	}
	f, err := os.Create(paths.Expand(*out))
	if err == nil {
		err = midi.WriteSMF(f, tempo, names, notes)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	fmt.Printf("wrote %s (%d notes, %.0fs, %.0f bpm)", *out, len(notes), *secs, tempo)
	if skipped > 0 {
		fmt.Printf(", %d sample hit(s) skipped", skipped)
	}
	fmt.Println()
	return 0
}

func render(args []string) int {
	fs := flag.NewFlagSet("render", flag.ExitOnError)
	out := fs.String("o", "", "output wav")
	secs := fs.Float64("seconds", 30, "seconds to render")
	stems := fs.Bool("stems", false, "also write one WAV per track")
	fs.Parse(args)
	if fs.NArg() != 1 || *secs <= 0 || *secs > 3600 {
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
	if *out == "" {
		*out = in[:len(in)-len(filepath.Ext(in))] + ".wav"
	}
	e := engine.New()
	var trace *engine.LimiterTrace
	if *stems {
		trace = e.TraceLimiter()
	}
	w, err := engine.NewWavWriter(paths.Expand(*out), engine.SampleRate)
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	var tape *plughost.Tape
	if *stems {
		tape = plughost.NewTape()
		defer tape.Close()
	}
	closePlugins := openPlugins(vm, e, tape, paths.Expand(in))
	ns, err := live.Render(vm, e, code, *secs, w.Write)
	closePlugins()
	if tape != nil && tape.Err() != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi: keeping the plug-ins' sound for the stems:", tape.Err())
		return 1
	}
	errs := printNotes(in, ns)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	fmt.Printf("wrote %s (%.1fs, %.0f bpm)\n", *out, float64(w.Frames())/engine.SampleRate, e.BPM())
	if errs > 0 {
		return 1
	}
	if *stems {
		return renderStems(vm, code, *out, *secs, e.Played(), trace, tape)
	}
	return 0
}

// renderStems renders the set again once per track that played, with only
// that track heard, into out's name with the track's: set.drums.wav. Each
// uses the full mix's limiter gain, and what the plug-ins played in it, so
// the stems add up to the mix.
func renderStems(vm *rubyvm.VM, code, out string, secs float64, tracks []string, trace *engine.LimiterTrace, tape *plughost.Tape) int {
	base := strings.TrimSuffix(out, filepath.Ext(out))
	used := map[string]bool{}
	for _, name := range tracks {
		file := base + "." + stemName(name, used) + ".wav"
		e := engine.New()
		e.OnlyTrack(name)
		replay := e.ReplayLimiter(trace)
		w, err := engine.NewWavWriter(paths.Expand(file), engine.SampleRate)
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
			return 1
		}
		// the plug-ins are not played again: each stem hears what they
		// played in the full mix, so the stems add up to it even when a
		// plug-in never plays the same thing twice
		e.SetPlugins(tape.Replay())
		_, err = live.Render(vm, e, code, secs, w.Write)
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
			return 1
		}
		fmt.Printf("wrote %s (%s)\n", file, name)
		if replay.Mismatched() {
			fmt.Fprintf(os.Stderr, "susynth-sonicpi: %s did not line up with the full mix; it may not add up to it exactly\n", file)
		}
	}
	return 0
}

// stemName makes a track's name safe and unique as part of a file name.
func stemName(track string, used map[string]bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(track) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	n := strings.Trim(b.String(), "_")
	if n == "" {
		n = "main"
	}
	name := n
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s-%d", n, i)
	}
	used[name] = true
	return name
}

// samplePacks lists or installs the free sample libraries (internal/packs).
func samplePacks(args []string) int {
	switch args[0] {
	case "packs":
		for _, p := range packs.Packs {
			fmt.Printf("  %-6s %s: %s\n         %s, from github.com/%s\n", p.Name, p.Title, p.About, p.Licence, p.Repo)
			if p.Note != "" {
				fmt.Printf("         note: %s\n", p.Note)
			}
		}
		fmt.Println("install one with: susynth-sonicpi samples install NAME")
		return 0
	case "install":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: susynth-sonicpi samples install NAME   (see: susynth-sonicpi samples packs)")
			return 2
		}
		p, ok := packs.Find(args[1])
		if !ok {
			fmt.Fprintf(os.Stderr, "no pack called %q (see: susynth-sonicpi samples packs)\n", args[1])
			return 2
		}
		fmt.Printf("%s: %s\nlicence: %s\n", p.Title, p.About, p.Licence)
		if p.Note != "" {
			fmt.Println("note:", p.Note)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		res, err := packs.Install(ctx, p, paths.SamplesDir(), func(s string) { fmt.Println(" ", s) })
		if err != nil {
			fmt.Fprintln(os.Stderr, "install failed:", err)
			fmt.Fprintln(os.Stderr, "run the same command again to carry on; finished files are kept")
			return 1
		}
		fmt.Printf("installed %d files in %d banks into %s", res.Files, res.Banks, paths.SamplesDir())
		if res.Skipped > 0 {
			fmt.Printf(" (%d files over 32 MB skipped)", res.Skipped)
		}
		fmt.Printf("\nlicence and credits: %s\nsee the banks with: susynth-sonicpi samples\n", res.Licence)
		return 0
	}
	fmt.Fprintf(os.Stderr, "unknown samples command %q (try: susynth-sonicpi samples packs)\n", args[0])
	return 2
}

// openPlugins gives a render its plug-ins: e plays them and Ruby is told
// they are there. Without them (no helper beside susynth-sonicpi, or a system they
// do not run on yet) it does nothing, and a set's plug-in notes go to a
// built-in synth. The caller closes what it returns.
func openPlugins(vm *rubyvm.VM, e *engine.Engine, tape *plughost.Tape, setFile string) func() {
	_, done := openPluginSession(vm, e, tape, setFile, true, false)
	return done
}

// openPluginSession is openPlugins, waiting for each plug-in's blocks (a
// render) or not (playing live, where a late block is a gap).
func openPluginSession(vm *rubyvm.VM, e *engine.Engine, tape *plughost.Tape, setFile string, wait, slowAnswers bool) (*plughost.Session, func()) {
	s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: wait, SlowAnswers: slowAnswers,
		Log: func(text string, warn bool) {
			if warn {
				fmt.Fprintln(os.Stderr, "susynth-sonicpi:", text)
			}
		}})
	if err != nil {
		vm.SetCapabilities(nil)
		return nil, func() {}
	}
	vm.SetCapabilities([]string{rubyvm.CapPlugins})
	if setFile != "" { // the plug-in sounds saved with the set
		saved, err := plughost.ReadSaved(setFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		}
		s.Keep(saved)
	}
	if tape == nil {
		e.SetPlugins(s)
		return s, s.Close
	}
	// a render with stems: keep what each plug-in plays, for the stems
	rec := tape.Record(s)
	e.SetPlugins(rec)
	// the session stays open for the stems: effects run again in each
	// (the caller closes the tape's session when they are done)
	tape.OnClose(s.Close)
	return s, func() { tape.Finish(rec) }
}

// listPlugins lists the plug-ins this machine has, or one plug-in's
// controls. Plug-ins are looked at in the helper program, so one that
// crashes cannot take susynth-sonicpi down.
func listPlugins(args []string) int {
	s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true,
		Log: func(text string, warn bool) {
			if warn {
				fmt.Fprintln(os.Stderr, "susynth-sonicpi:", text)
			}
		}})
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	defer s.Close()
	if len(args) > 0 {
		name := strings.Join(args, " ")
		// an effect is loaded as one: use_plugin would refuse it
		if found, _ := s.Scan(); len(found) > 0 {
			if info, err := plughost.Resolve(found, plughost.BaseName(name)); err == nil && info.Kind == plugin.Effect {
				s.WantFX(name)
			}
		}
		s.Want(name)
		if s.Status(name) != plugin.Ready {
			return 1
		}
		info, _ := s.Info(name)
		ps := s.Params(name)
		fmt.Printf("%s (%s, %s) has %d controls. Set one with plugin_set %q, \"name\", value\n", info.Name, info.Vendor, info.Format, len(ps), info.Name)
		if info.Kind == plugin.Effect {
			fmt.Printf("It is an effect: with_plugin_fx %q do ... end puts sound through it; a control can be set there too (decay: 3)\n", info.Name)
		}
		fmt.Printf("  %-40s %12s %12s %12s\n", "name", "from", "to", "starts at")
		for _, p := range ps {
			fmt.Printf("  %-40s %12.6g %12.6g %12.6g\n", p.Name, p.Min, p.Max, p.Default)
		}
		if presets, _ := s.Presets(name); len(presets) > 0 {
			fmt.Printf("\n%d presets. Load one with use_plugin %q, preset: \"name\" (part of a name will do)\n", len(presets), info.Name)
			for _, p := range presets {
				fmt.Println("  " + p.Name)
			}
		} else {
			fmt.Printf("\nIt lists no presets. use_plugin %q, preset: \"file\" loads a preset file, if it can read one;\nits sound is also kept with a set when the set is saved.\n", info.Name)
		}
		return 0
	}
	found, err := s.Scan()
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
	}
	for _, i := range found {
		fmt.Printf("  %-28s %-10s %-11s %s\n      %s  (%s)\n", i.Name, i.Format, i.Kind, i.Vendor, i.Path, i.ID)
	}
	if len(found) == 0 {
		fmt.Println("no plug-ins found; CLAP plug-ins go in ~/.clap or /usr/lib/clap (or a folder in CLAP_PATH), VST3 in ~/.vst3 or /usr/lib/vst3 (or VST3_PATH)")
	} else {
		fmt.Println("\nsusynth plugins \"name\" lists a plug-in's controls; use_plugin \"name\" plays it from code")
	}
	if err != nil {
		return 1
	}
	return 0
}

// linkWatch joins the Link session on the network and prints what it sees,
// to check that susynth-sonicpi and another Link program can find each other.
func linkWatch(args []string) int {
	fs := flag.NewFlagSet("link", flag.ExitOnError)
	bpm := fs.Float64("bpm", 0, "set the session's tempo once a peer is found")
	secs := fs.Float64("seconds", 0, "stop after this long (0: until Ctrl+C)")
	every := fs.Duration("every", 500*time.Millisecond, "how often to print")
	precise := fs.Bool("precise", false, "print the clock time and beat of each line in full, to compare two machines")
	fs.Parse(args)
	l, err := link.Start(link.Config{Log: func(s string) { fmt.Println(s) }})
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
		return 1
	}
	defer l.Stop()
	fmt.Println("peers   tempo     beat   in the bar (of 4)")
	begin, set := time.Now(), false
	for *secs <= 0 || time.Since(begin).Seconds() < *secs {
		time.Sleep(*every)
		st, now := l.State(), time.Now()
		beat := l.BeatAt(now)
		if *precise {
			fmt.Printf("%d %.6f %d %.4f\n", now.UnixMicro(), beat, st.Peers, st.Tempo)
		} else {
			fmt.Printf("%5d  %6.2f  %7.2f   %.2f\n", st.Peers, st.Tempo, beat, beat-4*math.Floor(beat/4))
		}
		if *bpm > 0 && !set && st.Peers > 0 {
			l.SetTempo(*bpm, now)
			set = true
		}
	}
	return 0
}

// instrumentsCmd lists, installs and removes the free SFZ instruments.
func instrumentsCmd(args []string) int {
	if len(args) == 0 {
		fmt.Println("Free SFZ instruments. Install one and play it by name:")
		fmt.Println()
		for _, i := range instruments.Catalogue {
			mark := "  "
			if _, ok := i.Path(); ok {
				mark = "✓ "
			}
			fmt.Printf("%s%-11s %s: %s\n", mark, i.Name, i.Title, i.About)
			fmt.Printf("              %s · %s · %s\n", i.Size, i.Licence, i.Credit)
		}
		fmt.Println()
		fmt.Println("  susynth-sonicpi instruments install piano     fetch it (✓ marks those installed)")
		fmt.Println("  use_synth :sfz, file: \"piano\"         play it from code, with the built-in player")
		fmt.Println("  use_plugin sfz: \"piano\"              or with the sfizz plug-in, if you have it")
		fmt.Println()
		fmt.Println("They are kept in " + instruments.Dir())
		return 0
	}
	if len(args) < 2 || (args[0] != "install" && args[0] != "remove") {
		fmt.Fprintln(os.Stderr, "usage: susynth-sonicpi instruments [install NAME… | remove NAME…]")
		return 2
	}
	var list []instruments.Instrument
	for _, name := range args[1:] {
		if name == "all" {
			list = append(list, instruments.Catalogue...)
			continue
		}
		i, ok := instruments.Find(name)
		if !ok {
			fmt.Fprintf(os.Stderr, "susynth-sonicpi: there is no instrument %q; susynth-sonicpi instruments lists them\n", name)
			return 1
		}
		list = append(list, i)
	}
	code := 0
	for _, i := range list {
		if args[0] == "remove" {
			if err := instruments.Remove(i); err != nil {
				fmt.Fprintln(os.Stderr, "susynth-sonicpi:", err)
				code = 1
				continue
			}
			fmt.Println("removed", i.Name)
			continue
		}
		if _, ok := i.Path(); ok {
			fmt.Printf("%s is installed already\n", i.Name)
			continue
		}
		fmt.Printf("fetching %s (%s, about %s)…\n", i.Name, i.Title, i.Size)
		last := time.Now()
		err := instruments.Install(context.Background(), i, func(done, total int64) {
			if time.Since(last) < time.Second {
				return
			}
			last = time.Now()
			if total > 0 {
				fmt.Printf("\r  %d of %d MB", done>>20, total>>20)
			} else {
				fmt.Printf("\r  %d MB", done>>20)
			}
		})
		fmt.Print("\r")
		if err != nil {
			fmt.Fprintf(os.Stderr, "susynth-sonicpi: %s: %v\n", i.Name, err)
			code = 1
			continue
		}
		fmt.Printf("installed %s: use_synth :sfz, file: %q   (%s; %s)\n", i.Name, i.Name, i.Licence, i.Credit)
	}
	return code
}

// view is `susynth-sonicpi view PAGE`: one page of a running susynth-sonicpi, in this
// terminal.
func view(args []string) int {
	fs := flag.NewFlagSet("view", flag.ExitOnError)
	to := fs.Int("to", 0, "the process number of the susynth-sonicpi to join (default: the newest)")
	socket := fs.String("socket", "", "the socket of the susynth-sonicpi to join (Alt+v gives it)")
	fs.Usage = func() { fmt.Print(usage) }
	page := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		page, args = args[0], args[1:]
	}
	fs.Parse(args)
	if page == "" {
		page = fs.Arg(0)
	}
	if page == "" {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi view: which page? tracks, roll, mixer, log or code")
		return 2
	}
	if err := runView(page, *to, *socket); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi view:", err)
		return 1
	}
	return 0
}
