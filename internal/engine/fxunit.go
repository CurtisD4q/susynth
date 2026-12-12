package engine

import (
	"maps"
	"math"
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// Effect units are Sonic Pi's with_fx: an effect that reads a bus of its own
// and writes to the bus outside it. Notes and samples started inside the block
// are written to the unit's bus; units inside units feed their parent's bus.
// A unit outlives its block while its sounds ring, then for its kill delay.

// UnitOp is a change to the effect units, carried by a Hit.
type UnitOp struct {
	Op     string // "open", "close", "ctl" or "kill"
	ID     int64
	Parent int64 // open: the unit it sits inside (0: the track)
	Name   string
	Key    string // open, bus: the loop whose sound is the effect's sidechain
	Opts   map[string]float64
	BPM    float64 // open: the tempo its time options are in beats of
}

// FXUnitNames lists the effects that run as units, sorted.
func FXUnitNames() []string { return synth.FXUnits() }

type fxUnit struct {
	id, parent int64
	name       string
	track      string
	proc       synth.FX
	preAmp     float64
	amp        float64
	preMix     float64
	mix        float64
	in, wet    []float32
	closed     bool
	closeAt    int64
	lastBusy   int64
	dead       bool
	bpm        float64
	dry        []float32
	lag        []float32 // the input held back by the effect's latency (interleaved)
	lagAt      int

	// a plug-in's unit is shared by every block that opens it (plugfx.go):
	// the other ids it answers to, and how many blocks are open
	more  []int64
	opens int

	// a bus (bus :name, :reverb) stays until Stop, whether or not anything
	// is being sent to it
	bus bool

	// key is the loop the effect listens to in place of its own input
	// (sidechain:), and keyBuf that loop's sound at the level effects hear
	depth int       // how deep it is nested this block (runUnits)
	heard []float32 // what it heard this block, cleared once its sound has joined

	key    string
	keyBuf []float32

	// delay compensation (pdc.go): how late the sound reaching this unit
	// is, and the delays that line up what is less late
	inLat   int
	inHold  pdcDelay // on the notes played straight into it
	outHold pdcDelay // on what it sends on
}

// delayed returns the input as it was the effect's latency ago, so the dry
// sound lines up with an oversampled effect's output.
func (u *fxUnit) delayed(in []float32) []float32 {
	l, ok := u.proc.(interface{ Latency() int })
	if !ok || l.Latency() == 0 {
		return in
	}
	n := 2 * l.Latency()
	if len(u.lag) != n {
		u.lag, u.lagAt = make([]float32, n), 0
	}
	for k, x := range in {
		in[k], u.lag[u.lagAt] = u.lag[u.lagAt], x
		u.lagAt = (u.lagAt + 1) % n
	}
	return in
}

func opt(o map[string]float64, k string, d float64) float64 {
	if v, ok := o[k]; ok {
		return v
	}
	return d
}

func (e *Engine) unitOp(h Hit) {
	op := h.Unit
	if name, key, ok := strings.Cut(op.Name, "\x1f"); ok { // the name carries the sidechain's loop
		o := *op
		o.Name, o.Key = name, key
		op = &o
		h.Unit = op
	}
	switch op.Op {
	case "open":
		bpm := op.BPM
		if bpm <= 0 {
			bpm = e.bpm
		}
		if strings.HasPrefix(op.Name, plugUnitPrefix) {
			e.openPlugUnit(h, bpm)
			return
		}
		proc := h.proc
		if proc == nil || h.procBPM != bpm { // not made ahead, or the tempo has moved since
			proc = synth.NewFX(op.Name, SampleRate, e.fxOptions(op.Name, op.Opts, bpm))
		}
		if proc == nil {
			return
		}
		u := &fxUnit{id: op.ID, parent: op.Parent, name: op.Name, track: h.Track, proc: proc,
			preAmp: opt(op.Opts, "pre_amp", 1), amp: opt(op.Opts, "amp", 1),
			preMix: clampF(opt(op.Opts, "pre_mix", 1), 0, 1), mix: clampF(opt(op.Opts, "mix", synth.FXDefaultMix(op.Name)), 0, 1),
			lastBusy: h.At, bpm: bpm, key: op.Key}
		e.units = append(e.units, u)
		if e.unitIdx == nil {
			e.unitIdx = map[int64]*fxUnit{}
		}
		e.unitIdx[u.id] = u
	case "bus":
		if u := e.unitIdx[op.ID]; u != nil && u.name == op.Name { // there already: its options change
			u.key = op.Key
			e.applyUnitOpts(u, op.Opts)
			return
		}
		bpm := op.BPM
		if bpm <= 0 {
			bpm = e.bpm
		}
		h.Track = "" // a bus belongs to no loop: stopping one leaves it
		bus := *op
		bus.Parent = 0
		if _, ok := bus.Opts["mix"]; !ok { // only the effect's own sound
			bus.Opts = maps.Clone(bus.Opts)
			if bus.Opts == nil {
				bus.Opts = map[string]float64{}
			}
			bus.Opts["mix"] = 1
		}
		h.Unit = &bus
		if strings.HasPrefix(op.Name, plugUnitPrefix) {
			e.openPlugUnit(h, bpm)
		} else if proc := synth.NewFX(op.Name, SampleRate, e.fxOptions(op.Name, bus.Opts, bpm)); proc != nil {
			u := &fxUnit{id: op.ID, name: op.Name, proc: proc, preAmp: 1, amp: 1, preMix: 1, mix: 1, lastBusy: h.At, bpm: bpm, key: op.Key}
			e.units = append(e.units, u)
			if e.unitIdx == nil {
				e.unitIdx = map[int64]*fxUnit{}
			}
			e.unitIdx[u.id] = u
			e.applyUnitOpts(u, bus.Opts)
		}
		if u := e.unitIdx[op.ID]; u != nil {
			u.bus = true
		}
	case "close":
		if u := e.unitIdx[op.ID]; u != nil {
			if u.opens > 1 { // a shared unit: other blocks still have it open
				u.opens--
				return
			}
			u.opens = 0
			u.closed, u.closeAt = true, h.At
		}
	case "ctl":
		if u := e.unitIdx[op.ID]; u != nil {
			if v, ok := op.Opts["pre_amp"]; ok {
				u.preAmp = v
			}
			if v, ok := op.Opts["amp"]; ok {
				u.amp = v
			}
			if v, ok := op.Opts["pre_mix"]; ok {
				u.preMix = clampF(v, 0, 1)
			}
			if v, ok := op.Opts["mix"]; ok {
				u.mix = clampF(v, 0, 1)
			}
			u.proc.Set(scaleBeats(op.Opts, u.bpm))
		}
	case "kill":
		if u := e.unitIdx[op.ID]; u != nil {
			e.dropUnit(u)
		}
	}
}

// scaleBeats gives the effect its time options in seconds.
// fxOptions are an effect's options as its unit is made: beats made
// seconds, and, rendering offline, pitch_shift at its high quality unless
// the code chose (its 85 ms of delay is made up for, and nobody plays
// along to a render).
func (e *Engine) fxOptions(name string, o map[string]float64, bpm float64) map[string]float64 {
	out := scaleBeats(o, bpm)
	if name, _, _ := strings.Cut(name, "\x1f"); name == "pitch_shift" && e.offline.Load() {
		if _, set := out["quality"]; !set {
			out["quality"] = 1
		}
	}
	return out
}

func scaleBeats(o map[string]float64, bpm float64) map[string]float64 {
	out := make(map[string]float64, len(o))
	for k, v := range o {
		switch k {
		case "phase", "decay", "max_phase", "attack", "release":
			v = v * 60 / bpm
		}
		out[k] = v
	}
	return out
}

func (e *Engine) dropUnit(u *fxUnit) {
	u.dead = true
	delete(e.unitIdx, u.id)
	for _, id := range u.more {
		delete(e.unitIdx, id)
	}
}

// unitFor is the live unit a sound writes to, or nil.
func (e *Engine) unitFor(id int64) *fxUnit {
	if id == 0 {
		return nil
	}
	return e.unitIdx[id]
}

// buf returns the unit's input bus for a block of n frames (cleared).
func (u *fxUnit) buf(n int) []float32 {
	if len(u.in) != n*2 {
		u.in = make([]float32, n*2)
		u.wet = make([]float32, n*2)
	}
	return u.in
}

// runUnits runs every unit, the newest first (so a unit inside another feeds
// it before it runs), into mix or the unit around it, then frees the ones
// that are done.
func (e *Engine) runUnits(mix []float32, n int) {
	if len(e.units) == 0 {
		e.pdcIn = 0
		e.pdcMaster.run(mix, 0)
		return
	}
	end := e.samples + int64(n)
	e.unitLate, e.renderN = e.compensate(mix, n), n
	if e.unitFn == nil {
		e.unitFn = func(i int) { e.runUnit(e.levelUnits[i]) }
	}
	// An effect hears what its loop and the effects nested in it make,
	// so the deepest run first. Effects at one depth are made side by
	// side on the cores; then each result joins what it is nested in, in
	// the order they always did. A plug-in's effect (which talks to its
	// helper) and record (which writes a shared buffer) are made on this
	// thread, while the others are made on the rest.
	e.unitJob.shared = e.sharing()
	deepest := 0
	for _, u := range e.units {
		u.depth = 0
		for p := e.unitFor(u.parent); p != nil && u.depth < len(e.units); p = e.unitFor(p.parent) {
			u.depth++
		}
		deepest = max(deepest, u.depth)
	}
	for d := deepest; d >= 0; d-- {
		par, here := e.levelUnits[:0], e.levelHere[:0]
		for i := len(e.units) - 1; i >= 0; i-- {
			u := e.units[i]
			if u.dead || u.depth != d {
				continue
			}
			if _, plug := u.proc.(*plugFX); plug || u.name == "record" {
				here = append(here, u)
			} else {
				par = append(par, u)
			}
		}
		e.levelUnits, e.levelHere = par, here
		var first func()
		if len(here) > 0 {
			first = func() {
				for _, u := range e.levelHere {
					e.runUnit(u)
				}
			}
		}
		workPool.share(&e.unitJob, len(par), e.rtNow, first, e.unitFn)
		for i := len(e.units) - 1; i >= 0; i-- {
			u := e.units[i]
			if u.dead || u.depth != d {
				continue
			}
			out := mix
			if p := e.unitFor(u.parent); p != nil {
				out = p.buf(n)
			}
			for k, w := range u.wet {
				out[k] += w
			}
			clear(u.heard)
		}
	}
	live := e.units[:0]
	for _, u := range e.units {
		if !u.dead && e.unitDone(u, end) {
			e.dropUnit(u)
		}
		if !u.dead {
			live = append(live, u)
		}
	}
	e.units = live
}

// unitDone: its block has ended, nothing is playing into it, and it has
// waited out its kill delay.
func (e *Engine) unitDone(u *fxUnit, end int64) bool {
	if u.bus || !u.closed || end < u.closeAt {
		return false
	}
	busy := false
	for _, v := range e.voices {
		if u.has(v.Bus) && !v.Done() {
			busy = true
			break
		}
	}
	if !busy {
		for _, c := range e.units {
			if u.has(c.parent) && !c.dead {
				busy = true
				break
			}
		}
	}
	if !busy {
		for _, o := range e.plugOffs { // a plug-in instrument holding a note into it
			for _, p := range e.plugParts {
				busy = busy || p.name == o.name && u.has(p.bus)
			}
		}
	}
	if busy {
		u.lastBusy = end
		return false
	}
	return float64(end-u.lastBusy) >= u.proc.KillDelay()*SampleRate
}

// killUnits frees the units of a track (all of them for "").
func (e *Engine) killUnits(track string) {
	for _, u := range e.units {
		if track == "" || u.track == track {
			e.dropUnit(u)
		}
	}
}

// spLevel is how Sonic Pi's levels sit against the engine's own.
const spLevel = float64(outScale)

func clampF(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

// sendBuf is one bus a sound is sent to: the bus's input, and how much.
type sendBuf struct {
	buf   []float32
	level float32
}

// sendBufs finds the buses a sound's sends go to; a bus that is gone
// (Stop) takes nothing.
func (e *Engine) sendBufs(sends []synth.Send, n int) []sendBuf {
	if len(sends) == 0 {
		return nil
	}
	out := make([]sendBuf, 0, len(sends))
	for _, s := range sends {
		if u := e.unitFor(s.Bus); u != nil && u.bus {
			out = append(out, sendBuf{u.buf(n), s.Level})
		}
	}
	return out
}

// keyedTracks gives each loop some effect listens to a buffer for its
// sound this block, by track id, with the level to write it at: the
// loop's own fader, whatever its mute or solo.
func (e *Engine) keyedTracks(n int) map[int]sendBuf {
	var out map[int]sendBuf
	for _, u := range e.units {
		if u.dead || u.key == "" {
			continue
		}
		t := e.tracks[u.key]
		if t == nil || t.id <= 0 {
			continue
		}
		if _, ok := out[t.id]; ok {
			continue
		}
		if len(t.kbuf) != n*2 {
			t.kbuf = make([]float32, n*2)
		} else {
			clear(t.kbuf)
		}
		t.kbufAt = e.samples
		if out == nil {
			out = map[int]sendBuf{}
		}
		out[t.id] = sendBuf{t.kbuf, float32(t.level * 0.8)}
	}
	return out
}

// keyFor is the sound of the loop a unit's effect listens to, for this
// block, at the level effects hear. A loop that is not playing is
// silence, so nothing is ducked.
func (e *Engine) keyFor(u *fxUnit, n int) []float32 {
	if len(u.keyBuf) != n*2 {
		u.keyBuf = make([]float32, n*2)
	}
	clear(u.keyBuf)
	if t := e.tracks[u.key]; t != nil && len(t.kbuf) == n*2 && t.kbufAt == e.samples {
		for i, v := range t.kbuf {
			u.keyBuf[i] = v * float32(spLevel)
		}
	}
	return u.keyBuf
}

// runUnit makes one effect's sound for the block, from what it has heard,
// into u.wet: all of what the effects loop did for it but join it to what
// it is nested in. It touches only the unit itself, and reads what nothing
// writes while effects are made, so units at one depth can run at once.
func (e *Engine) runUnit(u *fxUnit) {
	n := e.renderN
	in := u.buf(n)
	if u.preAmp != 1 {
		for k := range in {
			in[k] *= float32(u.preAmp)
		}
	}
	// Sonic Pi's def-fx: the effect hears pre_mix of the sound, the rest
	// goes round it, and an equal-power cross-fade (mix) joins the
	// unprocessed sound to the result.
	pm := float32(u.preMix)
	// The effects run at Sonic Pi's levels (the mix inside the engine is
	// 1/outScale louder, and the master brings it back).
	up := float32(1 / spLevel)
	if cap(u.dry) < len(in) {
		u.dry = make([]float32, len(in))
	}
	dry := u.dry[:len(in)]
	for k := range in {
		dry[k] = in[k] * pm * float32(spLevel)
	}
	if k, ok := u.proc.(synth.Keyed); ok && u.key != "" {
		k.SetKey(e.keyFor(u, n))
	}
	u.proc.Process(u.wet, dry)
	in = u.delayed(in) // after the effect has heard it
	th := u.mix * math.Pi / 2
	cd, cw, amp := float32(math.Cos(th)), float32(math.Sin(th)), float32(u.amp)
	by := 1 - pm
	for k := range in {
		w := u.wet[k]*up + in[k]*by
		u.wet[k] = (in[k]*cd + w*cw) * amp
	}
	if e.unitLate { // held back to meet the latest sound where it joins
		to := e.pdcIn
		if p := e.unitFor(u.parent); p != nil {
			to = p.inLat
		}
		u.outHold.run(u.wet, to-u.inLat-unitLatency(u))
	}
	u.heard = in
}
