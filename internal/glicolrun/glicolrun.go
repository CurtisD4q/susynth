// Package glicolrun runs Glicol for the sequencer: the engines that are
// heard, as a player shaped like the interface's (lang.Player), and the
// trial engine that takes every change first.
//
// The sequencer (internal/live) keeps what no language owns: the beat, a
// Link session, the song's sections, takes, moves and plug-ins. What
// only Glicol can do with its own code and its own engines is here and
// in internal/glicol.
package glicolrun

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/glicolvm"
	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/runner"
)

// seed is the seed every Glicol is started with, so that what a set plays
// by chance is the same each time it is run.
const seed = 42

func options(o lang.Options, bpm float64) glicolvm.Options {
	return glicolvm.Options{SampleRate: o.SampleRate, BPM: bpm, Seed: seed, CacheDir: o.CacheDir, Version: o.Version}
}

// AddSample gives an engine a sample, as frames in two sides at a rate.
type AddSample = runner.AddSample

// Player is Glicol playing a set: one engine, and more beside it on other
// cores for a set with more chains than one can play. It is shaped as the
// interface's Player (Update, SetTempo, Render, Close) and answers its
// HandPlayer, Sender and Restarter. Two things it still does its own way,
// for the sequencer: a sample goes to the engine whose part of the code
// names it (UpdateParts), where a lang.Player is given each once, and the
// audio input is asked for (SetInput), not given. Its calls come one at a
// time.
type Player struct {
	pool  *glicolvm.Pool
	notes []lang.Note
}

// Start starts n engines of the Glicol o asks for, at bpm.
func Start(o lang.Options, bpm float64, n int) (*Player, error) {
	pool, err := glicolvm.NewPool(context.Background(), options(o, bpm), n)
	if err != nil {
		return nil, err
	}
	return &Player{pool: pool}, nil
}

// Engines is how many engines there are, and how many have code to play.
func (p *Player) Engines() (have, busy int) { return p.pool.Size(), p.pool.Busy() }

// Close stops the engines.
func (p *Player) Close() error { return p.pool.Close() }

// Restart has Glicol forget its code and start its clock again, keeping
// its tempo and its samples.
func (p *Player) Restart() error { return p.pool.Clear() }

// WaitForBar has new code taken in on a bar line of Glicol's own clock,
// or on the next block.
func (p *Player) WaitForBar(wait bool) error { return p.pool.WaitForBar(wait) }

// SetTempo sets the tempo Glicol counts its bars by.
func (p *Player) SetTempo(bpm float64) error { return p.pool.SetBPM(bpm) }

// HandVoices is how many notes played by hand sound together (0: this
// Glicol takes none), and HandNote plays one.
func (p *Player) HandVoices() int                    { return p.pool.LiveBuses() }
func (p *Player) HandNote(pitch, level float64) bool { return p.pool.LiveNote(pitch, level) }

// SetInput has Glicol ask in for each block's audio input as it makes it.
func (p *Player) SetInput(in func(dst []float32)) { p.pool.SetInput(in) }

// Update takes new code, whole, on the first engine.
func (p *Player) Update(code string) error {
	parts := make([]string, p.pool.Size())
	parts[0] = code
	return p.pool.Update(parts, nil)
}

// UpdateParts takes new code as each engine is to have it (glicol.Split).
// give is asked, for each engine that has code, to add the samples its
// part names that it does not have yet: has is the engine's own record,
// which give keeps.
func (p *Player) UpdateParts(parts []string, give func(part string, has map[string]bool, add AddSample) error) error {
	return p.pool.Update(parts, func(vm *glicolvm.VM, part string, has map[string]bool) error {
		return give(part, has, vm.AddSample)
	})
}

// RenameUntilTaken gives chains' sound under other names until the code
// last given is taken in.
func (p *Player) RenameUntilTaken(names map[string]string) { p.pool.RenameUntilTaken(names) }

// Send sets a number of a chain's node while it plays.
func (p *Player) Send(part string, node, param int, value float64) error {
	return p.pool.Send(part, node, param, value)
}

// Render plays the next frames: each heard chain's name and its sound,
// and the notes that start in them. The lists are the Player's own, and
// are read before the next call.
func (p *Player) Render(frames int) (lang.Block, error) {
	names, bufs, err := p.pool.Chains(frames)
	if err != nil {
		return lang.Block{}, err
	}
	p.notes = p.notes[:0]
	for _, n := range p.pool.Notes() {
		note := lang.Note{Part: n.Chain, Frame: n.Frame, Pitch: n.Note, Voice: n.Voice, Length: n.Length}
		note.Drum, note.Shown = glicol.Drum(n.Voice)
		p.notes = append(p.notes, note)
	}
	return lang.Block{Parts: names, Sound: bufs, Notes: p.notes}, nil
}

// Pending is how many frames Glicol has made that have not been read.
func (p *Player) Pending() int { return p.pool.Pending() }

// NotNumbers is how many samples Glicol gave that were not numbers, and
// were made silence.
func (p *Player) NotNumbers() int64 { return p.pool.NotNumbers() }

// Refused is what Glicol said against code it would not take: the line
// and column it is at (from 1; 0: nowhere known) and what it said. ok is
// false for an error that is not a refusal: Glicol itself failed.
func Refused(err error) (line, col int, text string, ok bool) {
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

// Trial is a second Glicol that takes every change first, and plays a
// moment of it: code that is wrong, or that makes Glicol itself fail,
// never reaches the one that is heard.
type Trial struct {
	mu  sync.Mutex
	o   lang.Options
	bpm float64
	vm  *glicolvm.VM
	has map[string]bool // the samples it has
}

// StartTrial starts a trial Glicol.
func StartTrial(o lang.Options, bpm float64) (*Trial, error) {
	vm, err := glicolvm.New(context.Background(), options(o, bpm))
	if err != nil {
		return nil, err
	}
	return &Trial{o: o, bpm: bpm, vm: vm}, nil
}

// Close stops the trial Glicol. A nil Trial has none to stop.
func (t *Trial) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.vm != nil {
		t.vm.Close()
		t.vm = nil
	}
}

// Try gives code to the trial Glicol, and with play has it play a moment
// of it. give is asked to add the samples the code names that the trial
// has not yet: has is its record, which give keeps. The error is a refusal
// (Refused) when Glicol would not take the code, or could not play it.
func (t *Trial) Try(code string, play bool, give func(has map[string]bool, add AddSample) error) error {
	if t == nil {
		return errors.New("Glicol is not running")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.vm == nil {
		return errors.New("Glicol is not running")
	}
	if t.has == nil {
		t.has = map[string]bool{}
	}
	if give != nil {
		if err := give(t.has, t.vm.AddSample); err != nil {
			return &glicolvm.Error{Text: err.Error()}
		}
	}
	err := t.vm.Update(code)
	var refused *glicolvm.Error
	if errors.As(err, &refused) {
		return err
	}
	if err == nil && play {
		var moment [2 * 256]float32
		err = t.vm.Read(moment[:])
	}
	if err == nil {
		return nil
	}
	// Glicol itself failed. That trial is finished: start another.
	t.vm.Close()
	t.vm, _ = glicolvm.New(context.Background(), options(t.o, t.bpm))
	t.has = nil
	said, _, _ := strings.Cut(err.Error(), "\n")
	if v := t.o.Version; v != glicol.DefaultVersion {
		// a release as it was published: the fixes are in the default one
		return &glicolvm.Error{Text: "Glicol " + v + " cannot play this: it fails on it (" + said + "). Without the // glicol: " + v + " line, Glicol " + glicol.DefaultVersion + " plays the set, and it has fixes for what the releases fail on (reverb, expr, meta scripts, patterns)"}
	}
	return &glicolvm.Error{Text: "Glicol cannot play this: it fails on it (" + said + ")"}
}
