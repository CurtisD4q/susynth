package engine

import (
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// with_plugin_fx: an effect unit whose effect is a plug-in. The unit is
// the same as with_fx's (a bus of its own, mix and amp, a tail after the
// block), but its sound is sent out to the plug-in and comes back.
//
// A plug-in is one instance however many times its block runs, so units
// for the same plug-in are one unit: a live_loop that opens it on every
// pass keeps feeding the same reverb, tail and all, rather than a new one.

// plugUnitPrefix marks an effect unit's name as a plug-in's.
const plugUnitPrefix = "plugin:"

type plugFX struct {
	e    *Engine
	name string
	kill float64
	key  []float32 // the sidechain for the next block
}

// SetKey is synth.Keyed's: the plug-in's sidechain input hears key.
func (f *plugFX) SetKey(key []float32) { f.key = key }

// Set passes on the options that are the plug-in's controls (q_<name>).
func (f *plugFX) Set(o map[string]float64) {
	for k, v := range o {
		switch {
		case k == "kill_delay":
			f.kill = clampF(v, 0, 60)
		case strings.HasPrefix(k, "q_") && f.e.plugins != nil:
			f.e.plugins.Set(f.name, k[2:], v, 0)
		}
	}
}

// Process sends the block through the plug-in. While it is loading, has
// failed, or is late, the sound goes by unchanged.
func (f *plugFX) Process(out, in []float32) {
	copy(out, in)
	if h, ok := f.e.plugins.(plugin.FXHost); ok {
		h.Process(f.name, out, f.key)
	}
	f.key = nil
}

func (f *plugFX) KillDelay() float64 { return f.kill }

// Latency is how late the plug-in's sound comes out, so the unit holds the
// unprocessed sound back to meet it.
func (f *plugFX) Latency() int {
	if h, ok := f.e.plugins.(plugin.FXHost); ok {
		return h.Latency(f.name)
	}
	return 0
}

// openPlugUnit opens (or joins) the unit of a plug-in effect.
func (e *Engine) openPlugUnit(h Hit, bpm float64) {
	op := h.Unit
	name := strings.TrimPrefix(op.Name, plugUnitPrefix)
	key := op.Key
	if _, ok := e.plugins.(plugin.FXHost); !ok || name == "" {
		return // no plug-ins here: the block's sound plays without the effect
	}
	if e.unitIdx == nil {
		e.unitIdx = map[int64]*fxUnit{}
	}
	for _, u := range e.units {
		if !u.dead && u.name == op.Name { // already there: this block joins it
			u.more = append(u.more, op.ID)
			u.opens++
			u.closed = false
			u.lastBusy = h.At
			if key != "" {
				u.key = key
			}
			e.unitIdx[op.ID] = u
			e.applyUnitOpts(u, op.Opts)
			return
		}
	}
	proc := &plugFX{e: e, name: name, kill: 4}
	u := &fxUnit{id: op.ID, parent: op.Parent, name: op.Name, track: h.Track, proc: proc,
		preAmp: 1, amp: 1, preMix: 1, mix: 1, lastBusy: h.At, bpm: bpm, opens: 1, key: key}
	e.units = append(e.units, u)
	e.unitIdx[u.id] = u
	e.applyUnitOpts(u, op.Opts)
}

// applyUnitOpts sets a unit's own levels and passes the rest to its effect.
func (e *Engine) applyUnitOpts(u *fxUnit, o map[string]float64) {
	if v, ok := o["pre_amp"]; ok {
		u.preAmp = v
	}
	if v, ok := o["amp"]; ok {
		u.amp = v
	}
	if v, ok := o["pre_mix"]; ok {
		u.preMix = clampF(v, 0, 1)
	}
	if v, ok := o["mix"]; ok {
		u.mix = clampF(v, 0, 1)
	}
	u.proc.Set(scaleBeats(o, u.bpm))
}

// has reports whether id is one of the unit's.
func (u *fxUnit) has(id int64) bool {
	if id == u.id {
		return true
	}
	for _, m := range u.more {
		if m == id {
			return true
		}
	}
	return false
}
