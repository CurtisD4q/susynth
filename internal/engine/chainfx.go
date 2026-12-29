package engine

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/kit/fx"
)

// A chain's sound can go through effects in order (// lead through …):
// effect plug-ins, the built-in effects (susynth's), and a duck that
// turns it down as another chain plays. Some of its sound can also be sent
// to a bus: an effect of its own, heard on a track of its own, that any
// chain sends a share of its sound to.

// ChainFX is one effect a chain's sound goes through.
type ChainFX struct {
	Plugin string             // an effect plug-in, by name
	FX     string             // or a built-in effect
	Opts   map[string]float64 // the built-in effect's options
	Key    string             // the chain it listens to in place of its own input (sidechain)
	Duck   *Duck              // or: turned down as Key plays

	Line int // the line of the code that says it (from 1)
}

// Duck is how a chain ducks under another: down by Amount (0 to 1) at the
// other's loudest, back up over Release seconds.
type Duck struct{ Amount, Release float64 }

// ChainSend is a share of a chain's sound sent to a bus.
type ChainSend struct {
	Bus   string
	Level float64
}

// BusDef is a bus: an effect with a track of its own, which chains send
// their sound to. Its track is named Name.
type BusDef struct {
	Name   string
	FX     string // a built-in effect
	Plugin string // or an effect plug-in
	Opts   map[string]float64
	Key    string // the chain its effect listens to (sidechain)
}

type bus struct {
	def     BusDef
	fx      *fxState
	in      []float32
	started bool // it has its track
}

// fxState is a built-in effect (or a duck) as it runs on one chain or bus.
type fxState struct {
	name string
	opts map[string]float64
	proc fx.Unit
	mix  float64
	amp  float64
	dry  []float32
	wet  []float32
	env  float64 // a duck's: how loud the chain it listens to is now
}

// SetBuses makes the buses the set names (nil: none), each with a track
// of its own. A bus there already keeps its effect (and what is ringing
// in it), with the options changed.
func (e *Engine) SetBuses(defs []BusDef) {
	e.mu.Lock()
	defer e.mu.Unlock()
	keep := map[string]*bus{}
	var order []string
	for _, d := range defs {
		if d.Plugin != "" { // for PluginUsers, after the set's buses are gone
			if e.busPlugs == nil {
				e.busPlugs = map[string]string{}
			}
			e.busPlugs[d.Plugin] = d.Name
		}
		b := e.buses[d.Name]
		if b == nil || b.def.FX != d.FX || b.def.Plugin != d.Plugin {
			started := b != nil && b.started
			b = &bus{started: started}
		}
		b.def = d
		if d.FX != "" {
			b.fx = e.builtinFX(b.fx, d.FX, d.Opts, true)
		}
		keep[d.Name] = b
		order = append(order, d.Name)
	}
	for name, b := range e.buses {
		if _, still := keep[name]; !still && b.started {
			e.threadEnded(name)
		}
	}
	e.buses, e.busOrder = keep, order
}

// startBuses gives each bus its track, once the chains have theirs, so
// the buses come after the chains. e.mu is held.
func (e *Engine) startBuses() {
	for _, name := range e.busOrder {
		b := e.buses[name]
		if !b.started {
			b.started = true
			e.threadStarted(name, true)
			e.notePlayed(name) // a stem of its own
		}
		t := e.track(name)
		if b.def.Plugin != "" {
			t.src = "bus · " + b.def.Plugin
		} else {
			t.src = "bus · " + b.def.FX
		}
	}
}

// builtinFX is st made, or changed, to be effect name with opts; onBus
// plays only the effect's own sound (mix 1), as a bus does.
func (e *Engine) builtinFX(st *fxState, name string, opts map[string]float64, onBus bool) *fxState {
	o := maps.Clone(opts)
	if o == nil {
		o = map[string]float64{}
	}
	effects.FromHz(name, o) // code says Hz, as Glicol's filters do
	if _, ok := o["mix"]; !ok && onBus {
		o["mix"] = 1
	}
	if st != nil && st.name == name && st.proc != nil {
		if !maps.Equal(st.opts, o) {
			st.proc.Set(scaleBeats(name, o, e.bpm))
			st.opts = o
		}
	} else {
		st = &fxState{name: name, opts: o, proc: effects.New(name, SampleRate, scaleBeats(name, o, e.bpm))}
	}
	st.mix = clampF(opt(o, "mix", effects.DefaultMix(name)), 0, 1)
	st.amp = opt(o, "amp", 1)
	return st
}

// giveBack gives st's effect back to where it came from, if that has a use
// for it: an effect in a module's helper has a thread and memory there, and
// would keep them until Go found that nothing holds it. No one may hold st.
func (st *fxState) giveBack() {
	if st == nil {
		return
	}
	if u, ok := st.proc.(interface{ Free() }); ok {
		u.Free()
	}
}

// runBuiltin puts buf through a built-in effect: the effect hears the
// sound at the level its DSP was made for (fxLevel), and an equal-power
// cross-fade (mix) joins the sound to what it makes. key is
// the sound it listens to instead (sidechain), or nil. gave is how long an
// effect that runs beside susynth was waited for and did not answer.
func runBuiltin(st *fxState, buf, key []float32) (gave time.Duration) {
	if st == nil || st.proc == nil {
		return 0
	}
	if cap(st.dry) < len(buf) {
		st.dry, st.wet = make([]float32, len(buf)), make([]float32, len(buf))
	}
	dry, wet := st.dry[:len(buf)], st.wet[:len(buf)]
	for i, x := range buf {
		dry[i] = x * float32(fxLevel)
	}
	if k, ok := st.proc.(fx.Keyed); ok {
		k.SetKey(key)
	}
	st.proc.Process(wet, dry)
	th := st.mix * math.Pi / 2
	cd, cw, amp, up := float32(math.Cos(th)), float32(math.Sin(th)), float32(st.amp), float32(1/fxLevel)
	for i := range buf {
		buf[i] = (buf[i]*cd + wet[i]*up*cw) * amp
	}
	if u, ok := st.proc.(interface{ Unanswered() time.Duration }); ok {
		gave = u.Unanswered()
	}
	return gave
}

// runDuck turns buf down as key is loud: the key's level is followed
// with a fast attack and the duck's release, and the gain is 1 less
// Amount of it, at most.
func runDuck(st *fxState, d *Duck, buf, key []float32) {
	rel := math.Exp(-1 / (math.Max(d.Release, 0.01) * SampleRate))
	att := math.Exp(-1 / (0.002 * SampleRate))
	for i := 0; i+1 < len(buf); i += 2 {
		var k float64
		if key != nil {
			k = math.Max(math.Abs(float64(key[i])), math.Abs(float64(key[i+1])))
		}
		if k > st.env {
			st.env = k + (st.env-k)*att
		} else {
			st.env = k + (st.env-k)*rel
		}
		g := float32(1 - d.Amount*math.Min(1, st.env/duckFull))
		buf[i] *= g
		buf[i+1] *= g
	}
}

// duckFull is how loud (at Glicol's levels) the chain listened to must be
// for a duck to turn the other down all the way it says.
const duckFull = 0.25

// chainKeyNames are the chains some effect listens to: their sound is
// kept each block for it.
func (e *Engine) chainKeyNames() map[string]bool {
	var out map[string]bool
	add := func(k string) {
		if k == "" {
			return
		}
		if out == nil {
			out = map[string]bool{}
		}
		out[k] = true
	}
	for _, cp := range e.chainPlugs {
		for _, f := range cp.FX {
			add(f.Key)
		}
	}
	for _, b := range e.buses {
		add(b.def.Key)
	}
	return out
}

// keepKey keeps chain name's sound of this block, as its notes and fader
// make it (muted or not), at Glicol's levels, for the effects that listen
// to it.
func (e *Engine) keepKey(name string, buf []float32) {
	if e.chainKeys == nil {
		e.chainKeys = map[string][]float32{}
	}
	k := e.chainKeys[name]
	if cap(k) < len(buf) {
		k = make([]float32, len(buf))
	}
	k = k[:len(buf)]
	level := float32(1)
	if t := e.tracks[name]; t != nil {
		level = float32(t.level)
	}
	for i, x := range buf {
		k[i] = x * level * float32(fxLevel)
	}
	e.chainKeys[name] = k
	e.keysAt[name] = e.samples
}

// keyOf is the sound of the chain listened to for this block, or nil.
func (e *Engine) keyOf(name string) []float32 {
	if name == "" || e.keysAt[name] != e.samples {
		return nil
	}
	return e.chainKeys[name]
}

// runChainFX puts a chain's sound through its effects, in order.
func (e *Engine) runChainFX(name string, cp ChainPlug, buf []float32, fx plugin.FXHost) {
	if len(cp.FX) == 0 && fx != nil { // plug-ins named only by Effects
		for _, f := range cp.Effects {
			fx.Process(f, buf, nil)
		}
		return
	}
	states := e.chainFX[name]
	if len(states) != len(cp.FX) {
		states = make([]*fxState, len(cp.FX))
		copy(states, e.chainFX[name])
	}
	for i, f := range cp.FX {
		key := e.keyOf(f.Key)
		switch {
		case f.Plugin != "":
			if fx != nil {
				fx.Process(f.Plugin, buf, key) // not ready, or late: the sound goes by unchanged
			}
		case f.Duck != nil:
			if states[i] == nil || states[i].name != "duck" {
				states[i] = &fxState{name: "duck"}
			}
			runDuck(states[i], f.Duck, buf, key)
		case f.FX != "":
			states[i] = e.builtinFX(states[i], f.FX, f.Opts, false)
			e.tickGave += runBuiltin(states[i], buf, key)
		}
	}
	if e.chainFX == nil {
		e.chainFX = map[string][]*fxState{}
	}
	e.chainFX[name] = states
}

// sendToBuses adds a chain's sound (out, scaled by scale) to the buses it
// sends to, as gr leaves it: its fader, gliding as the fader does; nothing
// from a chain muted, or one a song's section leaves out; and a stem of
// another track still hears what it sends.
func (e *Engine) sendToBuses(sends []ChainSend, out []float32, scale float32, n int, gr gainRamp) {
	if len(sends) == 0 || (gr.from == 0 && gr.to == 0) {
		return
	}
	for _, s := range sends {
		b := e.buses[s.Bus]
		if b == nil {
			continue
		}
		lv := scale * float32(s.Level)
		for i := 0; i < n; i++ {
			g := gr.gain(i) * lv
			b.in[2*i] += out[2*i] * g
			b.in[2*i+1] += out[2*i+1] * g
		}
	}
}

// runBuses makes each bus's sound from what was sent to it, and adds it
// to its track. e.mu is held.
func (e *Engine) runBuses(mix []float32, n int, gains map[int]gainRamp, metered map[int][]float32, filtered map[int]*track) {
	var fx plugin.FXHost
	if e.plugins != nil {
		fx, _ = e.plugins.(plugin.FXHost)
	}
	for _, name := range e.busOrder {
		b := e.buses[name]
		t := e.tracks[name]
		if b == nil || t == nil {
			continue
		}
		key := e.keyOf(b.def.Key)
		buf := b.in[:2*n]
		if b.def.Plugin != "" {
			if fx == nil || !fx.Process(b.def.Plugin, buf, key) {
				clear(buf) // no effect to hear: the bus is silent
			}
		} else {
			e.tickGave += runBuiltin(b.fx, buf, key)
		}
		gr := gains[t.id]
		dry := mix
		if filtered[t.id] != nil {
			dry = t.filter.buf
		}
		mb := metered[t.id]
		for i := 0; i < n; i++ {
			g := gr.gain(i)
			l, r := buf[i*2]*g, buf[i*2+1]*g
			dry[i*2] += l
			dry[i*2+1] += r
			if mb != nil {
				mb[i*2] += l
				mb[i*2+1] += r
			}
		}
	}
}

// clearBuses readies each bus to be sent this block's sound.
func (e *Engine) clearBuses(n int) {
	for _, b := range e.buses {
		if cap(b.in) < 2*n {
			b.in = make([]float32, 2*n)
		}
		b.in = b.in[:2*n]
		clear(b.in)
	}
}

// gainRamp is a track's gain over a block: where it starts and where it
// goes, from frame at of the block on (a section of a song starting there).
type gainRamp struct {
	from, to float32
	at       int
}

// gain is the gain at frame i of the block.
func (gr gainRamp) gain(i int) float32 {
	if gr.from == gr.to {
		return gr.to
	}
	if i < gr.at {
		return gr.from
	}
	return ramp(gr.from, gr.to, i-gr.at)
}

// SilenceFrom has the tracks named silent (nil: none silent) from sample
// at of the engine's clock on, to the frame: the chains not in a song's
// section. A later call before then takes its place; one that is due, and
// waits only for the next block, is kept.
func (e *Engine) SilenceFrom(at int64, names map[string]bool) { e.SectionFrom(at, names, 1) }

// SectionFrom is SilenceFrom that also has every chain at level times its
// own from then on (1: as it is), as a song's section can.
func (e *Engine) SectionFrom(at int64, names map[string]bool, level float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if at <= e.samples {
		e.gate, e.gates, e.gateLevel = names, nil, float32(level)
		return
	}
	e.gates = slices.DeleteFunc(e.gates, func(g gateChange) bool { return g.at > e.samples })
	e.gates = append(e.gates, gateChange{at, names, float32(level)})
}

// gateChange is the tracks silent from a sample on.
type gateChange struct {
	at     int64
	silent map[string]bool
	level  float32 // what every chain's level is multiplied by
}

// gateFor is the tracks silenced in the block of n frames about to be
// made, those silenced before it, and the frame the change is on. A chain
// the change leaves out has the notes its instrument holds ended there.
// e.mu is held.
func (e *Engine) gateFor(n int) (now, before map[string]bool, at int) {
	before = e.gate
	if len(e.gates) > 0 && e.gates[0].at < e.samples+int64(n) {
		at = max(0, int(e.gates[0].at-e.samples))
		e.gate, e.gateLevel, e.gates = e.gates[0].silent, e.gates[0].level, e.gates[1:]
		for name := range e.gate {
			if !before[name] {
				e.endInstrumentNotes(name, at)
			}
		}
	}
	return e.gate, before, at
}

// gatedAt says whether a song's section leaves chain out at sample at of
// the engine's clock: a note there is not played, as the chain is not
// heard, so nothing it starts rings on into the section after. e.mu is
// held.
func (e *Engine) gatedAt(chain string, at int64) bool {
	for i := len(e.gates) - 1; i >= 0; i-- {
		if at >= e.gates[i].at {
			return e.gates[i].silent[chain]
		}
	}
	return e.gate[chain]
}

// endInstrumentNotes ends the notes chain's instrument plug-in holds, at
// frame off of the block. e.mu is held.
func (e *Engine) endInstrumentNotes(chain string, off int) {
	inst := e.chainPlugs[chain].Instrument
	if inst == "" || e.plugins == nil {
		return
	}
	kept := e.plugOffs[:0]
	for _, o := range e.plugOffs {
		if o.name == inst {
			e.plugins.Note(o.name, false, o.key, 0, off)
			continue
		}
		kept = append(kept, o)
	}
	e.plugOffs = kept
}

// BeatAt is the beat of the engine's grid at a sample of its clock, and
// SampleAtBeat the sample a beat falls on.
func (e *Engine) BeatAt(sample int64) float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.beatAt(sample)
}

// SampleAtBeat is BeatAt the other way round: the sample a beat is heard at.
func (e *Engine) SampleAtBeat(beat float64) int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sampleAtBeat(beat)
}

// Rendered is the sample of the engine's clock made up to: what is
// scheduled from it on is not made yet.
func (e *Engine) Rendered() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.samples
}

// PlayPreview plays a sound made elsewhere (a Sounds page preview, already
// at the output's level) once, from the next block, in place of any
// preview still playing.
func (e *Engine) PlayPreview(left, right []float32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.previewL, e.previewR, e.previewPos = left, right, 0
}

// StopPreview ends a preview playing.
func (e *Engine) StopPreview() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.previewL, e.previewR = nil, nil
}

// addPreview adds this block of the preview to mix. e.mu is held.
func (e *Engine) addPreview(mix []float32, n int) {
	if e.previewL == nil {
		return
	}
	for i := 0; i < n && e.previewPos < len(e.previewL); i++ {
		mix[2*i] += e.previewL[e.previewPos] / outScale // through the master, as it was made
		mix[2*i+1] += e.previewR[e.previewPos] / outScale
		e.previewPos++
	}
	if e.previewPos >= len(e.previewL) {
		e.previewL, e.previewR = nil, nil
	}
}
