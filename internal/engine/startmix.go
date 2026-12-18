package engine

import "math"

// TrackMix is a track's place in the mix: its fader (1 is as the chain
// plays, up to 1.5), whether it is muted, and how far its filter is closed
// (0 open, to FilterSteps).
type TrackMix struct {
	Level  float64 `json:"level"`
	Mute   bool    `json:"mute,omitempty"`
	Filter int     `json:"filter,omitempty"`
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
