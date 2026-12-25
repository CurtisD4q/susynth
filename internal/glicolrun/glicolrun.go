// Package glicolrun runs Glicol for the sequencer: Glicol's engine as the
// kit's lang.Engine, one Glicol a Player, and what only Glicol can say of
// its own code (the Runner).
//
// The sequencer (internal/live) keeps what no language owns: the beat, a
// Link session, the song's sections, takes, moves and plug-ins. Its
// engines are Players it starts from here (internal/runner's Pool and
// Trial). What only Glicol can do with its own code is here and in
// internal/glicol.
package glicolrun

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/glicolvm"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// seed is the seed every Glicol is started with, so that what a set plays
// by chance is the same each time it is run; startBPM the tempo one has
// until it is given another.
const (
	seed     = 42
	startBPM = 120
)

// Engine is Glicol's engine as the kit asks a language's to be: Start
// gives one Glicol, a Player. It is the engine carried in the program.
var Engine lang.Engine = engine{}

// EngineFrom is Glicol's engine from files that are not the program's
// own: file gives the engine file of a version of Glicol (a module's),
// which is asked for once a version.
func EngineFrom(file func(version string) ([]byte, error)) lang.Engine {
	return engine{file: file, got: &sync.Map{}}
}

type engine struct {
	file  func(version string) ([]byte, error) // nil: the engines carried
	got   *sync.Map                            // the files had, by version
	drums *lang.DrumNames                      // nil: Glicol's own
}

// WithDrums is the engine e with its notes' drums named as d says: what
// the reader that goes with it gives, when that is a module's.
func WithDrums(e lang.Engine, d lang.DrumNames) lang.Engine {
	if g, ok := e.(engine); ok {
		g.drums = &d
		return g
	}
	return e
}

func (e engine) Start(o lang.Options) (lang.Player, error) {
	opts := glicolvm.Options{SampleRate: o.SampleRate, BPM: startBPM, Seed: seed, CacheDir: o.CacheDir, Version: o.Version}
	if e.file != nil {
		if opts.Version == "" {
			opts.Version = glicol.DefaultVersion
		}
		wasm, had := e.got.Load(opts.Version)
		if !had {
			b, err := e.file(opts.Version)
			if err != nil {
				return nil, err
			}
			if len(b) == 0 {
				return nil, errors.New("the engine file for Glicol " + opts.Version + " is empty")
			}
			wasm, _ = e.got.LoadOrStore(opts.Version, b)
		}
		opts.Engine = wasm.([]byte)
	}
	vm, err := glicolvm.New(context.Background(), opts)
	if err != nil {
		return nil, err
	}
	return &Player{vm: vm, drums: e.drumNames()}, nil
}

// drumNames are the voices that are drums, as the reader that goes with
// this engine says: Glicol's own, unless the engine was made with
// another's (EngineFrom).
func (e engine) drumNames() lang.DrumNames {
	if e.drums != nil {
		return *e.drums
	}
	return glicol.Lang.(lang.DrumNamer).DrumNames()
}

// Player is one Glicol playing: the kit's lang.Player, which also
// answers its Restarter, BarWaiter, HandPlayer, Sender and Renamer, and
// the runner's InputAsker, Counter, Mixer and Weigher. Its calls come one at a time.
type Player struct {
	vm    *glicolvm.VM
	notes []lang.Note
	drums lang.DrumNames // which voices are drums: data, for the thread that renders
}

var _ interface {
	lang.Player
	lang.Restarter
	lang.BarWaiter
	lang.HandPlayer
	lang.Sender
	lang.Renamer
	runner.InputAsker
	runner.Counter
	runner.Mixer
	runner.Weigher
} = (*Player)(nil)

// Update takes new code. An error that is a refusal (Refused) is what
// Glicol said against the code.
func (p *Player) Update(code string) error { return p.vm.Update(code) }

// SetTempo sets the tempo Glicol counts its bars by.
func (p *Player) SetTempo(bpm float64) error { return p.vm.SetBPM(bpm) }

// AddSample gives Glicol a sample its code may name.
func (p *Player) AddSample(name string, left, right []float32, rate int) error {
	return p.vm.AddSample(name, left, right, rate)
}

// Close stops this Glicol.
func (p *Player) Close() error { return p.vm.Close() }

// Restart has Glicol forget its code and start its clock again, keeping
// its tempo and its samples.
func (p *Player) Restart() error { return p.vm.Clear() }

// WaitForBar has new code taken in on a bar line of Glicol's own clock,
// or on the next block; Taken counts the times new code has been.
func (p *Player) WaitForBar(wait bool) error { return p.vm.WaitForBar(wait) }
func (p *Player) Taken() int                 { return int(p.vm.Taken()) }

// HandVoices is how many notes played by hand sound together (0: this
// Glicol takes none), and HandNote plays one.
func (p *Player) HandVoices() int                    { return p.vm.LiveBuses() }
func (p *Player) HandNote(pitch, level float64) bool { return p.vm.LiveNote(pitch, level) }

// SetInput has Glicol ask in for each block's audio input as it makes it.
func (p *Player) SetInput(in func(dst []float32)) { p.vm.SetInput(in) }

// RenameUntilTaken gives chains' sound under other names until the code
// last given is taken in.
func (p *Player) RenameUntilTaken(names []lang.Rename) error {
	m := make(map[string]string, len(names))
	for _, n := range names {
		m[n.From] = n.To
	}
	p.vm.RenameUntilTaken(m)
	return nil
}

// Send sets a number of a chain's node while it plays.
func (p *Player) Send(part string, node, param int, value float64) error {
	return p.vm.Send(part, node, param, value)
}

// Render plays the next frames: each heard chain's name and its sound,
// and the notes that start in them. The lists are the Player's own, and
// are read before the next call.
func (p *Player) Render(frames int) (lang.Block, error) {
	names, bufs, err := p.vm.Chains(frames)
	if err != nil {
		return lang.Block{}, err
	}
	p.notes = p.notes[:0]
	for _, n := range p.vm.Notes() {
		note := lang.Note{Part: n.Chain, Frame: n.Frame, Pitch: n.Note, Voice: n.Voice, Length: n.Length}
		note.Drum, note.Shown = p.drums.Drum(n.Voice)
		p.notes = append(p.notes, note)
	}
	return lang.Block{Parts: names, Sound: bufs, Notes: p.notes}, nil
}

// Mix fills dst with Glicol's whole sound, as it makes it.
func (p *Player) Mix(dst []float32) error { return p.vm.Read(dst) }

// Memory is how many bytes of memory this Glicol has.
func (p *Player) Memory() uint64 { return p.vm.Memory() }

// Pending is how many frames Glicol has made that have not been read.
func (p *Player) Pending() int { return p.vm.Pending() }

// NotNumbers is how many samples Glicol gave that were not numbers, and
// were made silence.
func (p *Player) NotNumbers() int64 { return p.vm.NotNumbers() }

// Refused is what Glicol said against code it would not take: the line
// and column it is at (from 1; 0: nowhere known) and what it said. ok is
// false for an error that is not a refusal: Glicol itself failed.
func Refused(err error) (line, col int, text string, ok bool) {
	var none *runner.Refusal
	if errors.As(err, &none) { // a refusal that is not the engine's own
		return 0, 0, none.Text, true
	}
	var refused *glicolvm.Error
	if !errors.As(err, &refused) {
		return 0, 0, "", false
	}
	return refused.Line, refused.Col, refused.Text, true
}

// Explain is a refusal of code in plain words, and the line it is at;
// ok is false for an error that is not a refusal.
func Explain(code string, err error) (line int, text string, ok bool) {
	line, col, text, ok := Refused(err)
	if !ok {
		return 0, "", false
	}
	if lines := strings.Split(code, "\n"); line >= 1 && line <= len(lines) {
		text = glicol.Explain(text, lines[line-1], col)
	}
	return line, glicol.Advise(text), true
}

// Failed is what is said of code a Glicol of a version failed on, where
// said is what it said as it did.
func Failed(version, said string) string {
	if v := version; v != "" && v != glicol.DefaultVersion {
		// a release as it was published: the fixes are in the default one
		return "Glicol " + v + " cannot play this: it fails on it (" + said + "). Without the // glicol: " + v + " line, Glicol " + glicol.DefaultVersion + " plays the set, and it has fixes for what the releases fail on (reverb, expr, meta scripts, patterns)"
	}
	return "Glicol cannot play this: it fails on it (" + said + ")"
}
