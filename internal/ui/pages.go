package ui

import (
	"encoding/binary"
	txt "github.com/CurtisD4q/min-base/text"
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/min-media/flac"
	"io"
	"slices"

	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/instruments"
	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/synth"
)

type page int

const (
	pagePlay page = iota
	pageSets
	pageRecs
	pageSounds
	pageSettings
	pageHelp
	pagePerform
	pageMixer
	pageTracks
	pageRoll
	pagePlugins
	pageMidi
	numPages // the pages there are
)

var pageNames = [numPages]string{"Play", "Sets", "Recordings", "Sounds", "Settings", "Help", "Perform", "Mixer", "Tracks", "Piano roll", "Plug-ins", "MIDI"}

// pageStep reports +1 or -1 for a next/previous page key, otherwise 0.
// Alt+f / Alt+b (and Alt+f / Alt+b) are the pair to use: f and b are
// unshifted on Latin keyboards, and a terminal sends Alt+letter as ESC
// plus that letter. Alt+] / Alt+[ and Alt+M are older aliases (Alt+m opens
// the pages pop-up). Alt+[ never arrives; ESC [ starts a cursor sequence.
func pageStep(r rune) int {
	switch r {
	case 'f', 'F', ']':
		return 1
	case 'b', 'B', '[', 'M':
		return -1
	default:
		return 0
	}
}

type setInfo struct {
	name          string
	mod           time.Time
	lines, tracks int
}

type recInfo struct {
	name, path string
	mod        time.Time
	size       int64
	dur        time.Duration
}

type pageState struct {
	sel, top int
	sets     []setInfo
	recs     []recInfo
	armed    string          // item armed for deletion (press d twice)
	closed   map[string]bool // Sounds groups that are folded up
	preview  setPreview      // the set shown in the Details box

	// the Mixer page: the strip under the cursor (the master's is one past
	// the last loop's), whether the cursor is in the master's controls
	// (sel is then which), and whether the strips stand side by side
	strip  int
	master bool
	wide   bool
	slim   bool // side by side, drawn close for a narrow screen

	// the Plug-ins page: the table the cursor is in, the plug-in whose
	// controls are open ("" for the lists), what is searched for, and the
	// controls' rows as last made
	table   string
	plug    string
	find    string
	presets bool       // the plug-in's presets are shown, not its controls
	noFace  bool       // a plug-in's knobs and curves are hidden (v)
	curve   bool       // a plug-in's curve is held: the arrows move its handle
	handle  int        // and which handle
	meters  liveMeters // its meters as last drawn
	plugAt  int        // in the pane: the plug-in whose controls are open, to go back to
	col     int        // a plug-in's controls: the column the cursor is in, in a grid or a row of two
	gcol    int        // the first column shown of a grid too wide to show whole
	spage   int        // which page of the Play strip is shown
	pw, ph  int        // the size the controls were last drawn at
}

// stepPage moves from a page by step, wrapping around the ends.
// from is the page the step counts from.
func (a *App) stepPage(from page, step int) {
	n := int(numPages)
	i := (int(from) + step) % n
	if i < 0 {
		i += n
	}
	a.gotoPage(page(i))
}

func (a *App) refreshSets() {
	a.ps.sets = nil
	ents, _ := os.ReadDir(paths.SetsDir())
	for _, e := range ents {
		name, ok := strings.CutSuffix(e.Name(), ".glicol") // as ^S saves them
		if !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		si := setInfo{name: name, mod: info.ModTime()}
		if b, err := os.ReadFile(filepath.Join(paths.SetsDir(), e.Name())); err == nil {
			si.lines = strings.Count(string(b), "\n")
			si.tracks = len(glicol.Heard(string(b)))
		}
		a.ps.sets = append(a.ps.sets, si)
	}
	sort.Slice(a.ps.sets, func(i, j int) bool { return a.ps.sets[i].mod.After(a.ps.sets[j].mod) })
}

// soundLength is how long the sound in a recording is, by its header: a
// WAV's bytes a second (the program's own are 24-bit, six bytes a frame),
// a FLAC's count of frames. 0 for what does not say (an MP3, a MIDI file).
func soundLength(path string, size int64) time.Duration {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		if size <= 44 || n < 44 {
			return 0
		}
		rate := int64(6 * engine.SampleRate)
		if r := int64(binary.LittleEndian.Uint32(head[28:])); string(head[:4]) == "RIFF" && r > 0 {
			rate = r
		}
		return time.Duration(float64(size-44) / float64(rate) * float64(time.Second))
	case ".flac":
		if in, err := flac.ReadInfo(head); err == nil && in.Rate > 0 {
			return time.Duration(float64(in.Frames) / float64(in.Rate) * float64(time.Second))
		}
	}
	return 0
}

func (a *App) refreshRecs() {
	a.ps.recs = nil
	ents, _ := os.ReadDir(paths.RecordingsDir())
	for _, e := range ents {
		if !slices.Contains([]string{".wav", ".flac", ".mp3", ".mid"}, strings.ToLower(filepath.Ext(e.Name()))) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		r := recInfo{name: e.Name(), path: filepath.Join(paths.RecordingsDir(), e.Name()), mod: info.ModTime(), size: info.Size()}
		r.dur = soundLength(r.path, r.size)
		a.ps.recs = append(a.ps.recs, r)
	}
	sort.Slice(a.ps.recs, func(i, j int) bool { return a.ps.recs[i].mod.After(a.ps.recs[j].mod) })
}

// ---- sounds reference ------------------------------------------------------------

type soundItem struct {
	name, group, desc, example string
	plug                       string // a plug-in instrument: Enter plays a note on it
	preset                     bool   // a whole sound, a few chains: its example is its code
	own                        bool   // a preset of the person's, which x deletes
	missing                    string // why its example cannot play here ("": it can)
}

// glicolNodes is the Sounds page: Glicol's nodes, each with an example
// that plays as it is (the tests run every one).
var glicolNodes = []struct{ group, name, desc, example string }{
	{"Oscillators", "sin", "a sine wave; its number is the pitch in Hz, or a ~chain", "tone: sin 440 >> mul 0.2"},
	{"Oscillators", "saw", "a sawtooth wave, bright and buzzy", "buzz: saw 110 >> lpf 800.0 1.0 >> mul 0.15"},
	{"Oscillators", "squ", "a square wave, hollow", "hollow: squ 220 >> lpf 1200.0 1.0 >> mul 0.1"},
	{"Oscillators", "tri", "a triangle wave, soft", "soft: tri 330 >> mul 0.2"},
	{"Oscillators", "noise", "white noise; its number is the seed", "air: noise 42 >> hpf 6000.0 1.0 >> mul 0.05"},
	{"Oscillators", "imp", "a click, this many times a second", "tick: imp 4 >> mul 0.5"},
	{"Sequences", "seq", "one bar of steps: MIDI notes and _ rests; _60 shares a step between a rest and 60", "melody: seq 60 _ 67 _ 70 _ 67 _ >> sawsynth 0.01 0.2 >> mul 0.2"},
	{"Sequences", "choose", "picks one of its notes each time a seq plays ~a; a note twice is twice as likely", "random: seq ~a ~a _ ~a >> squsynth 0.01 0.1 >> mul 0.15\n~a: choose 60 63 67 70"},
	{"Sequences", "speed", "plays a seq faster: 2.0 is two bars in one", "fast: speed 2.0 >> seq 60 _ 67 _ >> trisynth 0.01 0.1 >> mul 0.2"},
	{"Synths", "sawsynth", "a saw note for each step of a seq; attack and decay in seconds", "pluck: seq 48 _ 55 _ >> sawsynth 0.01 0.3 >> lpf 900.0 1.0 >> mul 0.2"},
	{"Synths", "squsynth", "a square note for each step of a seq", "beep: seq 72 _ 79 _ >> squsynth 0.005 0.15 >> mul 0.12"},
	{"Synths", "psynth", "a saw note at places in the bar, with no seq: each is where (0 up to 1) and the MIDI note, with commas between", "arp: psynth `0.0 60, 0.25 63, 0.5 67, 0.75 72` >> mul 2.0"},
	{"Synths", "trisynth", "a triangle note for each step of a seq", "flute: seq 67 _ 69 71 >> trisynth 0.05 0.4 >> mul 0.2"},
	{"Drums", "bd", "a kick drum for each step of a seq; its number is the decay in seconds", "kick: seq 60 60 60 60 >> bd 0.3 >> mul 0.5"},
	{"Drums", "sn", "a snare for each step of a seq", "snare: seq _ 60 _ 60 >> sn 0.15 >> mul 0.4"},
	{"Drums", "hh", "a hi-hat for each step of a seq", "hat: seq 60 60 60 60 60 60 60 60 >> hh 0.03 >> mul 0.3"},
	{"Effects", "lpf", "low-pass filter: cutoff in Hz (or a ~chain), then Q", "sweep: saw 110 >> lpf ~cut 2.0 >> mul 0.15\n~cut: sin 0.25 >> mul 600 >> add 900"},
	{"Effects", "hpf", "high-pass filter: cutoff in Hz, then Q", "thin: noise 42 >> hpf 5000.0 1.0 >> mul 0.05"},
	{"Effects", "meta", "a node you write, as a Rhai script between backticks: fill output (128 samples a block); input is what comes in, phase, sr and a-z keep their values", "tone: meta `\n    output.pad(128, 0.0);\n    for i in 0..128 {\n        output[i] = sin(2*PI()*phase);\n        phase += 330.0 / sr;\n    };\n    while phase > 1.0 { phase -= 1.0 };\n    output\n` >> mul 0.15"},
	{"Effects", "reverb", "Freeverb: dampening, room size, width, wet and dry, each 0 to 1", "hall: seq 60 _ 67 _ >> sawsynth 0.01 0.1 >> mul 0.3 >> reverb 0.5 0.8 1.0 0.3 0.7"},
	{"Effects", "expr", "arithmetic on each sample, between backticks: in is the input; sin(), max(), min(), abs() and the like work", "soft: saw 110 >> expr `max(-0.2, min(0.2, in * 4))`"},
	{"Effects", "eval", "as expr, with lines that keep a value (name := arithmetic;) before the last, which is the sound; phase counts samples, sr is the rate", "tone: eval `w := 2 * pi() * 330 / sr; sin(w * phase) * 0.1`"},
	{"Effects", "plate", "plate reverb; its number is how much", "room: seq 60 _ 67 _ >> squsynth 0.01 0.1 >> mul 0.15 >> plate 0.3"},
	{"Effects", "delayms", "delays a chain by milliseconds; mix it with the chain for an echo", "echo: mix ~dry ~wet >> mul 0.2\n~dry: seq 60 _ _ _ >> sawsynth 0.01 0.1\n~wet: ~dry >> delayms 375 >> mul 0.4"},
	{"Effects", "envperc", "a percussive envelope, attack and decay, started by each click", "pulse: sin 220 >> mul ~env\n~env: imp 2 >> envperc 0.01 0.3"},
	{"Mixing", "mul", "multiplies: a level, or a ~chain to change it", "tremolo: sin 440 >> mul ~lfo\n~lfo: sin 4 >> mul 0.1 >> add 0.15"},
	{"Mixing", "add", "adds a number: with mul, it moves a ~chain into a range", "vibrato: sin ~f >> mul 0.2\n~f: sin 5 >> mul 6 >> add 440"},
	{"Mixing", "pan", "stereo place, -1 left to 1 right: a number (pan 0.3) or a ~chain that moves it", "wide: sin 330 >> mul 0.2 >> pan ~p\n~p: sin 0.3"},
	{"Mixing", "sig", "a steady number, as a chain", "left: sin 330 >> mul 0.2 >> pan ~p\n~p: sig -0.7"},
	{"Mixing", "mix", "adds ~chains together", "both: mix ~a ~b >> mul 0.1\n~a: sin 220\n~b: sin 330"},
	{"Sequences", "sp", "plays a sample for each step of a seq: \\name (the Samples group lists them)", "beat: seq 60 _ 60 60 >> sp \\808bd >> mul 0.8"},
	{"Sequences", "psampler", "samples at times in the bar: \\name@0.5 is halfway through; the number after is the bars it takes", "pat: psampler \"\\808bd@0 \\808sd@0.5 \\808bd@0.75\"(1) >> mul 0.6"},
	{"Sequences", "pattern", "a number that changes at times in the bar, for any node that takes a number: \"220@0 330@0.5\"(1)", "steps: sin ~f >> mul 0.2\n~f: sig \"220@0 330@0.25 440@0.5 330@0.75\"(1)"},
	{"Sequences", "arrange", "plays chains in turn, so many bars each, then from the top", "parts: arrange ~a 1 ~b 1 >> mul 0.2 >> pan ~p\n~p: sig 0\n~a: sin 220\n~b: sin 330"},
	{"Effects", "onepole", "a gentle low-pass: near 1 is darker", "dark: noise 7 >> onepole 0.98 >> mul 0.4"},
	{"Effects", "apfmsgain", "an all-pass filter: delay in milliseconds, then gain; smears and colours", "smear: seq 60 _ _ _ >> sawsynth 0.005 0.1 >> apfmsgain 23.0 0.7 >> mul 0.2 >> pan ~p\n~p: sig 0"},
	{"Effects", "delayn", "delays a chain by a number of samples (48000 is a second)", "slap: mix ~d ~e >> mul 0.4\n~d: seq 60 _ _ _ >> sawsynth 0.005 0.1\n~e: ~d >> delayn 4800 >> mul 0.5"},
	{"Effects", "adsr", "attack, decay, sustain level and release, held while its input is above 0", "swell: saw 220 >> lpf 1500.0 1.0 >> mul ~env >> mul 0.2\n~env: squ 0.5 >> adsr 0.2 0.2 0.5 0.3"},
	{"Mixing", "balance", "two ~chains as left and right", "wide: balance ~l ~r >> mul 0.2\n~l: sin 220\n~r: sin 330"},
	{"Built-in effects", "reverb", "a room around the sound: room size, damp, and mix", "// keys through reverb room 0.8 mix 0.5\nkeys: seq 60 _ 64 _ 67 _ _ _ >> trisynth 0.01 0.4 >> mul 0.3"},
	{"Built-in effects", "echo", "repeats: phase (beats between them), decay, mix", "// lead through echo phase 0.375 decay 4 mix 0.4\nlead: seq 72 _ _ _ 79 _ _ _ >> squsynth 0.005 0.1 >> mul 0.15"},
	{"Built-in effects", "ping_pong", "an echo that goes left and right: phase, feedback", "// pluck through ping_pong phase 0.25 feedback 0.6\npluck: seq 67 _ _ _ _ _ _ _ >> sawsynth 0.005 0.15 >> lpf 1500.0 1.0 >> mul 0.2"},
	{"Built-in effects", "distortion", "grit: distort, 0 to 1", "// bass through distortion distort 0.8\nbass: seq 36 _ 36 _ 39 _ 34 _ >> sawsynth 0.01 0.2 >> mul 0.25"},
	{"Built-in effects", "bitcrusher", "fewer bits and a lower sample rate: bits, sample_rate", "// beat through bitcrusher bits 6 sample_rate 8000\nbeat: seq 60 _ 60 60 >> sp \\808bd >> mul 0.6"},
	{"Built-in effects", "flanger", "a sweeping comb: phase, depth, feedback", "// pad through flanger phase 4 depth 5\npad: saw 110 >> lpf 1200.0 1.0 >> mul 0.12"},
	{"Built-in effects", "filter", "a low cut and a high cut for any sound, after its other effects too: low_cut and high_cut in Hz, res from 0 to 1", "// bass through filter low_cut 40 high_cut 400 res 0.3\nbass: saw 55 >> mul 0.2"},
	{"Built-in effects", "pan", "where a chain sits, whatever plays it: pan from -1 (left) to 1 (right)", "// keys through pan pan -0.4\nkeys: seq 60 _ 67 _ >> trisynth 0.01 0.3 >> mul 0.3"},
	{"Built-in effects", "wobble", "a filter that opens and closes in time: phase, cutoff_min and cutoff_max in Hz", "// bass through wobble phase 0.5 cutoff_min 200 cutoff_max 2000\nbass: saw 55 >> mul 0.2"},
	{"Built-in effects", "slicer", "chops the sound on and off in time: phase, wave", "// pad through slicer phase 0.25\npad: saw 220 >> lpf 1500.0 1.0 >> mul 0.12"},
	{"Built-in effects", "tremolo", "the level rising and falling: phase, depth", "// organ through tremolo phase 0.5 depth 0.8\norgan: sin 330 >> mul 0.25"},
	{"Built-in effects", "compressor", "evens the level out: threshold, slope_above, clamp_time, relax_time; sidechain CHAIN listens to another chain", "// pad through compressor sidechain kick threshold 0.02 slope_above 0.1\nkick: seq 60 60 60 60 >> bd 0.2 >> mul 0.6\npad: saw 110 >> lpf 800.0 1.0 >> mul 0.2"},
	{"Built-in effects", "ring_mod", "a metallic tone: freq in Hz", "// bell through ring_mod freq 600\nbell: seq 72 _ _ _ >> trisynth 0.01 0.5 >> mul 0.2"},
	{"Built-in effects", "krush", "a squashed, filtered drive: gain, cutoff in Hz", "// beat through krush gain 5 cutoff 2000\nbeat: seq 60 _ 60 _ >> sp \\808bd >> mul 0.5"},
	{"Built-in effects", "octaver", "adds octaves below the sound", "// lead through octaver\nlead: seq 72 _ 74 _ >> squsynth 0.01 0.15 >> mul 0.15"},
	{"Built-in effects", "gverb", "a large hall: room size in metres, release (beats), damp", "// pad through gverb room 20 release 3 mix 0.4\npad: seq 60 _ _ _ 67 _ _ _ >> trisynth 0.01 0.3 >> mul 0.25"},
	{"Built-in effects", "bpf", "keeps a band around centre (Hz); res narrows it", "// noise through bpf centre 1200 res 0.8\nnoise: noise 3 >> mul 0.3"},
	{"Built-in effects", "band_eq", "turns a band up or down: freq in Hz, db, res", "// pad through band_eq freq 800 db 6\npad: saw 110 >> lpf 2000.0 1.0 >> mul 0.12"},
	{"Built-in effects", "eq", "five bands: low_shelf, low, mid, high, high_shelf (-1 to 1), each at its _freq in Hz", "// mix through eq low 0.4 mid -0.3 mid_freq 1000\nmix: saw 110 >> mul 0.12"},
	{"Built-in effects", "panslicer", "chops the sound from side to side in time: phase", "// keys through panslicer phase 0.25\nkeys: saw 220 >> lpf 1500.0 1.0 >> mul 0.12"},
	{"Built-in effects", "tanh", "soft, warm clipping: krunch", "// bass through tanh krunch 8\nbass: seq 36 _ 36 _ >> sawsynth 0.01 0.3 >> mul 0.3"},
	{"Built-in effects", "vowel", "a voice's formants on any sound: vowel_sound 1 to 5 (a e i o u), voice 0 to 4 (soprano, alto, counter-tenor, tenor, bass)", "// pad through vowel vowel_sound 3\npad: saw 110 >> mul 0.2"},
	{"Built-in effects", "whammy", "a rough, quick pitch shifter: transpose in semitones", "// lead through whammy transpose 12\nlead: seq 60 _ 64 _ >> squsynth 0.01 0.2 >> mul 0.15"},
	{"Built-in effects", "autotuner", "pulls the pitch to note (a MIDI note, as in a seq)", "// voice through autotuner note 60\nvoice: saw 255 >> lpf 1500.0 1.0 >> mul 0.15"},
	{"Built-in effects", "normaliser", "brings the sound to level (0 to 1)", "// quiet through normaliser level 0.5\nquiet: sin 330 >> mul 0.05"},
	{"Built-in effects", "pitch_shift", "moves the pitch: pitch in semitones", "// voice through pitch_shift pitch 7\nvoice: seq 60 _ 62 _ >> trisynth 0.01 0.3 >> mul 0.2"},
	{"Buses and ducking", "bus", "an effect chains share, on a track of its own: // bus NAME EFFECT [options], or // bus NAME through PLUG-IN", "// bus space reverb room 0.9\n// keys sends 0.4 to space\n// beat sends 0.2 to space\nkeys: seq 60 _ 67 _ _ _ 64 _ >> trisynth 0.01 0.3 >> mul 0.25\nbeat: seq 60 _ _ 60 >> sp \\808bd >> mul 0.5"},
	{"Buses and ducking", "sends", "// CHAIN sends LEVEL to BUS: a share of the chain's sound, as its fader leaves it, goes to the bus", "// bus hall reverb room 1\n// lead sends 0.5 to hall\nlead: seq 72 _ _ 76 _ _ 79 _ >> squsynth 0.005 0.1 >> mul 0.15"},
	{"Buses and ducking", "ducks", "// CHAIN ducks under OTHER [amount] [release SECONDS]: turned down each time the other plays", "// pad ducks under kick 0.8 release 0.3\nkick: seq 60 60 60 60 >> bd 0.2 >> mul 0.6\npad: saw 110 >> lpf 900.0 1.0 >> mul 0.2"},
}

// sounds lists everything on the Sounds page, in group order.
func (a *App) sounds() []soundItem {
	out := presetItems()
	for _, n := range glicolNodes {
		out = append(out, soundItem{name: n.name, group: n.group, desc: n.desc, example: n.example})
	}
	for _, name := range synth.BuiltinSamples() {
		out = append(out, soundItem{name: name, group: "Samples", desc: sampleDesc(name),
			example: sampleChain(name) + ": seq 60 _ _ _ >> sp \\" + name + " >> mul 0.8"})
	}
	for _, p := range synth.SampleAliases() {
		out = append(out, soundItem{name: p[0], group: "Aliases", desc: "\\" + p[0] + " is not one of Glicol's samples: \\" + p[1] + " plays",
			example: sampleChain("glicol_"+p[0]) + ": seq 60 _ _ _ >> sp \\" + p[0] + " >> mul 0.8"})
	}
	for _, in := range instruments.Catalogue {
		desc := in.Title + ": " + in.About
		missing := ""
		if _, ok := in.Path(); !ok {
			desc += " · not installed: susynth-glicol instruments install " + in.Name + " (" + in.Size + ")"
			missing = in.Name + " is not installed: susynth-glicol instruments install " + in.Name + " fetches it (" + in.Size + ")"
		}
		notes := "seq 48 _ 55 _ 60 _ 64 _ >> sawsynth 0.01 0.5"
		if in.Name == "drums" { // General MIDI's keys: kick, hat, snare
			notes = "seq 36 42 38 42 >> sawsynth 0.001 0.2"
		}
		out = append(out, soundItem{name: in.Name, group: "Instruments", desc: desc, missing: missing,
			example: "// " + sampleChain(in.Name) + " plays sfz " + in.Name + "\n" + sampleChain(in.Name) + ": " + notes + " >> mul 0.5"})
	}
	out = append(out,
		soundItem{name: "voice", group: "Instruments", desc: "the built-in singer: vowels in turn, one a note (ah eh ee oh oo); soprano, alto, countertenor, tenor or bass, or each note's own",
			example: "// lead plays voice ah oh ee\nlead: seq 62 _ 65 _ 67 _ _ _ >> sawsynth 0.05 0.5 >> mul 0.5"},
		soundItem{name: "voice choir", group: "Instruments", desc: "four built-in singers a little apart, left to right: oohs and aahs",
			example: "// pad plays voice choir oo\npad: speed 0.25 >> seq 50 46 48 45 >> sawsynth 0.3 2.6 >> mul 0.5"})
	out = append(out,
		soundItem{name: "tone", group: "Instruments", desc: "a plain synth that holds its notes: sine, triangle, square, saw or noise; attack and decay in ms, detune in cents",
			example: "// bass plays tone sine attack 5\n// bass len 0.9\nbass: seq 36 _ 36 43 >> sawsynth 0.01 0.3 >> mul 0.5"},
		soundItem{name: "tone bell", group: "Instruments", desc: "a struck bell, bright at first and pure after: decay in ms",
			example: "// lead plays tone bell decay 1200\nlead: seq 72 _ 75 _ 79 _ _ _ >> sawsynth 0.01 0.5 >> mul 0.5"})
	if a.plugs != nil {
		for _, pl := range a.plugs.Found() {
			desc := strings.ToUpper(pl.Format) + " · " + pl.Vendor
			if pl.Kind == plugin.Effect {
				desc = "an effect · " + desc
			}
			switch a.plugs.Status(pl.Name) {
			case plugin.Ready:
				desc += " · loaded"
			case plugin.Pending:
				desc += " · loading"
			}
			out = append(out, soundItem{name: pl.Name, group: "Plug-ins", desc: desc, plug: pl.Name,
				example: plugExample(a.plugChainName(pl.Name), pl.Kind == plugin.Effect, pl.Name, "")})
		}
	}
	for _, b := range synth.Banks() {
		desc := fmt.Sprintf("%s, %.1fs — \\%s is the first, \\%s_1 the second", txt.Count(len(b.Samples), "file"), b.Seconds(), b.Name, b.Name)
		out = append(out, soundItem{name: b.Name, group: "Sample banks", desc: desc,
			example: sampleChain(b.Name) + ": seq 60 _ _ _ >> sp \\" + b.Name + " >> mul 0.8"})
	}
	return out
}

// sampleDesc says how long a sample is.
func sampleDesc(name string) string {
	if secs, ok := synth.SampleSeconds(name); ok {
		return fmt.Sprintf("Glicol's sample, %.2fs", secs)
	}
	return "Glicol's sample"
}

// sampleChain is a chain name for a sample's example: Glicol's names are
// lower case letters, digits and _.
func sampleChain(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9' && b.Len() > 0, r == '_' && b.Len() > 0:
			b.WriteRune(r)
		case b.Len() > 0:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "sample"
	}
	return b.String()
}

// soundGroups orders the Sounds page's drop-downs.
var soundGroups = []struct{ name, blurb string }{
	{groupPresets, "whole sounds ready to play: basses, leads, pads, keys and drums, each a few lines of Glicol to put in your set and change"},
	{groupOwnPresets, "sounds you saved: Alt+Z in the code saves the cursor's chain, with the chains it uses · x deletes one"},
	{"Oscillators", "the sound itself: a wave at a pitch in Hz"},
	{"Sequences", "notes in time: a seq plays one bar of steps"},
	{"Synths", "after a seq: a note for each step"},
	{"Drums", "after a seq: a drum for each step"},
	{"Effects", "after a sound: filters, reverb, delays, envelopes (reverb, expr and psynth play here, though Glicol 0.13.4 itself fails on them)"},
	{"Mixing", "levels, stereo, and chains that move other chains"},
	{"Built-in effects", "susynth-glicol's effects, for what Glicol has no node for, put on a chain by a comment: // CHAIN through EFFECT option value … (times in beats, frequencies in Hz)"},
	{"Buses and ducking", "effects chains share, and chains turned down as others play, by comments"},
	{"Samples", "Glicol's own samples, the ones glicol.org loads, played with sp \\name after a seq"},
	{"Aliases", "names that code asks for and Glicol's set lacks, each playing the sample it means (\\808hh plays \\808ch); a bank of the same name in your samples folder plays instead"},
	{"Instruments", "free sampled instruments for the built-in player: // keys plays sfz NAME · susynth-glicol instruments install NAME fetches one · and the built-in singer: // lead plays voice ah oo"},
	{"Plug-ins", "CLAP and VST3 plug-ins on this computer: // lead plays NAME, or // lead through NAME for an effect · the Plug-ins page has their controls"},
	{"Sample banks", "your WAV folders in the samples folder: \\bank, or \\bank_2 for its third file"},
}

func groupOf(it soundItem) string { return it.group }

func blurbOf(g string) string {
	for _, x := range soundGroups {
		if x.name == g {
			return x.blurb
		}
	}
	return ""
}

// soundRow is one line of the Sounds page: a group header or a sound.
type soundRow struct {
	header bool
	group  string
	count  int
	item   soundItem
}

// soundRows is what is on screen: every group's header, then its sounds
// unless the group is folded up.
func (a *App) soundRows() []soundRow {
	list := a.sounds()
	var out []soundRow
	for _, g := range soundGroups {
		var items []soundItem
		for _, it := range list {
			if groupOf(it) == g.name {
				items = append(items, it)
			}
		}
		out = append(out, soundRow{header: true, group: g.name, count: len(items)})
		if a.ps.closed[g.name] {
			continue
		}
		for _, it := range items {
			out = append(out, soundRow{group: g.name, item: it})
		}
	}
	return out
}

func (a *App) toggleGroup(g string, open bool) {
	if a.ps.closed == nil {
		a.ps.closed = map[string]bool{}
	}
	a.ps.closed[g] = !open
}

// ---- keys ---------------------------------------------------------------------

func moveSel(sel, n int, k key) int {
	switch k.kind {
	case kUp:
		sel--
	case kDown:
		sel++
	case kPgUp:
		sel -= 10
	case kPgDn:
		sel += 10
	case kHome:
		sel = 0
	case kEnd:
		sel = n - 1
	}
	if sel >= n {
		sel = n - 1
	}
	if sel < 0 {
		sel = 0
	}
	return sel
}

// insertExample adds a sound's example to the end of the set and goes to
// the Play page to run it.
func (a *App) insertExample(it soundItem) {
	if it.preset {
		a.insertSound(it)
		return
	}
	r := a.rewriting()
	r.Append(true, it.example)
	a.rewrite("", r)
	a.say("inserted at the end of the set — Alt+Enter plays it", false)
	a.gotoPage(pagePlay)
}

// sure asks before deleting name: a Mint pop-up, or, with no screen to
// show one on (the tests), a second press of the same key.
func (a *App) sure(armed, name, question, again string) bool {
	if a.inMint {
		return mint.Confirm(question, "It cannot be brought back.")
	}
	if armed != name {
		a.ps.armed = name
		a.say(again, true)
		return false
	}
	return true
}

func (a *App) pageKey(k key) {
	armed := a.ps.armed
	a.ps.armed = ""
	if a.page == pagePlugins && a.ps.plug != "" {
		a.plugKey(k) // Esc goes back from a plug-in's controls to the lists
		return
	}
	if k.kind == kEsc {
		a.gotoPage(pagePlay)
		return
	}
	if a.page == pagePlugins {
		a.plugKey(k)
		return
	}
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	switch a.page {
	case pageSets:
		a.ps.sel = moveSel(a.ps.sel, len(a.ps.sets), k)
		switch {
		case k.kind == kEnter && a.ps.sel < len(a.ps.sets):
			a.loadSet(a.ps.sets[a.ps.sel].name)
			if !a.statusErr {
				a.gotoPage(pagePlay)
			}
		case isRune('a') && a.ps.sel < len(a.ps.sets):
			a.addToSetlist(a.ps.sets[a.ps.sel].name)
		case isRune('o'):
			a.startPrompt("openstate", "open a state file (its path): ", "")
		case isRune('s'):
			a.toggleAskState()
		case isRune('n'):
			a.putSet("", starter)
			a.setName = ""
			a.startMix, a.songPlugs, a.songFavs = nil, nil, nil
			a.sound, a.soundAt = nil, soundStamp{}
			a.unkept = nil
			a.eng.SetStartMix(nil)
			a.keepPlugSounds()
			a.say("new set — starter text loaded", false)
			a.gotoPage(pagePlay)
		case isRune('d') && a.ps.sel < len(a.ps.sets):
			name := a.ps.sets[a.ps.sel].name
			if !a.sure(armed, name, "Delete set "+name+"?", "press d again to delete set \""+name+"\"") {
				return
			}
			if p, err := setPath(name); err == nil && os.Remove(p) == nil {
				forgetState(p)
				a.say("deleted set "+name+" and its state", false)
				if a.setName == name {
					a.dirty = true
				}
			} else {
				a.say("could not delete "+name, true)
			}
			a.refreshSets()
			a.ps.sel = moveSel(a.ps.sel, len(a.ps.sets), key{})
		}
	case pageRecs:
		a.ps.sel = moveSel(a.ps.sel, len(a.ps.recs), k)
		switch {
		case k.kind == kEnter && a.ps.sel < len(a.ps.recs):
			a.say(a.ps.recs[a.ps.sel].path, false)
		case isRune('d') && a.ps.sel < len(a.ps.recs):
			r := a.ps.recs[a.ps.sel]
			if !a.sure(armed, r.name, "Delete "+r.name+"?", "press d again to delete "+r.name) {
				return
			}
			if os.Remove(r.path) == nil {
				a.say("deleted "+r.name, false)
			} else {
				a.say("could not delete "+r.name, true)
			}
			a.refreshRecs()
			a.ps.sel = moveSel(a.ps.sel, len(a.ps.recs), key{})
		}
	case pageSounds:
		a.soundsKey(k)
	case pageSettings:
		shown := shownSettings()
		at := slices.Index(shown, a.ps.sel)
		a.ps.sel = shown[moveSel(max(at, 0), len(shown), k)]
		switch k.kind {
		case kLeft:
			a.changeSetting(a.ps.sel, -1, false)
		case kRight:
			a.changeSetting(a.ps.sel, 1, false)
		case kEnter:
			a.changeSetting(a.ps.sel, 1, true)
		}
	case pageMixer:
		a.mixerKey(k)
	case pageMidi:
		a.deviceKey(k)
	case pageTracks:
		a.tracksKeyOn(k, true)
	case pageHelp:
		a.ps.top = moveSel(a.ps.top, len(helpLines), k)
	case pagePerform:
		if a.ps.sel < 0 { // the cursor is on Now or Next
			if isRune('d') || isRune('[') || isRune(']') {
				a.say("move to a set in the list first", false)
			}
			return
		}
		a.ps.sel = moveSel(a.ps.sel, len(a.setlist), k)
		switch {
		case k.kind == kEnter:
			a.goLive(a.ps.sel)
		case isRune('i'):
			a.mixIn(a.ps.sel)
		case isRune('d') && a.ps.sel < len(a.setlist):
			a.removeFromSetlist(a.ps.sel)
			a.ps.sel = moveSel(a.ps.sel, len(a.setlist), key{})
		case isRune('['):
			a.ps.sel = a.moveInSetlist(a.ps.sel, -1)
		case isRune(']'):
			a.ps.sel = a.moveInSetlist(a.ps.sel, 1)
		}
	}
}

// ---- drawing ----------------------------------------------------------------------

func pad(s string, n int) string {
	s = txt.Clip(s, n)
	return s + strings.Repeat(" ", n-len([]rune(s)))
}

type helpLine struct {
	head bool
	key  string
	text string
}

var helpLines = []helpLine{
	{head: true, text: "PAGES"},
	{key: "m", text: "the pages pop-up, in the middle of the screen: ↑↓ choose, Enter open, m or Esc close"},
	{text: "In the editor on Play, m types the letter: press Alt+m there."},
	{key: "Alt+f  /  Alt+b", text: "next / previous page"},
	{key: "Esc", text: "from any page, back to Play"},
	{text: "Shortcuts are Alt+key: hold Alt and press the key (on a Mac, set Option to act as Meta)."},
	{head: true, text: "KEYS ON EACH PAGE"},
	{key: "Sets", text: "↑↓ select · Enter load · a add to the set list · n new · d delete (asks first) · o open a state file, and the set of its name beside it · s ask, or not, for a state file when a set has none"},
	{key: "Recordings", text: "↑↓ select · Enter show the path · d delete (asks first)"},
	{key: "Sounds", text: "↑↓ select · ←→ fold a group · Enter plays its example (Glicol makes it, beside the set) · i puts the example at the end of the set · the presets are whole sounds, and x deletes one of yours"},
	{key: "Settings", text: "↑↓ select · ←→ change · Enter edit or reload where it says so"},
	{key: "Perform", text: "Enter go live · i mix in · Alt+n / Alt+p next / previous · [ ] reorder · d remove"},
	{key: "Help", text: "↑↓ PgUp PgDn scroll · Tab the Layout rows: Enter shows a tool beside the code, or opens a page in a window of its own"},
	{key: "Mixer", text: "←→ strip · ↑↓ its fader · u mute · s solo · , . filter · 0 back to 100% · Tab the master's controls"},
	{key: "Tracks", text: "↑↓ choose a track · ←→ its level · u mute · s solo · , . filter · 0 back to 100% · k silence · e: its chain on Play · p: its panel · Enter: its steps"},
	{key: "Piano roll", text: "the notes each chain's seq plays, as they play; nothing to press but ^P ^G ^R"},
	{key: "every page but Play", text: "m the pages · ^Q quit"},
	{key: "Tracks pane (Alt+c)", text: "↑↓ choose a track · ←→ its level · u mute · s solo · , . filter · k silence · e go to its chain · p its panel · Esc back to the editor"},
	{key: "a track's steps (Enter)", text: "its seq as steps, to edit: ←→ a step · Space a note on or off · ↑↓ a semitone (Shift an octave) · + - level · , . length · g slide · x clear · c v copy, paste · { } half, twice the steps · Esc the tracks. Each change rewrites the chain's seq, or its vel, len or slide line"},
	{key: "a window (Alt+v 0-8)", text: "that page's keys, as above · q closes it"},
	{key: "MIDI learn", text: "on a Mixer strip: l, then move a knob on your controller · L forgets it"},
	{key: "a pop-up", text: "↑↓ move in a list, type to filter it · ←→ choose between answers · y n yes or no · Enter confirm · Esc cancel"},
	{text: ""},
	{head: true, text: "PLAYING"},
	{key: "Alt+Enter  or  ^E", text: "run the code: Glicol takes it all, and changes only the chains that differ"},
	{text: "A change is heard from the next bar, so a new seq starts in step (Settings › Changes heard: at once)."},
	{key: "Alt+e", text: "run the cursor's chain alone: it (and the ~chains it uses) as it is now, the others as they were last run; from silence, it is all that plays"},
	{key: "^G", text: "stop; the next run starts from the top of the bar"},
	{key: "^P", text: "stop, or run the code again"},
	{key: "^R", text: "start / stop recording a WAV"},
	{key: "^S  ^O", text: "save / open a set: its name in the sets folder, or a path to a .glicol file anywhere (Tab completes). Its state (the mix, plug-in sounds, settings, cursor and undo history) is saved beside it as NAME.state, and opened with it"},
	{key: "Alt+u  n", text: "mute / unmute track n — a digit alone does nothing"},
	{key: "Alt+k  n", text: "silence track n; take its chain out of the code to end it"},
	{key: "Alt+s  n", text: "solo track n (0 clears)"},
	{key: "Alt+S", text: "solo the chain the cursor is in, alone; again clears it"},
	{key: "Alt+l", text: "the session log (errors, and what Glicol refused) in the right pane; Alt+↑↓ scrolls"},
	{key: "Alt+- / =", text: "level of the chain the cursor is in"},
	{key: "Alt+, / .", text: "close / open a filter on the chain the cursor is in (Alt+< / > in big steps)"},
	{key: "Ctrl+↑↓", text: "nudge the number under the cursor; while playing it is heard on the next bar"},
	{text: "Shift+Ctrl+↑↓ moves it 10×. Alt+↑ / Alt+↓ do the same where Ctrl+↑↓ is taken (macOS)."},
	{key: "Alt+r  0-9", text: "the right-hand pane: 7 the arrangement · 8 automation · 9 the MIDI device · 1 Tracks · 2 piano roll · 3 Mixer · 4 log · 5 Sounds · 6 Plug-ins · 0 none, the code alone · + - next / previous"},
	{key: "Alt+c", text: "the right-hand pane takes the keys (Tracks: ↑↓ choose a track, then u s ←→ , . k); Esc gives them back"},
	{key: "Alt+v  1-4", text: "a new window, for another monitor: 1 Tracks · 2 the piano roll · 3 the Mixer · 4 the log"},
	{key: "Alt+v  0", text: "the code in a new window too: lit as it plays, scrolled on its own (↑↓ PgUp PgDn Home End)"},
	{key: "Alt+G", text: "the notes selected (or the one under the cursor) slide from the ones before them, or stop: it writes // bass slide 0.1 notes 2 3; away from a note, the whole chain"},
	{key: "Alt+y", text: "write a chord, chords or a scale by name (Cm7 · Am F C G · D dorian): among a seq's notes, its notes one after another; elsewhere, chains of its own at the end of the set"},
	{key: "Alt+U / Alt+D", text: "transpose up / down a semitone: the notes of the cursor's chain, or of the chains of the selected lines (drums stay)"},
	{key: "Alt+z", text: "the Sounds page, with the presets at its top: whole sounds (bass, lead, pad, keys, drums) to hear with Enter and put in your set with i"},
	{key: "Alt+Z", text: "save the cursor's chain, with the chains it uses and the comments about it, as a preset of your own: it is then on the Sounds page for every set (x there deletes it)"},
	{key: "Alt+q", text: "the set's swing and humanise, or one chain's: 58 is a light swing of the off-beat eighths, 58/16 of the sixteenths, 66 a triplet shuffle; then how many ms notes are early or late, and how many % quieter at most (58 8 20 · hat 66 · 50 0 is straight)"},
	{key: "Alt+d", text: "on a note of a seq: how hard it is played (1-127) and how many steps it is held (0.5 is half a step), written above the chain as // lead vel … and // lead len …; - leaves either as it is"},
	{key: "Alt+K", text: "the virtual MIDI device beside the code, with nothing plugged in: the letters a s d f g h j k l ; are a piano's white keys from C and w e t y u o p its black ones · z x the octave · c v how hard · b n how long a note is held · 1-8 hit a pad · ←→ choose a pad or fader, ↑↓ move a fader, Enter says what it does · m says which chain the keys play · r records a take and Space ends it: what was played is written into the set on sixteenths, as the chain's notes, and every take is kept in a comment above the chain ( , and . go between them) · q goes to the output with the least delay, and again takes its buffer down (it goes up by itself if the sound drops out) · / plays a click and says how late a key is heard. With OSC in on, a script does all of it too: susynth-glicol send /midi/note 64 100 (and /midi/pad, fader, cc, record, take). What it sends is MIDI, so the set's // midi lines and MIDI learn (l on the Mixer) work with it"},
	{key: "Alt+C", text: "the chain panel: the cursor's chain beside the code, with the keys: its sound, level, effects in order, sends, duck, arp, strum and slide. ↑↓ a row · ←→ change · Enter choose or type · Space bypass · < > order · x take out · [ ] another chain · u s mute, solo. Each row is a line of the set"},
	{key: "Alt+N", text: "the song panel: tempo, time signature, chords everywhere and in each section, and the drummer. ↑↓ a row · ←→ change · Enter type or choose · x take out"},
	{key: "Alt+E", text: "the sample panel: the set's samples, with the picture of one and its hits. Enter hear · 1-9 a slice · f fit to the tempo · + - beats · g hits to the beat · t as a melody · s slice for a chain · r record"},
	{key: "Alt+T", text: "the tools menu: a set from a MIDI file, a song split into stems, the set for glicol.org, the levels balanced, and the panels"},
	{key: "Alt+A", text: "the arrangement: the song's sections as a grid beside the code, a column a section and a row a chain. Space puts a chain in or out · + - change the bars, tempo or key under the cursor, Enter types one · n a new section · x takes one out · < > change the order · r renames · g goes there when this section ends · l has the song go round · every change is written into the // section lines"},
	{key: "Alt+W", text: "automation: a control's moves (// move …) as a curve and its points. ↑↓ a point · ←→ its value · [ ] its beat ({ } by a quarter) · o O a longer or shorter glide · Enter types beat, value and glide · n a new point · x deletes · Tab the next control · a adds a control (level drums · filter bass · mute keys · mixer volume)"},
	{key: "Alt+P", text: "pack the song into one file to send or keep (NAME.glicolpack): the set, its state and the sample files it plays from your samples folder; ^O with the pack's path unpacks and opens it"},
	{key: "Alt+X", text: "export the sound to a file, in the format its name ends with: .flac (every bit, half the room), .mp3 (192 kbit/s, by ffmpeg or lame) or .wav; then how many seconds. It plays silently in a second Glicol, with the mix as it is"},
	{key: "Alt+x", text: "export the set as a MIDI file (it plays silently in a second Glicol)"},
	{key: "Alt+w", text: "write the live moves (faders, filters, mutes, master, plug-in controls) into the set as // move comments; a sweep becomes a glide"},
	{key: "Alt+n / p", text: "perform: next / previous set in the set list"},
	{key: "Alt+j / Alt+J", text: "a song's next or previous section, when this one ends (Alt+} { at the next bar) · Alt+g by name · Alt+h hold"},
	{key: "Alt+i", text: "mix in the next set: it starts muted beside what plays (bring its chains in with Alt+u)"},
	{key: "Alt+o", text: "fade out the old set over 2 bars, then stop it"},
	{key: "Alt+m", text: "the pages pop-up; the Mixer page is the master mixer (volume, drive, filters, mono, limiter)"},
	{key: "Alt+t / a", text: "next theme / next audio output"},
	{key: "^Q", text: "quit (asks first if there are unsaved changes)"},
	{text: ""},
	{head: true, text: "EDITING"},
	{key: "Shift + arrows", text: "select text (also Shift+Home/End/PgUp/PgDn); ^A selects everything"},
	{key: "^C  ^X  ^V", text: "copy / cut / paste; with nothing selected, copy or cut the whole line"},
	{key: "terminal paste", text: "Ctrl+Shift+V (Linux) or Cmd+V (macOS) pastes from other apps"},
	{key: "Backspace  Delete", text: "delete the selection (or one character)"},
	{key: "^Z  ^Y", text: "undo / redo"},
	{key: "^K", text: "delete the current line"},
	{text: "Copies also go to the system clipboard in terminals that support it (OSC 52)."},
	{text: ""},
	{head: true, text: "THE LANGUAGE  (Glicol 0.13.4)"},
	{key: "bass: saw 55 >> mul 0.2", text: "a chain: a name, a colon, then nodes joined by >>; each chain with a plain name is a track"},
	{key: "  >> lpf 400.0 1.0", text: "a chain can go on over several lines: start the next with >>"},
	{key: "~lfo: sin 0.5", text: "a name with ~ is not heard by itself: other chains use it (mul ~lfo)"},
	{key: "seq 60 _ 67 _", text: "one bar of steps: MIDI notes (60 is middle C), _ a rest; _60 shares a step out"},
	{key: "  >> sawsynth 0.01 0.2", text: "after a seq, a note for each step (squsynth, trisynth); bd sn hh are drums"},
	{key: "seq ~a ~a _ ~a", text: "~a with one letter is a note another chain picks: ~a: choose 60 63 67"},
	{key: "speed 2.0 >> seq …", text: "a seq twice as fast"},
	{key: "sin 440  saw  squ  tri", text: "oscillators: the number is the pitch in Hz, or a ~chain"},
	{key: "noise 42  imp 4", text: "noise (with a seed) and clicks a second"},
	{key: "lpf 800.0 1.0  hpf", text: "filters: cutoff in Hz (or a ~chain), then Q"},
	{key: "plate 0.3", text: "reverb; delayms 375 delays a chain, for echoes mixed in with mix ~a ~b"},
	{key: "seq 60 _ 60 >> sp \\808bd", text: "a sample for each step: Glicol's samples (\\808bd, \\guitar…; \\808hh plays \\808ch), or \\bank (\\bank_2 its third file) from your samples folder"},
	{key: "mul  add  sig  pan ~p", text: "levels and ranges; pan takes a number (pan 0.3) or a ~chain"},
	{key: "// lead plays Surge XT", text: "the chain's notes play a plug-in instrument in place of Glicol's synth (whose attack and decay say how long each is held); Glicol's sound stands in while it loads"},
	{key: "// move 2 level bass 0.5 over 1", text: "a move Alt+w wrote: at beat 2 of the run, the bass's fader glides to 50% in a beat (also filter, mute, mixer, set)"},
	{key: "// set \"Surge XT\" \"Cutoff\" 0.4", text: "set a plug-in's control as the set runs (i on a control writes it); a knob turned since stays until the number changes"},
	{key: "// keys plays sfz piano", text: "the chain's notes play an SFZ instrument on the built-in player: one installed (susynth-glicol instruments install piano) or an .sfz file"},
	{key: "// lead through Valhalla Room", text: "the chain's sound goes through an effect plug-in; more lines, more effects, in order · add preset NAME to load one of its presets"},
	{key: "// keys through reverb room 0.8", text: "the chain's sound goes through one of the built-in effects (the Sounds page lists them), with its options as words and numbers: times in beats, frequencies in Hz"},
	{key: "// bus space reverb room 0.9", text: "a bus: an effect chains share, on a track of its own (// bus hall through NAME for a plug-in)"},
	{key: "// keys sends 0.3 to space", text: "30% of the chain's sound, as its fader leaves it, also goes to the bus"},
	{key: "// pad ducks under kick 0.7", text: "the pad is turned down (by 70% at most) each time the kick plays; release 0.3 says how fast it comes back"},
	{key: "sidechain kick", text: "on a compressor (built in, or a plug-in with a sidechain input): it listens to the kick in place of its own input"},
	{key: "o: ~input >> lpf 800.0 1.0", text: "live input (turn on Audio input in Settings): a microphone or a guitar through Glicol"},
	{key: "// record \\riff 8 beats from lead", text: "a bounce: record the chain's own sound, as Glicol makes it, into a sample for sp to play, chop and pitch; no input is needed"},
	{key: "// title Night Drive", text: "what the set is called, with // artist and // album: the tags of an exported FLAC or MP3"},
	{key: "// move 16 snapshot chorus", text: "go to a mix kept by name, at a beat: on the Mixer k keeps the mix as it stands under a name, and g goes back to one (g then -name forgets it); saved with the song by ^S"},
	{key: "// record \\take 4 beats", text: "record 4 beats of live input from the next bar (Audio input on); sp \\take plays it, silence until it is whole"},
	{key: "// fit \\guitar 4 beats", text: "the sample stretched to 4 beats at the tempo, keeping its pitch (add tones for a melody); made again when the tempo changes"},
	{key: "// fit \\take to 16ths", text: "each hit of a recording moved to the nearest 16th (4ths, 8ths, 32nds, triplets), or part of the way with at 60%; for another sample, say its beats too: 4 beats to 16ths"},
	{key: "// chop plays slices of \\take", text: "the chain's notes play the sample's slices, one for each hit, from 60 up, in any order; 8 slices of cuts it in equal parts"},
	{key: "// midi cc 74 sets ~cut 200 4000", text: "a knob on the MIDI input moves a number in the code (also: // midi note 36 next section · toggles CHAIN · hold)"},
	{key: "// link bpm 128", text: "the Link session's tempo for everyone, when the set runs; // bpm link: the set plays at the session's tempo"},
	{key: "// section verse 8 bars: drums bass", text: "a song: its sections play in turn, each with the chains it names (all: every one), the rest silent; // song repeat goes round again"},
	{key: "// time 3/4", text: "the set's time signature (4/4 if none): a seq, a section and the chords go by bars of that many beats"},
	{key: "// chords Gm Eb Cm D", text: "the set's chords, a bar each ([Gm F] shares one, Gm*2 lasts two), for the parts that follow them; // chorus chords Bb F is a section's own"},
	{key: "// bass follows roots", text: "the chain's rhythm on each chord's root; follows chords plays the whole chord, follows tones the nearest of its notes"},
	{key: "// keys arp up 16ths 2 octaves", text: "the chords a note at a time: up, down or updown, in 4ths, 8ths, 16ths, 32nds or triplets, or the chain's own rhythm"},
	{key: "// drummer drill, busy 0.6, fill every 8", text: "a part for every chain named as a drum (kick, snare, clap, hat, openhat, perc; drums for a kit an instrument plays): afrobeats, boombap, dnb, drill, funk, garage, halftime, house, lofi, reggaeton, rock, techno or trap; // chorus drummer trap is a section's own"},
	{key: "// bass slide 0.1", text: "each note glides from the one before, in a tenth of a beat; notes 2 5 names some, bars 3 to 4 a region, in chorus a section (Alt+G writes it for the notes selected)"},
	{key: "// pad strum 20ms", text: "a chord's notes one after another: up, down or alternate"},
	{key: "// lead in chorus: hook, up 12, double speed", text: "what a chain plays in a section (or in all): a pattern (// pattern hook 2 bars: 67 _ 70 _), notes, or its own, moved up or down and faster or slower; from bar 5 has it come in there, and stop 2 beats early rests it before the section ends"},
	{key: "// midi notes play keys", text: "the notes played on the MIDI device (Alt+K), or a controller, are the chain's, up to four at once: on Glicol's own synth, drum or sp, through the chain's effects, or on the plug-in or sfz instrument the chain plays"},
	{key: "// midi cc 20 level drums", text: "a fader is a chain's level (100 is the chain as it is), or with filter in place of level its filter (127 is open); the device's faders are cc 20 to 27, its pads notes 36 to 43"},
	{key: "// chorus tempo 132", text: "a section's own tempo, under its // section line: it begins on the section's bar line, to the sample, and the next section is back at the set's (or its own). Glicol begins its bar afresh there, so a slow sin starts again and an echo inside a chain is cut; the built-in effects and buses ring on"},
	{key: "// chorus key +3", text: "a section's own key: every note of a seq or a choose is moved that many semitones while it plays (-24 to +24); drums and samples stay as they are"},
	{key: "// verse level -6 dB", text: "a section's own level: every chain in it is that much quieter or louder while it plays (-40 to +12 dB), from its bar line on; a chain's own level is a number with no dB, // bass level 0.8"},
	{key: "// swing 58", text: "every second eighth note is played late: 50 is straight, 66 a triplet shuffle, 75 the most. // swing 58 16 swings the sixteenths; // hat swing 66 is one chain's own. The code keeps its straight steps, and Glicol is given the swung ones"},
	{key: "// humanise 8", text: "each note is up to 8 ms early or late, the same every time round, so a take is the same twice; // humanise 8 level 20 also plays notes up to 20 % quieter; // hat humanise 5 is one chain's own"},
	{key: "// lead vel 100 - 60", text: "how hard each note of the chain's seq is played, one number a note in order (1-127, - is as it is), round again when the notes are more"},
	{key: "// lead len 0.5 - 2", text: "how long each note is held, in steps of the seq: 0.5 is cut to half a step, 2 rings over the next. A plug-in or sampled instrument is given it as the key held; Glicol's own synths are faded at its end"},
	{key: "// master -14 lufs", text: "the loudness the song is exported at (Alt+X, render): -14 is what music is streamed at, -9 a loud master, -23 television; peak -1 after it is the highest the sound may go. Live, the Mixer shows the last three seconds' loudness"},
	{key: "// bpm 140", text: "the tempo, in a comment of its own (Glicol has no word for it); 120 if none"},
	{key: "// glicol: fixed", text: "hpf and lpf filter as Glicol fixed them in December 2026; without it, as every release does (hpf lets the bass through, and louder), so older code sounds as it did. It also puts sawsynth, squsynth and trisynth in tune: without it they play 147 cents sharp, as released"},
	{key: "// glicol: 0.13.5", text: "Glicol 0.13.5's own engine plays the set, as that release sounds (an enveloped sound is on the left alone), where 0.13.4, the release glicol.org runs, plays every other set"},
	{key: "// anything", text: "a comment"},
	{text: "Every node is on the Sounds page, with an example: Enter puts it at the end of the set."},
	{text: "The tempo, the output and when changes are heard are on the Settings page."},
	{text: ""},
	{head: true, text: "PLAYING WITH OTHERS  (Link: Ableton Live, Bitwig, Sonic Pi, phone apps)"},
	{text: "Turn on Link in Settings. Everyone on your network who has Link on shares one tempo,"},
	{text: "and bars that start together: your first run waits for the session's next bar line."},
	{text: "The bottom band shows Link and how many others are there."},
	{text: ""},
	{head: true, text: "OTHER SYNTHS, AND MESSAGES IN"},
	{text: "The notes Glicol's seqs play can go out too, as they are heard: to a MIDI output (one channel"},
	{text: "a track, drums on 10) and to SuperDirt over OSC. Turn the Internal synth off for those alone."},
	{text: "With OSC in on, another program can move numbers in the code while it plays:"},
	{key: "/glicol/amp 0.2", text: "sets the first number of ~amp (with ~amp: sig 0.5, the level it gives)"},
	{key: "/glicol/f/1/0 900", text: "sets number 0 of node 1 of ~f (counted from 0), e.g. lpf's cutoff"},
	{text: "The number lasts until the code sets that node again. All of this is in Settings."},
	{text: ""},
	{head: true, text: "HOW IT RUNS"},
	{text: "Your code runs in Glicol's own engine (Rust, compiled to WebAssembly) inside a sandbox"},
	{text: "with no network or file access: it can make sound and nothing else. Each chain's sound"},
	{text: "goes to its track, and on through the Mixer's master and its limiter."},
	{text: ""},
	{head: true, text: "WHEN SOMETHING GOES WRONG"},
	{text: "Code Glicol cannot play changes nothing: what was playing carries on, and a line in red"},
	{text: "under the code says what is wrong, in plain words, and where. Every change is tried first"},
	{text: "on a second Glicol, so code that would make Glicol itself fail is refused the same way."},
	{text: "A chain you delete is marked \"not in code\" until the next run. Errors stay in the log."},
}

// pageInfo is the few words set into a page's box beside its title.
func (a *App) pageInfo() string {
	switch a.page {
	case pageSets:
		ask := "off"
		if a.cfg.AskState {
			ask = "on"
		}
		return fmt.Sprintf("%d saved · %s · ask for a state file: %s", len(a.ps.sets), paths.SetsDir(), ask)
	case pageRecs:
		return fmt.Sprintf("%d recorded · %s", len(a.ps.recs), paths.RecordingsDir())
	case pageSounds:
		return "presets and Glicol's nodes · Enter plays one · i inserts it · ←→ fold a group"
	case pageSettings:
		return "saved automatically"
	case pagePerform:
		return "set list · " + txt.Count(len(a.setlist), "set")
	case pageMixer:
		return "mixing desk"
	case pageMidi:
		return "the keyboard, pads and faders, and the MIDI settings"
	case pageHelp:
		return "every key, and the Layout rows"
	}
	return ""
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
