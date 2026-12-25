package engine

import (
	"math"
	"slices"
)

// TrackMix is a track's place in the mix: its fader (1 is as the chain
// plays, up to 1.5), whether it is muted, and how far its filter is closed
// (0 open, to FilterSteps).
type TrackMix struct {
	Level  float64 `json:"level"`
	Mute   bool    `json:"mute,omitempty"`
	Filter int     `json:"filter,omitempty"`
}

// MixSnapshot is a mix kept to go back to: the master mixer's controls and
// where each track was, by name.
type MixSnapshot struct {
	Master MixerSet            `json:"master,omitempty"`
	Tracks map[string]TrackMix `json:"tracks,omitempty"`
}

// Hits are the changes that put the mix as the snapshot has it, on sample
// at: the master's controls, and each of its tracks' fader, mute and
// filter. A track the snapshot has that is not playing then is let be.
func (m MixSnapshot) Hits(at int64) []Hit {
	var out []Hit
	if len(m.Master) > 0 {
		out = append(out, Hit{At: at, Mix: m.Master})
	}
	names := make([]string, 0, len(m.Tracks))
	for name := range m.Tracks {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		t := m.Tracks[name]
		mute := 0.0
		if t.Mute {
			mute = 1
		}
		out = append(out,
			Hit{At: at, TrackCtl: &TrackCtl{Name: name, Op: "level", Value: t.Level}},
			Hit{At: at, TrackCtl: &TrackCtl{Name: name, Op: "mute", Value: mute}},
			Hit{At: at, TrackCtl: &TrackCtl{Name: name, Op: "filter", Value: FilterHz(t.Filter)}})
	}
	return out
}

// SetSnapshots gives the engine the mixes kept by name with the song that
// plays: what a set's // move BEAT snapshot NAME lines go to.
func (e *Engine) SetSnapshots(m map[string]MixSnapshot) {
	e.mu.Lock()
	e.snapshots = m
	e.mu.Unlock()
}

// Snapshots are the mixes kept by name with the song that plays.
func (e *Engine) Snapshots() map[string]MixSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshots
}

// SetStartMix gives the mix a song's tracks start from, by name: a track
// begins there each time it starts playing, where without one it begins
// with its fader at 1, unmuted and unfiltered. Tracks already playing stay
// as they are. nil: none.
func (e *Engine) SetStartMix(mix map[string]TrackMix) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.startMix = nil
	for name, m := range mix {
		if e.startMix == nil {
			e.startMix = map[string]TrackMix{}
		}
		if math.IsNaN(m.Level) {
			m.Level = 1
		}
		m.Level = math.Max(0, math.Min(1.5, m.Level))
		m.Filter = max(0, min(FilterSteps, m.Filter))
		e.startMix[name] = m
	}
}

// TrackMixes is where each track that is playing is in the mix, by name.
// The old set's tracks, during a mix from one set to the next, are left
// out.
func (e *Engine) TrackMixes() map[string]TrackMix {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]TrackMix{}
	for name, t := range e.tracks {
		if t.id > 0 && !isOld(name) {
			out[name] = TrackMix{Level: t.level, Mute: t.mute, Filter: t.fstep}
		}
	}
	return out
}

// Controls are the mixer's settings by the names SetMixer takes.
func (m Mixer) Controls() MixerSet {
	on := func(b bool) float64 {
		if b {
			return 1
		}
		return 0
	}
	return MixerSet{"volume": m.Amp, "drive": PreAmpToDrive(m.PreAmp), "hpf": m.HPF, "lpf": m.LPF,
		"mono": on(m.ForceMono), "swap": on(m.InvertStereo), "limiter": on(!m.LimiterBypass)}
}

// trimMost is the most a trim turns a track up or down, in dB.
const trimMost = 96

// SetTrims gives tracks a gain of their own, by name, in dB, on top of
// their faders (a set's // CHAIN gain lines): what reaches the mix and the
// buses is the chain's sound times its fader times its trim. A track not
// named has none. A gain line is held to 24 dB where it is read; a trim may
// be more, as a set being mixed out has its section's level in it too.
func (e *Engine) SetTrims(db map[string]float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.trims = nil
	for name, d := range db {
		if math.IsNaN(d) || d == 0 {
			continue
		}
		if e.trims == nil {
			e.trims = map[string]float32{}
		}
		e.trims[name] = float32(math.Pow(10, math.Max(-trimMost, math.Min(trimMost, d))/20))
	}
}

// trimOf is track t's trim, 1 for none.
func (e *Engine) trimOf(t *track) float32 {
	if g, ok := e.trims[t.name]; ok {
		return g
	}
	return 1
}
