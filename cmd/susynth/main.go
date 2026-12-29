// susynth is a terminal instrument for live-coding music in Glicol.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/min-base/selfinstall"
	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/export"
	"github.com/CurtisD4q/susynth/internal/instruments"
	"github.com/CurtisD4q/susynth/internal/link"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/loudness"
	"github.com/CurtisD4q/susynth/internal/midi"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/packs"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

const usage = `susynth — live-code music in your terminal, in Glicol

usage:
  susynth [flags] [set.glicol]       open the live editor
  susynth render [flags] set.glicol  render a set to a WAV file, no sound device needed
  susynth check [-listen] [-json] [-strict] set.glicol...
                                            report what Glicol would refuse; with several sets
                                            or a folder, each one, then how many play
  susynth midi [flags] set.glicol    write the notes a set's seqs play to a MIDI file
  susynth midi -json [set.glicol]    the controllers, and what MIDI does in the set, as JSON
  susynth bench [-cold] set.glicol   time Glicol's side of a set, with no sound: starting,
                                            taking the code, and each block against real time
  susynth bench -chains              how many chains Glicol plays at once on this computer
  susynth events [flags] set.glicol  print what a set does as it plays, with no sound: each
                                            note and where it lights, chains, sections, the log
  susynth soak [flags] set.glicol    play a set live for a while and report how safely:
                                            render time against the time it had, dropouts
  susynth samples                    list the sample banks found in the samples folder, and the samples the modules bring
  susynth samples packs              list free sample libraries that can be downloaded
  susynth samples install NAME       download one into the samples folder (tr808, vcsl, vsco)
  susynth devices                    list detected audio outputs and MIDI devices
  susynth send /midi/note 64 100     send an OSC message to the susynth that is running
                                            (OSC in on, in Settings): its MIDI device's keys, pads and
                                            faders (/midi/note, pad, fader, cc, record, take), and
                                            numbers in the code (/glicol/amp 0.2); -port N for another port
  susynth plugins [name]             list the CLAP and VST3 plug-ins found, or one's controls
  susynth plugins -short [-match WORD] [NAME]
                                            the same in few words: names alone, or one's presets and controls
  susynth plugins -json [NAME]       the plug-ins found, or one's controls and presets, as JSON
  susynth import [-o OUT] song.mid   a set from a MIDI file or a score file (song.score); OUT
                                            may end in .glicol or .score
  susynth export -o OUT set.glicol   a set or a score file as OUT.mid, or as OUT.score: a song as
                                            plain lines that belong to no language
  susynth stems [--only STEM] SONG   split a song into drums, bass, vocals and the rest, in the
                                            samples folder (an add-on: stems install fetches it)
  susynth modules                    the modules you have added (a language is one), each checked;
                                            modules add [-replace] FOLDER adds one from a folder with a
                                            module.json, modules remove NAME takes one away, modules
                                            folder says where they are, and modules check NAME [SET]
                                            runs one's reader, shut in, on a set
  susynth web [-o FILE] set.glicol   the set as glicol.org plays it: its tempo and its voices
                                            in Glicol's own words, and what is heard only here
  susynth convert set.glicol         write the set's sound file (set.sound: its mix and plug-in
                                            sounds as plain lines) from its state file, with the
                                            song's wiring (its // midi lines, and MIDI learn's knobs)
  susynth library [unused [-w] [FOLDER...]]
                                            the library's presets and plug-in states, or those no sound
                                            file in the sets folder (or FOLDER) names; -w sets them aside
  susynth plugins suggest            free plug-ins that play here, which are installed, and the
                                            command that installs the rest (it installs nothing)
  susynth plugins check [name...]    try each plug-in on a short phrase and say which work, which
                                            change nothing as they come, which are silent or broken
  susynth balance [-w] set.glicol    set each chain's level for its job (kick, bass, pad...), from
                                            its name; -w writes the // NAME level lines into the set
  susynth chords [flags] "Am F C G"  print chains that play chords, a bar each (-plays "sfz piano",
                                            -name keys, -hits "x _ _ x _ _ x _")
  susynth vary [-w] set.glicol       write each // NAME every N: line into its chain: a seq of N
                                            bars, that bar last; -w writes it into the set
  susynth plan [-json] song.plan     read the plan of a song: what is wrong or missing in it, each with
                                            its fix, and what in it was guessed
  susynth plan format                how to write one
  susynth plan words [-json] [WORD]  what each word for a sound, a mood or a style means, exactly
  susynth roll [-w] [-song N] song.plan  let chance choose some of what the plan leaves open: its key and
                                            tempo, chords, structure, a surprise. The key always, and up to half of the
                                            rest, to suit its style; what was asked for is never touched. The same number
                                            rolls the same again, and -w writes it into the plan
  susynth compose [-o OUT] song.plan  make the set a plan says, balance its parts and write it to
                                            OUT.glicol (song.glicol if not said); -over keeps the one there
                                            as song.1.glicol, and -json says what was made; -part NAME writes
                                            one part into the set and leaves all else in it alone
  susynth hear [-json] set.glicol    listen to a set for whoever cannot: how full each section is and
                                            where its sound sits, notes that clash, parts that hide each other,
                                            what never changes, and what is new since it was last heard
  susynth start "a dark drill song"  what an AI agent needs to begin a song, in few words: how to work, how a
                                            plan is written, what tends to work in its style
  susynth part song.plan NAME [FILE] write one part in a single step: FILE's lines (- reads them from
                                            standard input) go into the plan, the part into the set at its
                                            level, and what the song is like with it is said. A few seconds,
                                            as only the new part is played
  susynth status song.plan           where a song is: its sections, the parts written and not, what was
                                            last heard
  susynth find [-json] WORDS         find a sound by what it is like: "short metallic hit", "deep kick,
                                            not noisy". Every sample here is measured, so it need not be heard;
                                            -like SAMPLE gives those nearest to one, and -n how many
  susynth mcp [-dir FOLDER]          serve all of this to an AI agent as tools (Model Context Protocol, on
                                            standard input and output). It works in the sets folder, or FOLDER,
                                            and can neither leave it nor let a set download anything
  susynth guide                      how to make a song from a shell: the steps, the lines a set
                                            can have, the level each part sits at, and what trips people up
  susynth guide mixing               a clear mix in five steps, for a beginner: lines and start values
  susynth guide agents               what an AI agent needs to know before it makes a song: read first
  susynth instruments                list free SFZ instruments that can be downloaded
  susynth instruments install NAME   download one (piano, rhodes, bass, bowed-bass, drums, or all)
  susynth instruments remove NAME    delete one
  susynth link [-bpm n]              watch the Link session on the network: peers, tempo, beat
  susynth install [--system]         put susynth on your PATH (~/.local/bin, or /usr/local)
  susynth uninstall                  take it off again; your sets and samples are kept
  susynth warm                       compile Glicol's engine now, so the first launch starts
                                            quickly (install does this for you)
  susynth view PAGE [-to PID]        show one page of a running susynth in this
                                            window (code, tracks, roll, mixer, log, midi, chain, song,
                                            samples): on another
                                            monitor. Alt+v opens one for you.
  susynth version                    print which release this is

flags (editor):
  -sink auto|native|pipewire|pulseaudio|alsa|none
  -theme default|large|contrast|silver|sky|plum|… (any theme in Settings)
  -no-recovery  keep no copy of unsaved code to offer back after a crash

flags (check):
  -listen      also play each set for a few seconds, and count a silent one as not playing
  -fetch       let the sets fetch the samples they ask for from the web (addSampleFiles)

flags (bench):
  -seconds N   how long to run the set (default 16; more than 1)
  -step S      seconds of sound a step makes (default 0.01, as the engine's blocks)
  -cold        start with no compiled engine on disk, as a first run does
  -chains      no set: play copies of one chain, more each time, and say how many play at
               once (each try plays -seconds of sound, default 4 here)
  -chain C     with -chains, the chain to copy, N in its name: 'cN: sin 220 >> mul 0.01'
  -cores N     with -chains, how many cores Glicol plays them on (1; 0: as a set is played here)

flags (events):
  -seconds N   how long to play the set (default 8)
  -then FILE   run this set halfway through, as Alt+Enter would

flags (soak):
  -seconds N   how long to play (default 60)
  -sink NAME   the output to play through (default none: silent, same timing)
  -low         render close to what is heard, as the lowlatency output does
  -buffer D    the lowlatency output's buffer, e.g. 20ms (default 40ms; Settings › Low-latency buffer)
  -screen=false  do not read the engine as the editor's screen does
  -edit D      run the code again this often, as a player does (e.g. 4s)

flags (render):
  -o FILE      output file (default: set name + .wav); one named .flac or .mp3 is written as
               that (an MP3 by ffmpeg or lame, which must be installed)
  -seconds N   how long to render (default: a song's sections once through and 4 s more; 30 for a set with none)
  -master L    master to a loudness of L LUFS (-14 is what music is streamed at), or off;
               without it, to what the set's // master comment says, if it has one
  -stems       also write one WAV per chain (set-name.CHAIN.wav), lined up with the full mix
  -levels      say how loud each track was in each section of the song, with its peak
               and its crest (its peaks above its level)
  -json        say what was written as JSON, for a program: the file, its loudness, what each
               plug-in did and, with -levels, each track's level in each section
  -raw         Glicol's own sound, straight from its engine: no mixer, and no limiter, so
               louder than full scale is clipped
  -fetch       let the set fetch the samples it asks for from the web (addSampleFiles);
               without it, only from the sites you have allowed in the editor

A set is in the language that has its file's ending: where set.glicol stands above,
a set in another language you have added (susynth modules) can too.

The code runs in Glicol's own engine (Glicol 0.13.4, compiled to WebAssembly;
a set with the line // glicol: 0.13.5 is played by that release's instead)
inside a sandbox: it can make sound and nothing else. A set can ask for a
sample from the web; the program fetches it only from a site you allowed.
A set's tempo is 120 unless it says otherwise in a comment: // bpm 140
`

func main() {
	// `susynth install` puts this program on the PATH; `susynth uninstall`
	// takes it off again.
	if ok, code := selfinstall.Handle(selfinstall.Program{Name: "susynth", Helpers: []string{"susynth-plughost"}, Man: manPage}, os.Args[1:], os.Stdout, os.Stderr); ok {
		// what is still to do after an install; whoever takes susynth away
		// is not told how to add a language to it
		installed := code == 0 && os.Args[1] == "install"
		if why := chosen.Why(); installed && why != nil {
			fmt.Fprint(stdout, "\n"+noLanguage(why, nil))
		} else if installed {
			warmAfterInstall(os.Args[1:])
			askForStems(os.Args[1:])
		}
		os.Exit(code)
	}
	args := os.Args[1:]
	tidyModules(stderr) // before anything looks for a module
	if why := chosen.Why(); why != nil && needsLanguage(args) && !anothers(args) && !ofNone(args) && !(opensEditor(args) && chosen.Else() != nil) {
		fmt.Fprint(stderr, noLanguage(why, args))
		os.Exit(1)
	}
	// the effects of the modules the person has added, beside the
	// program's own: a module's helper is started when a set first asks
	// for an effect, and not before
	engine.AddEffects(moduleEffects)
	// and the samples they bring, read when a set first asks for one
	synth.AddSampleSet(moduleSamples)
	live.NoModules = func() bool { return len(modules.Named(modulesDir())) == 0 }
	live.EffectNotes = func() []string { return append(chosen.Notes(), moduleEffects.Notes()...) }
	live.BrokenEffects = moduleEffects.Broken
	// asked at every key: found once. Those a known module would bring are among
	// them: a set that names one asks for an effect, and for no plug-in
	songmodel.EffectNames = sync.OnceValue(func() []string { return modules.EffectNames(engine.EffectNames()) })
	modhost.EffectsHere = engine.EffectNames
	args, err := takeLang(args)
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		os.Exit(2)
	}
	// the sites the person has said sets may fetch samples from
	cfg, _ := config.Load()
	live.AllowHosts(cfg.FetchHosts)
	if len(args) > 0 {
		switch args[0] {
		case "send":
			os.Exit(sendOSC(args[1:], cfg.OSCInPort))
		case "link":
			os.Exit(linkWatch(args[1:]))
		case "render":
			os.Exit(render(args[1:]))
		case "midi":
			os.Exit(exportMIDI(args[1:]))
		case "bench":
			os.Exit(bench(args[1:]))
		case "events":
			os.Exit(events(args[1:]))
		case "plugins":
			if len(args) > 1 && args[1] == "check" {
				os.Exit(checkPlugins(args[2:]))
			}
			if len(args) > 1 && args[1] == "suggest" {
				os.Exit(suggestPlugins())
			}
			os.Exit(listPlugins(args[1:]))
		case "balance":
			os.Exit(balance(args[1:]))
		case "import":
			os.Exit(importCmd(args[1:]))
		case "export":
			os.Exit(exportCmd(args[1:]))
		case "stems":
			os.Exit(stemsCmd(args[1:]))
		case "modules":
			os.Exit(modulesCmd(args[1:], stdout, stderr))
		case "web":
			os.Exit(webCmd(args[1:]))
		case "convert":
			os.Exit(convert(args[1:]))
		case "library":
			os.Exit(libraryCmd(args[1:]))
		case "chords":
			os.Exit(chordsCmd(args[1:]))
		case "vary":
			os.Exit(varyCmd(args[1:]))
		case "plan":
			os.Exit(planCmd(args[1:]))
		case "hear":
			os.Exit(hearCmd(args[1:]))
		case "mcp":
			os.Exit(mcpCmd(args[1:]))
		case "part":
			os.Exit(partCmd(args[1:]))
		case "start":
			os.Exit(startCmd(args[1:]))
		case "status":
			os.Exit(statusCmd(args[1:]))
		case "find":
			os.Exit(findCmd(args[1:]))
		case "roll":
			os.Exit(rollCmd(args[1:]))
		case "compose":
			os.Exit(composeCmd(args[1:]))
		case "guide":
			if len(args) > 1 && args[1] == "agents" {
				fmt.Fprint(stdout, agentsText)
				os.Exit(0)
			}
			if len(args) == 2 && args[1] == "mixing" {
				fmt.Fprint(stdout, mixingText)
				return
			}
			fmt.Fprint(stdout, guideText())
			os.Exit(0)
		case "instruments":
			os.Exit(instrumentsCmd(args[1:]))
		case "soak":
			os.Exit(soak(os.Args[2:]))
		case "check":
			os.Exit(check(args[1:]))
		case "warm":
			os.Exit(warm(args[1:]))
		case "samples":
			if len(args) > 1 {
				os.Exit(samplePacks(args[1:]))
			}
			loadSamples()
			banks := synth.Banks()
			fmt.Fprintf(stdout, "samples folder: %s\n", paths.SamplesDir())
			if len(banks) == 0 {
				fmt.Fprintln(stdout, "no banks found (make a sub-folder per bank and put .wav files in it)")
			}
			for _, b := range banks {
				fmt.Fprintf(stdout, "  %-16s %d file(s), %.1fs\n", b.Name, len(b.Samples), b.Seconds())
			}
			own, sets := ownSamples(), modules.SampleSets(modulesDir())
			for _, s := range sets {
				fmt.Fprintf(stdout, "samples of the %s module, for its own %s sets (%d):\n", s.Module, strings.Join(s.Extensions, " "), len(s.Names))
				inColumns(stdout, s.Names)
			}
			if len(own) == 0 && len(sets) > 0 {
				return
			}
			if len(own) == 0 {
				fmt.Fprintln(stdout, noOwnSamples)
			} else {
				fmt.Fprintf(stdout, "samples the modules bring, played with no folder (%d): sp \\NAME\n", len(own))
			}
			inColumns(stdout, own)
			return
		case "devices":
			fmt.Fprintln(stdout, "audio outputs:", audio.Available())
			fmt.Fprintln(stdout, "midi devices: ", midi.Devices())
			return
		case "view":
			os.Exit(view(args[1:]))
		case "version", "-version", "--version":
			fmt.Fprintln(stdout, "susynth", versionLine())
			return
		case "help", "-h", "--help":
			fmt.Fprint(stdout, usage)
			return
		}
	}
	fs := flag.NewFlagSet("susynth", flag.ExitOnError)
	sink := fs.String("sink", "", "audio output")
	theme := fs.String("theme", "", "colour theme")
	noRec := fs.Bool("no-recovery", false, "keep no copy of unsaved code to offer back after a crash")
	fs.Usage = func() { fmt.Fprint(stdout, usage) }
	fs.Parse(args)
	if err := runEditor(fs.Arg(0), *sink, *theme, *noRec); err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		os.Exit(1)
	}
}

// loadSamples makes user sample names valid before any set is parsed.
func loadSamples() {
	if _, _, err := synth.LoadSamples(paths.SamplesDir()); err != nil {
		fmt.Fprintln(stderr, "samples:", err)
	}
}

// readSet reads a set as it is written. Its ##...# JavaScript runs where
// it plays (live.Seq), so what is said of it names the lines it is written
// on; Glicol on its own (-raw, bench) is given it by withJS.
//
// It is for a command that has the set played: one in a language that is
// only read is said to be so.
func readSet(path string) (string, bool) {
	if err := plays(path); err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return "", false
	}
	loadSamples()
	b, err := paths.ReadSet(paths.Expand(path))
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return "", false
	}
	return string(b), true
}

// withJS is a set's code with its ##...# JavaScript run, as glicol.org runs
// it, for Glicol on its own: what it says goes to the terminal.
func withJS(path, code string) string {
	code, notes, _ := live.WithJS(playing, code)
	printNotes(path, notes)
	return code
}

func printNotes(path string, ns []live.Note) (errs int) { return sayNotes(stderr, path, ns) }

func sayNotes(w io.Writer, path string, ns []live.Note) (errs int) {
	for _, n := range ns {
		switch n.Kind {
		case "err":
			errs++
			if n.Line > 0 {
				fmt.Fprintf(w, "%s:%d: %s\n", path, n.Line, n.Text)
			} else {
				fmt.Fprintf(w, "%s: %s\n", path, n.Text)
			}
		case "ask": // the set asks to fetch a sample from a site not yet allowed
			errs++
			fmt.Fprintf(w, "%s:%d: %s: -fetch lets this command, or say yes when the editor asks\n", path, n.Line, n.Text)
		case "log":
			if n.Warn && n.Text == toldWithout {
				continue
			}
			if n.Warn { // the render scripts count these: what susynth could not play
				if n.Line > 0 {
					fmt.Fprintf(w, "warning: %s:%d: %s\n", path, n.Line, n.Text)
				} else {
					fmt.Fprintln(w, "warning: "+n.Text)
				}
			} else {
				fmt.Fprintln(w, n.Text)
			}
		}
	}
	return
}

// checkedSet is what check -json says of a set: whether it plays, the
// chains heard, and each problem with its line (0: the whole set). Kind is
// error (it does not play), warning or note (it plays, but not as it may
// seem).
type checkedSet struct {
	File     string         `json:"file"`
	OK       bool           `json:"ok"`
	Chains   []string       `json:"chains"`
	Problems []checkProblem `json:"problems"`
}

type checkProblem struct {
	Line int    `json:"line"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// waitForEngine waits for the engine of the sets' language, telling the person
// when the first start takes a while.
func waitForEngine(seq *live.Seq) bool {
	select {
	case <-seq.Ready():
	case <-time.After(2 * time.Second):
		fmt.Fprintln(stderr, inWords("starting {Lang} (the first run compiles it, which takes a moment)…"))
		<-seq.Ready()
	}
	if err := seq.Err(); err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return false
	}
	return true
}

func check(args []string) int {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	listen := fs.Bool("listen", false, "also play each set, and count a silent one as not playing")
	fetch := fs.Bool("fetch", false, "let the sets fetch the samples they ask for from the web")
	asJSON := fs.Bool("json", false, "say what was found as JSON, for a program to read")
	strict := fs.Bool("strict", false, "a set fails when something heard is named by neither the set nor its sound file (it is only in the state file)")
	fs.Parse(args)
	live.AllowAnyHost(*fetch)
	args = fs.Args()
	var found []checkedSet // for -json
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	// sets, and every set in a folder named
	var sets []string
	for _, a := range args {
		if st, err := os.Stat(a); err == nil && st.IsDir() {
			in, not := chosen.ToCheck(a)
			sets = append(sets, in...)
			for _, file := range not {
				fmt.Fprintf(stderr, "%s: note: not checked: %s\n", file, notNamed(file, chosen.NotHere(file)))
			}
			continue
		}
		sets = append(sets, a)
	}
	if len(sets) == 0 {
		fmt.Fprintln(stderr, inWords("susynth check: no {.ext} files in"), strings.Join(args, " "))
		return 1
	}
	seqs := map[string]*live.Seq{} // by the language: each started for the first set it plays
	defer func() {
		for _, seq := range seqs {
			seq.Close()
		}
	}()
	played, onlyRead := 0, 0 // onlyRead: those in a language that is not played
	var lfos lfoChecker      // loads plug-ins only for a set with lfo lines
	defer lfos.close()
	for _, set := range sets {
		if err := speak(set); err != nil || playing == nil {
			c := checkRead(set, err)
			found = append(found, c)
			if c.OK {
				played++
				onlyRead++
			}
			if !*asJSON {
				sayRead(c, len(sets) > 1)
			}
			continue
		}
		seq := seqs[languageOf(set)]
		if seq == nil {
			seq = live.NewIn(playing, engine.New(), paths.CacheDir())
			seqs[languageOf(set)] = seq
			if !waitForEngine(seq) {
				return 1
			}
		}
		code, ok := readSet(set)
		if !ok {
			found = append(found, checkedSet{File: set, Problems: []checkProblem{{Kind: "error", Text: "the file could not be read"}}})
			continue
		}
		sound, serr := soundfile.For(paths.Expand(set))
		setCode := code
		// place puts what is said of a line of the sound file at the sound
		// file's own line: Glicol is given its lines after the set's
		place := func(line int, text string) (int, string) {
			if w := sound.Where(setCode, mark(), line); w > 0 {
				return 0, fmt.Sprintf("%s: line %d: %s", filepath.Base(sound.Path), w, text)
			}
			return line, text
		}
		at := func(line int) string {
			if line > 0 {
				return fmt.Sprintf("%s:%d", set, line)
			}
			return set
		}
		var soundProbs []checkProblem // what is wrong with the set's sound file
		if serr != nil {
			soundProbs = append(soundProbs, checkProblem{0, "error", "its sound file was not read: " + serr.Error()})
		} else if sound != nil {
			probs, missing := sound.Check()
			for _, p := range probs {
				kind := "warning"
				if missing {
					kind = "error"
				}
				soundProbs = append(soundProbs, checkProblem{0, kind, filepath.Base(sound.Path) + ": " + p.String()})
			}
			for _, p := range sound.Hidden(setCode, mark()) {
				soundProbs = append(soundProbs, checkProblem{0, "note", filepath.Base(sound.Path) + ": " + p.String()})
			}
			code = sound.Merge(code, mark())
		}
		if serr == nil { // what is heard that neither the set nor its sound file names
			kind := "note"
			if *strict {
				kind = "error"
			}
			for _, text := range unnamed(paths.Expand(set), sound) {
				soundProbs = append(soundProbs, checkProblem{0, kind, text})
			}
		}
		notes := seq.Check(code)
		for i := range notes {
			notes[i].Line, notes[i].Text = place(notes[i].Line, notes[i].Text)
		}
		scripts := live.WroteNothing(playing, code)
		for i, h := range scripts {
			scripts[i].Line, scripts[i].Text = place(h.Line, h.Text)
		}
		// from here on the set is looked at as its JavaScript writes it, and
		// what is said names the lines as they are in the file
		if played, _, back := live.Written(playing, code); back != nil {
			inSet := place
			code, place = played, func(line int, text string) (int, string) { return inSet(back.Line(line), text) }
		}
		// what is learnt for every song, and this song has a line for
		for _, text := range learntHidden(code) {
			soundProbs = append(soundProbs, checkProblem{0, "note", text})
		}
		if *asJSON {
			c := checkedSet{File: set, Problems: append([]checkProblem{}, soundProbs...)}
			for _, n := range notes {
				switch {
				case n.Kind == "err" || n.Kind == "ask":
					c.Problems = append(c.Problems, checkProblem{n.Line, "error", n.Text})
				case n.Kind == "log" && n.Warn:
					c.Problems = append(c.Problems, checkProblem{n.Line, "warning", n.Text})
				}
			}
			add := func(line int, kind, text string) {
				line, text = place(line, text)
				c.Problems = append(c.Problems, checkProblem{line, kind, text})
			}
			for _, h := range scripts {
				c.Problems = append(c.Problems, checkProblem{h.Line, "note", h.Text})
			}
			for _, h := range hintsOf(code) {
				add(h.Line, "note", h.Text)
			}
			for _, h := range verdictNotes(code) {
				add(h.Line, "warning", h.Text)
			}
			for _, h := range slices.Concat(live.Doubts(language, code), notKept(set, code), aimlessOf(code), lfos.names(code), lfos.notes(code)) {
				add(h.Line, "warning", h.Text)
			}
			for _, u := range songOf(code).Plugs {
				if u.Voice || u.Slices != nil {
					continue // built in: its words are checked with the set's mistakes
				}
				if _, err := instruments.Resolve(u.Name); u.SFZ && err != nil && strings.Contains(err.Error(), "not installed") {
					add(u.Line, "note", err.Error()+inWords("; until then {Lang}'s own sound plays"))
				}
			}
			c.OK = !slices.ContainsFunc(c.Problems, func(p checkProblem) bool { return p.Kind == "error" })
			if c.OK && *listen {
				quiet, wrong, err := silent(code)
				for _, n := range wrong {
					add(n.Line, "warning", n.Text)
				}
				if err != nil {
					c.OK = false
					c.Problems = append(c.Problems, checkProblem{0, "error", inWords("{Lang} takes it, but it does not play on: ") + err.Error()})
				} else if quiet {
					c.OK = false
					c.Problems = append(c.Problems, checkProblem{0, "error", fmt.Sprintf(inWords("{Lang} takes it, but it is silent for %g seconds"), listenSeconds)})
				}
			}
			if c.OK {
				c.Chains = songOf(code).HeardParts()
				played++
			}
			found = append(found, c)
			continue
		}
		soundBad := false
		for _, sp := range soundProbs {
			fmt.Fprintf(stderr, "%s: %s: %s\n", set, sp.Kind, sp.Text)
			soundBad = soundBad || sp.Kind == "error"
		}
		if printNotes(set, notes) > 0 || soundBad {
			continue
		}
		// what plays, but not as it may seem: said, and the set still plays
		for _, h := range scripts {
			fmt.Fprintf(stderr, "%s: note: %s\n", at(h.Line), h.Text)
		}
		for _, h := range hintsOf(code) {
			line, text := place(h.Line, h.Text)
			fmt.Fprintf(stderr, "%s: note: %s\n", at(line), text)
		}
		for _, h := range verdictNotes(code) {
			line, text := place(h.Line, h.Text)
			fmt.Fprintf(stderr, "%s: warning: %s\n", at(line), text)
		}
		for _, h := range slices.Concat(live.Doubts(language, code), notKept(set, code), aimlessOf(code), lfos.names(code), lfos.notes(code)) {
			line, text := place(h.Line, h.Text)
			fmt.Fprintf(stderr, "%s: warning: %s\n", at(line), text)
		}
		for _, u := range songOf(code).Plugs { // an instrument to install: the set plays, but not as written
			if !u.SFZ || u.Slices != nil {
				continue
			}
			if _, err := instruments.Resolve(u.Name); err != nil && strings.Contains(err.Error(), "not installed") {
				line, text := place(u.Line, err.Error())
				fmt.Fprintf(stderr, inWords("%s: note: %s; until then {Lang}'s own sound plays\n"), at(line), text)
			}
		}
		if *listen {
			quiet, wrong, err := silent(code)
			for _, n := range wrong {
				line, text := place(n.Line, n.Text)
				fmt.Fprintf(stderr, "%s: warning: %s\n", at(line), text)
			}
			if err != nil {
				fmt.Fprintf(stderr, inWords("%s: {Lang} takes it, but it does not play on: %v\n"), set, err)
				continue
			}
			if quiet {
				fmt.Fprintf(stderr, inWords("%s: {Lang} takes it, but it is silent for %g seconds\n"), set, listenSeconds)
				continue
			}
		}
		played++
		if len(sets) == 1 {
			fmt.Fprintf(stdout, inWords("ok: %d {part}(s) heard\n"), len(songOf(code).HeardParts()))
		} else {
			fmt.Fprintf(stdout, inWords("%s: ok, %d {part}(s) heard\n"), set, len(songOf(code).HeardParts()))
		}
	}
	if *asJSON {
		b, _ := json.MarshalIndent(found, "", "  ")
		fmt.Fprintln(jsonOut, string(b))
		if played < len(sets) {
			return 1
		}
		return 0
	}
	if len(sets) > 1 {
		what, but := "play", ""
		if onlyRead > 0 {
			what, but = "are right", fmt.Sprintf(", %d of them read and not played", onlyRead)
		}
		fmt.Fprintf(stdout, "%d of %d sets %s (%.0f%%)%s\n", played, len(sets), what, 100*float64(played)/float64(len(sets)), but)
	}
	if played < len(sets) {
		return 1
	}
	return 0
}

func render(args []string) int {
	fs := flag.NewFlagSet("render", flag.ExitOnError)
	out := fs.String("o", "", "output file: .wav, .flac or .mp3")
	secs := fs.Float64("seconds", 30, "seconds to render")
	stems := fs.Bool("stems", false, "also write one WAV per chain")
	fetch := fs.Bool("fetch", false, "let the set fetch the samples it asks for from the web")
	raw := fs.Bool("raw", false, "Glicol's own sound, with no mixer")
	master := fs.String("master", "", "the loudness to master to, in LUFS, or off (default: as the set's // master says)")
	levels := fs.Bool("levels", false, "say how loud each track was in each section")
	asJSON := fs.Bool("json", false, "say what was written as JSON, for a program to read")
	strict := fs.Bool("strict", false, "render nothing if something heard is named by neither the set nor its sound file (it is only in the state file)")
	fs.Parse(args)
	live.AllowAnyHost(*fetch)
	if fs.NArg() != 1 || *secs <= 0 || *secs > 3600 || (*raw && (*stems || *levels || *asJSON)) || (*asJSON && *stems) {
		fmt.Fprint(stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	if *raw {
		if err := soundless("write as it is"); err != nil {
			fmt.Fprintln(stderr, "susynth render -raw:", err)
			return 1
		}
	}
	if *strict { // a script's render: only what the code names may be heard
		sound, err := soundfile.For(paths.Expand(in))
		if err != nil {
			fmt.Fprintln(stderr, "susynth: the set's sound file was not read:", err)
			return 1
		}
		if not := unnamed(paths.Expand(in), sound); len(not) > 0 {
			for _, text := range not {
				fmt.Fprintf(stderr, "%s: %s\n", in, text)
			}
			fmt.Fprintln(stderr, "susynth: nothing was rendered (-strict)")
			return 1
		}
	}
	if *out == "" {
		*out = in[:len(in)-len(filepath.Ext(in))] + ".wav"
	}
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "seconds" })
	if !given && !*raw { // a song is rendered whole, with room for what rings on
		// its JavaScript may write its sections, or say its tempo
		played, _, _ := live.WithJS(playing, code)
		bpm, ok := tempoOf(played)
		if !ok {
			bpm = 120
		}
		if song := songOf(played).Song.Seconds(bpm); song > 0 {
			*secs = min(math.Ceil(song)+4, 3600)
		}
	}
	if *raw {
		return renderRaw(in, withJS(in, code), *out, *secs)
	}
	for _, h := range verdictNotes(code) { // a plug-in found not to work here, said before the wait
		fmt.Fprintf(stderr, "warning: %s:%d: %s\n", in, h.Line, h.Text)
	}
	target, err := masterTarget(*master, code)
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 2
	}
	if target != nil && *stems {
		fmt.Fprintln(stderr, "susynth: with -stems nothing is mastered, so the stems add up to the mix")
		target = nil
	}
	e := engine.New()
	if *levels {
		e.KeepLevels()
	}
	var trace *engine.LimiterTrace
	if *stems {
		trace = e.TraceLimiter()
	}
	said := &onceEach{w: stderr} // what is said of the set is as true of its stems
	rep, plugs, errs, err := renderSaying(said, e, in, code, *out, *secs, target, nil)
	if err != nil || errs > 0 {
		if err != nil {
			fmt.Fprintln(stderr, "susynth:", err)
		}
		return 1
	}
	// an effects helper that stopped as the set was rendered: for as long
	// as it was away the sound went by its effects, so the file is not the
	// set as it sounds
	if said := moduleEffects.Notes(); len(said) > 0 {
		for _, line := range said {
			fmt.Fprintln(stderr, "susynth:", line)
		}
		fmt.Fprintf(stderr, "susynth: %s was written, and is not the set as it sounds: its sound went by those effects, for a while or all through. If a helper only stopped, render it again; if an effect is at fault, susynth modules check says more.\n", *out)
		return 1
	}
	if *asJSON {
		var spans []levelSpan
		var rows []levelRow
		if *levels {
			spans, rows = levelTable(e, int64(*secs*engine.SampleRate))
		}
		printRenderJSON(*out, *secs, e.BPM(), rep, plugs, spans, rows)
		return 0
	}
	fmt.Fprintf(stdout, "wrote %s (%.1fs, %.0f bpm) · %s\n", *out, *secs, e.BPM(), rep)
	for _, p := range plugs { // what each plug-in did
		if p.Warn {
			fmt.Fprintln(stderr, "warning: plug-in "+p.Text)
		} else {
			fmt.Fprintln(stdout, "  plug-in "+p.Text)
		}
	}
	if *levels {
		printLevels(levelTable(e, int64(*secs*engine.SampleRate)))
	}
	if !*stems {
		return 0
	}
	// Each chain again, alone, under the full mix's limiter gain, so the
	// stems add up to the mix.
	base := strings.TrimSuffix(*out, filepath.Ext(*out))
	used := map[string]bool{}
	for _, name := range e.Played() {
		file := base + "." + stemName(name, used) + filepath.Ext(*out)
		se := engine.New()
		se.OnlyTrack(name)
		replay := se.ReplayLimiter(trace)
		if _, _, errs, err := renderSaying(said, se, in, code, file, *secs, nil, nil); err != nil || errs > 0 {
			if err != nil {
				fmt.Fprintln(stderr, "susynth:", err)
			}
			return 1
		}
		fmt.Fprintf(stdout, "wrote %s (%s)\n", file, name)
		if replay.Mismatched() {
			fmt.Fprintf(stderr, "susynth: %s did not line up with the full mix; it may not add up to it exactly\n", file)
		}
	}
	return 0
}

// exportMIDI writes the notes a set's seqs play to a Standard MIDI File:
// one track per chain.
func exportMIDI(args []string) int {
	fs := flag.NewFlagSet("midi", flag.ExitOnError)
	out := fs.String("o", "", "output .mid")
	secs := fs.Float64("seconds", 30, "seconds to export")
	asJSON := fs.Bool("json", false, "print the controllers and what MIDI does (in SET, if one is given) as JSON, and export nothing")
	fs.Parse(args)
	if *asJSON {
		return midiJSON(fs.Args())
	}
	if fs.NArg() != 1 || *secs <= 0 || *secs > 3600 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	e := engine.New()
	played, order, ns, err := live.CollectIn(playing, e, paths.CacheDir(), code, *secs)
	if printNotes(in, ns) > 0 || err != nil {
		if err != nil {
			fmt.Fprintln(stderr, "susynth:", err)
		}
		return 1
	}
	bpm := e.BPM()
	notes, names, skipped := midi.FromPlayed(played, bpm, order)
	if len(notes) == 0 {
		fmt.Fprintln(stderr, inWords("susynth: nothing to export: no [[{notes}||{part}]] plays a synth, a drum or a drum sample"))
		return 1
	}
	if *out == "" {
		*out = in[:len(in)-len(filepath.Ext(in))] + ".mid"
	}
	var smf bytes.Buffer
	num, den := timeOf(code)
	err = midi.WriteSMF(&smf, bpm, num, den, names, notes)
	if err == nil {
		err = safefile.Write(paths.Expand(*out), smf.Bytes(), 0o644)
	}
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s (%d notes, %.0fs, %.0f bpm)", *out, len(notes), *secs, bpm)
	if skipped > 0 {
		fmt.Fprintf(stdout, ", %d sample hit(s) skipped", skipped)
	}
	fmt.Fprintln(stdout)
	return 0
}

// onceEach writes each line that comes to it once.
type onceEach struct {
	w    io.Writer
	said map[string]bool
}

func (o *onceEach) Write(b []byte) (int, error) {
	if o.said[string(b)] {
		return len(b), nil
	}
	if o.said == nil {
		o.said = map[string]bool{}
	}
	o.said[string(b)] = true
	return o.w.Write(b)
}

// masterTarget is the loudness a render is mastered to: what -master says
// ("off" for none, or a number of LUFS), or else what the set's // master
// comment says, if it has one.
func masterTarget(flag, code string) (*export.Target, error) {
	set := masterOf(code)
	switch flag {
	case "off":
		return nil, nil
	case "":
		if set == nil {
			return nil, nil
		}
		return &export.Target{LUFS: set.LUFS, PeakDB: set.Peak}, nil
	}
	lufs, err := songmodel.Number(flag)
	if err != nil || lufs < songmodel.MinLUFS || lufs > songmodel.MaxLUFS {
		return nil, fmt.Errorf("-master takes a loudness from %d to %d LUFS, or off", songmodel.MinLUFS, songmodel.MaxLUFS)
	}
	t := &export.Target{LUFS: lufs, PeakDB: songmodel.DefaultPeakDB}
	if set != nil {
		t.PeakDB = set.Peak
	}
	return t, nil
}

// renderTo renders code through an engine into a file, in the format its
// ending asks for, mastered to target when there is one. errs is how many
// things Glicol refused.
func renderTo(e *engine.Engine, in, code, out string, secs float64, target *export.Target) (rep export.Report, plugs []export.PlugReport, errs int, err error) {
	return renderNoting(e, in, code, out, secs, target, nil)
}

// renderNoting is renderTo that also gives note every note the chains play,
// with the sample its block starts on.
func renderNoting(e *engine.Engine, in, code, out string, secs float64, target *export.Target, note func(int64, []engine.ChainNote)) (rep export.Report, plugs []export.PlugReport, errs int, err error) {
	return renderSaying(stderr, e, in, code, out, secs, target, note)
}

// renderSaying is a render that says what it has to on w; with out "" no
// file is written, and it is only measured.
func renderSaying(w io.Writer, e *engine.Engine, in, code, out string, secs float64, target *export.Target, note func(int64, []engine.ChainNote)) (rep export.Report, plugs []export.PlugReport, errs int, err error) {
	// the set's sound file (song.sound): its lines join the code, and its
	// mix and plug-in states go over the state file's. A file it names
	// that the library lacks stops the render: it would not sound as written.
	sound, serr := soundfile.For(paths.Expand(in))
	if serr != nil {
		return rep, nil, 0, fmt.Errorf("the set's sound file was not read: %w", serr)
	}
	if probs, missing := sound.Check(); len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(w, "susynth: "+filepath.Base(sound.Path)+":", p)
		}
		if missing {
			return rep, nil, 0, errors.New("the sound file names what the library does not have")
		}
	}
	written := code
	code = sound.Merge(code, mark())
	// a line past the set's own is the sound file's, and is said at its place there
	placed := func(ns []live.Note) []live.Note {
		for i, n := range ns {
			if at := sound.Where(written, mark(), n.Line); at > 0 {
				ns[i].Line, ns[i].Text = 0, fmt.Sprintf("%s: line %d: %s", filepath.Base(sound.Path), at, n.Text)
			}
		}
		return ns
	}
	closePlugins := openPlugins(w, e, paths.Expand(in), songOf(code).UsesPlugins(), sound)
	// the mix saved with the set (song.state): its master mixer, and where
	// each track's fader, mute and filter are
	mix, merr := songstate.StartMix(paths.Expand(in))
	if merr != nil {
		fmt.Fprintln(w, "susynth: the set's state was not read, so its mix is not used:", merr)
		mix = nil
	}
	if mix != nil {
		e.SetSnapshots(songstate.Snapshots(paths.Expand(in))) // for the set's // move … snapshot lines
	}
	if sound != nil {
		if mix == nil {
			mix = &songstate.Mix{}
		}
		mix.Master, mix.Tracks = sound.Mix(mix.Master, mix.Tracks)
	}
	if mix != nil && len(mix.Master)+len(mix.Tracks) > 0 {
		mix.Apply(e)
	}
	var ns []live.Note
	var tags export.Tags // what the set says it is
	tags.Title, tags.Artist, tags.Album = songOf(code).Tags()
	if out == "" {
		m := loudness.NewIntegrated()
		ns, err = live.RenderNotesIn(playing, e, paths.CacheDir(), code, secs, func(b []float32) error { m.Write(b); return nil }, note)
		return export.Report{LUFS: m.Integrated()}, closePlugins(), sayNotes(w, in, placed(ns)), err
	}
	ctx, done := stopped()
	defer done()
	rep, err = export.WriteTagged(ctx, paths.Expand(out), target, tags, func(write func([]float32) error) error {
		var rerr error
		ns, rerr = live.RenderNotesIn(playing, e, paths.CacheDir(), code, secs, write, note)
		if rerr == nil && slices.ContainsFunc(ns, func(n live.Note) bool { return n.Kind == "err" || n.Kind == "ask" }) {
			rerr = errNotPlayed // nothing is written, and a file already there stays
		}
		return rerr
	})
	plugs = closePlugins()
	if errs = sayNotes(w, in, placed(ns)); errors.Is(err, errNotPlayed) {
		err = nil // the notes have said why
	}
	return rep, plugs, errs, err
}

// errStopped ends a render that was stopped with Ctrl+C, by kill, or by
// its terminal being closed.
var errStopped = export.ErrStopped

// stopped is done when the program is told to stop: Ctrl+C, kill, or its
// terminal closed. A render watches it, and takes away what it has written.
// That takes it no time; where it has not ended three seconds on, it is
// held up by something, and the next Ctrl+C ends the program at once.
func stopped() (ctx context.Context, done func()) {
	ctx, done = signal.NotifyContext(context.Background(), export.Stops...)
	context.AfterFunc(ctx, func() { time.AfterFunc(3*time.Second, done) })
	return ctx, done
}

// untilStopped is write until the program is told to stop (stopped), and
// then an error, so that what was written so far is taken away.
func untilStopped(write func([]float32) error) (until func([]float32) error, done func()) {
	ctx, done := stopped()
	return func(b []float32) error {
		if ctx.Err() != nil {
			return errStopped
		}
		return write(b)
	}, done
}

// errNotPlayed ends a render of a set that does not play.
var errNotPlayed = errors.New("the set does not play")

// renderRaw writes Glicol's sound straight from its engine, with nothing of
// the mixer in the way: what Glicol alone gives for this code.
func renderRaw(in, code, out string, secs float64) int {
	bpm, ok := tempoOf(code)
	if !ok {
		bpm = live.DefaultBPM
	}
	vm, err := startEngine(code, bpm, paths.CacheDir())
	if err != nil {
		fmt.Fprintln(stderr, inWords("susynth: starting {Lang}:"), err)
		return 1
	}
	defer vm.Close()
	raw, ok := vm.(runner.Mixer)
	if !ok {
		fmt.Fprintln(stderr, "susynth: the engine of this set's language does not give its whole sound by itself, so there is nothing raw to write")
		return 1
	}
	absent, err := live.AddSamples(playing, vm.AddSample, code)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s\n", in, strings.ReplaceAll(err.Error(), "\n", "\n"+in+": "))
		return 1
	}
	for _, a := range absent {
		fmt.Fprintf(stderr, "warning: %s: %s\n", in, a)
	}
	if err := vm.Update(code); err != nil {
		sayRefused(in, code, err)
		return 1
	}
	w, err := export.Create(paths.Expand(out))
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	write, done := untilStopped(w.Write)
	defer done()
	block := make([]float32, 2*engine.SampleRate/100)
	frames := 0
	for left := int(secs * engine.SampleRate); left > 0 && err == nil; {
		frames += min(left, len(block)/2)
		n := min(left, len(block)/2)
		if err = raw.Mix(block[:2*n]); err == nil {
			err = write(block[:2*n])
		}
		left -= n
	}
	if err != nil {
		w.Discard()
	} else {
		err = w.Close()
	}
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s (%.1fs, %.0f bpm, raw)\n", out, float64(frames)/engine.SampleRate, bpm)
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
			fmt.Fprintf(stdout, "  %-6s %s: %s\n         %s, from github.com/%s\n", p.Name, p.Title, p.About, p.Licence, p.Repo)
			if p.Note != "" {
				fmt.Fprintf(stdout, "         note: %s\n", p.Note)
			}
		}
		fmt.Fprintln(stdout, "install one with: susynth samples install NAME")
		return 0
	case "install":
		if len(args) < 2 {
			fmt.Fprintln(stderr, "usage: susynth samples install NAME   (see: susynth samples packs)")
			return 2
		}
		p, ok := packs.Find(args[1])
		if !ok {
			fmt.Fprintf(stderr, "no pack called %q (see: susynth samples packs)\n", args[1])
			return 2
		}
		fmt.Fprintf(stdout, "%s: %s\nlicence: %s\n", p.Title, p.About, p.Licence)
		if p.Note != "" {
			fmt.Fprintln(stdout, "note:", p.Note)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		res, err := packs.Install(ctx, p, paths.SamplesDir(), func(s string) { fmt.Fprintln(stdout, " ", s) })
		if err != nil {
			fmt.Fprintln(stderr, "install failed:", err)
			fmt.Fprintln(stderr, "run the same command again to carry on; finished files are kept")
			return 1
		}
		if res.Other {
			fmt.Fprintf(stdout, "the other susynth has installed it, into %s\nlicence and credits: %s\nsee the banks with: susynth samples\n", paths.SamplesDir(), res.Licence)
			return 0
		}
		fmt.Fprintf(stdout, "installed %d files in %d banks into %s", res.Files, res.Banks, paths.SamplesDir())
		if res.Skipped > 0 {
			fmt.Fprintf(stdout, " (%d files over 32 MB skipped)", res.Skipped)
		}
		fmt.Fprintf(stdout, "\nlicence and credits: %s\nsee the banks with: susynth samples\n", res.Licence)
		return 0
	}
	fmt.Fprintf(stderr, "unknown samples command %q (try: susynth samples packs)\n", args[0])
	return 2
}

// linkWatch joins the Link session on the network and prints what it sees,
// to check that susynth and another Link program can find each other.
func linkWatch(args []string) int {
	fs := flag.NewFlagSet("link", flag.ExitOnError)
	bpm := fs.Float64("bpm", 0, "set the session's tempo once a peer is found")
	secs := fs.Float64("seconds", 0, "stop after this long (0: until Ctrl+C)")
	every := fs.Duration("every", 500*time.Millisecond, "how often to print")
	precise := fs.Bool("precise", false, "print the clock time and beat of each line in full, to compare two machines")
	fs.Parse(args)
	l, err := link.Start(link.Config{Log: func(s string) { fmt.Fprintln(stdout, s) }})
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	defer l.Stop()
	fmt.Fprintln(stdout, "peers   tempo     beat   in the bar (of 4)")
	begin, set := time.Now(), false
	for *secs <= 0 || time.Since(begin).Seconds() < *secs {
		time.Sleep(*every)
		st, now := l.State(), time.Now()
		beat := l.BeatAt(now)
		if *precise {
			fmt.Fprintf(stdout, "%d %.6f %d %.4f\n", now.UnixMicro(), beat, st.Peers, st.Tempo)
		} else {
			fmt.Fprintf(stdout, "%5d  %6.2f  %7.2f   %.2f\n", st.Peers, st.Tempo, beat, beat-4*math.Floor(beat/4))
		}
		if *bpm > 0 && !set && st.Peers > 0 {
			l.SetTempo(*bpm, now)
			set = true
		}
	}
	return 0
}

// view is `susynth view PAGE`: one page of a running susynth, in this
// terminal.
func view(args []string) int {
	fs := flag.NewFlagSet("view", flag.ExitOnError)
	to := fs.Int("to", 0, "the process number of the susynth to join (default: the newest)")
	socket := fs.String("socket", "", "the socket of the susynth to join (Alt+v gives it)")
	fs.Usage = func() { fmt.Fprint(stdout, usage) }
	page := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		page, args = args[0], args[1:]
	}
	fs.Parse(args)
	if page == "" {
		page = fs.Arg(0)
	}
	if page == "" {
		fmt.Fprintln(stderr, "susynth view: which page? tracks, roll, mixer, log, midi, chain, song or samples")
		return 2
	}
	if err := runView(page, *to, *socket); err != nil {
		fmt.Fprintln(stderr, "susynth view:", err)
		return 1
	}
	return 0
}

// openPlugins gives a render the plug-ins its chains play (// lead plays
// NAME), waiting for each block of theirs as a render can. Without them
// (no helper beside susynth, or a system they do not run on yet)
// Glicol's own sound plays. The caller closes what it returns, which says
// what each plug-in did.
func openPlugins(w io.Writer, e *engine.Engine, setFile string, wanted bool, sound *soundfile.File) func() []export.PlugReport {
	if !wanted {
		return func() []export.PlugReport { return nil }
	}
	var saved map[string]plughost.Saved
	if setFile != "" { // the plug-in sounds saved with the set
		var err error
		if saved, _, err = songstate.Plugins(setFile); err != nil {
			fmt.Fprintln(w, "susynth:", err)
		}
	}
	saved, _ = sound.Saved(saved) // Check has told of any that were not read
	done, err := export.Plugins(e, language, saved, inWords, func(text string) { fmt.Fprintln(w, "susynth:", text) })
	if err != nil {
		fmt.Fprintln(w, inWords("susynth: plug-ins cannot run here, so {Lang}'s own sound plays:"), err)
	}
	return done
}

// listPlugins lists the plug-ins this machine has, or one plug-in's
// controls. Plug-ins are looked at in the helper program, so one that
// crashes cannot take susynth down.
func listPlugins(args []string) int {
	s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true,
		Log: func(text string, warn bool) {
			if warn {
				fmt.Fprintln(stderr, "susynth:", text)
			}
		}})
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	defer s.Close()
	asJSON := len(args) > 0 && args[0] == "-json"
	short := len(args) > 0 && args[0] == "-short"
	match := ""
	if asJSON || short {
		args = args[1:]
	}
	if short && len(args) > 1 && args[0] == "-match" {
		match, args = strings.ToLower(args[1]), args[2:]
	}
	if len(args) > 0 {
		name := strings.Join(args, " ")
		effect := false
		if found, _ := s.Scan(); len(found) > 0 {
			if info, err := plughost.Resolve(found, plughost.BaseName(name)); err == nil && info.Kind == plugin.Effect {
				s.WantFX(name)
				effect = true
			}
		}
		if !effect {
			s.Want(name)
		}
		if s.Status(name) != plugin.Ready {
			return 1
		}
		info, _ := s.Info(name)
		ps := s.Params(name)
		if short {
			presets, _ := s.Presets(name)
			fmt.Fprint(stdout, shortPlugin(info, ps, presets, match))
			return 0
		}
		if asJSON { // for a script: its controls and its presets
			presets, _ := s.Presets(name)
			b, _ := json.MarshalIndent(struct {
				Name     string          `json:"name"`
				Vendor   string          `json:"vendor"`
				Format   string          `json:"format"`
				Effect   bool            `json:"effect"`
				Controls []plugin.Param  `json:"controls"`
				Presets  []plugin.Preset `json:"presets"`
			}{info.Name, info.Vendor, info.Format, info.Kind == plugin.Effect, ps, presets}, "", "  ")
			fmt.Fprintln(jsonOut, string(b))
			return 0
		}
		fmt.Fprintf(stdout, "%s (%s, %s) has %d controls; the Plug-ins page sets them, and a learnt MIDI knob\n", info.Name, info.Vendor, info.Format, len(ps))
		if info.Kind == plugin.Effect {
			fmt.Fprintf(stdout, inWords("It is an effect: a comment such as {//} lead through %s puts a {part}'s sound through it\n"), info.Name)
		} else {
			fmt.Fprintf(stdout, inWords("A comment such as {//} lead plays %s plays a {part}'s notes on it\n"), info.Name)
		}
		fmt.Fprintf(stdout, "  %-40s %12s %12s %12s\n", "name", "from", "to", "starts at")
		for _, p := range ps {
			fmt.Fprintf(stdout, "  %-40s %12.6g %12.6g %12.6g\n", p.Name, p.Min, p.Max, p.Default)
		}
		if presets, _ := s.Presets(name); len(presets) > 0 {
			fmt.Fprintf(stdout, inWords("\n%d presets. Load one with {//} lead plays %s preset NAME (part of a name will do)\n"), len(presets), info.Name)
			for _, p := range presets {
				fmt.Fprintln(stdout, "  "+p.Name)
			}
		} else {
			fmt.Fprintf(stdout, inWords("\nIt lists no presets. {//} lead plays %s preset FILE loads a preset file, if it can read one;\nits sound is also kept with a set when the set is saved.\n"), info.Name)
		}
		return 0
	}
	found, err := s.Scan()
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
	}
	if short {
		fmt.Fprint(stdout, shortPlugins(found, match))
		return 0
	}
	if asJSON {
		b, _ := json.MarshalIndent(found, "", "  ")
		fmt.Fprintln(jsonOut, string(b))
		return 0
	}
	for _, i := range found {
		fmt.Fprintf(stdout, "  %-28s %-10s %-11s %s\n      %s  (%s)\n", i.Name, i.Format, i.Kind, i.Vendor, i.Path, i.ID)
	}
	if len(found) == 0 {
		fmt.Fprintln(stdout, "no plug-ins found; CLAP plug-ins go in ~/.clap or /usr/lib/clap (or a folder in CLAP_PATH), VST3 in ~/.vst3 or /usr/lib/vst3 (or VST3_PATH)")
	} else {
		fmt.Fprintln(stdout, inWords("\nsusynth plugins \"name\" lists a plug-in's controls; {//} lead plays NAME plays one from a {part}"))
	}
	if err != nil {
		return 1
	}
	return 0
}

// instrumentsCmd lists, installs and removes the free SFZ instruments a
// chain can play on the built-in player (// keys plays sfz piano).
func instrumentsCmd(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(stdout, "Free SFZ instruments. Install one and play it by name:")
		fmt.Fprintln(stdout)
		for _, i := range instruments.Catalogue {
			mark := "  "
			if _, ok := i.Path(); ok {
				mark = "✓ "
			}
			fmt.Fprintf(stdout, "%s%-11s %s: %s\n", mark, i.Name, i.Title, i.About)
			fmt.Fprintf(stdout, "              %s · %s · %s\n", i.Size, i.Licence, i.Credit)
		}
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "  susynth instruments install piano   fetch it (✓ marks those installed)")
		fmt.Fprintln(stdout, inWords("  {//} keys plays sfz piano                    then a {part} called keys plays it, from code"))
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "They are kept in "+instruments.Dir())
		return 0
	}
	if len(args) < 2 || (args[0] != "install" && args[0] != "remove") {
		fmt.Fprintln(stderr, "usage: susynth instruments [install NAME… | remove NAME…]")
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
			fmt.Fprintf(stderr, "susynth: there is no instrument %q; susynth instruments lists them\n", name)
			return 1
		}
		list = append(list, i)
	}
	code := 0
	for _, i := range list {
		if args[0] == "remove" {
			if err := instruments.Remove(i); err != nil {
				fmt.Fprintln(stderr, "susynth:", err)
				code = 1
				continue
			}
			fmt.Fprintln(stdout, "removed", i.Name)
			continue
		}
		if _, ok := i.Path(); ok {
			fmt.Fprintf(stdout, "%s is installed already\n", i.Name)
			continue
		}
		fmt.Fprintf(stdout, "fetching %s (%s, about %s)…\n", i.Name, i.Title, i.Size)
		last := time.Now()
		instruments.Waiting = func() { fmt.Fprintln(stdout, "  another susynth is installing: waiting for it") }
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
			fmt.Fprintf(stderr, "susynth: %s: %v\n", i.Name, err)
			code = 1
			continue
		}
		fmt.Fprintf(stdout, inWords("installed %s: {//} keys plays sfz %s   (%s; %s)\n"), i.Name, i.Name, i.Licence, i.Credit)
	}
	return code
}

// listenSeconds is how long check -listen plays each set.
const listenSeconds = 4.0

// silent plays code for listenSeconds and says whether nothing was heard, and
// what went wrong as it played. An error is why it did not play for so long.
func silent(code string) (bool, []live.Note, error) {
	var peak float32
	ns, err := live.RenderIn(playing, engine.New(), paths.CacheDir(), code, listenSeconds, func(b []float32) error {
		for _, x := range b {
			peak = max(peak, x, -x)
		}
		return nil
	})
	if err != nil {
		return false, asItPlayed(ns), err
	}
	return peak < 1e-3, asItPlayed(ns), nil
}
