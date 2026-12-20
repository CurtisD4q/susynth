package engine

import (
	"math"
	"time"
)

// The engine keeps a beat grid: which beat falls at which sample, and the
// tempo from there. Bars, the "next beat" a change waits for and MIDI clock
// all come from it. Normally the set's // bpm moves it; when susynth-glicol
// follows a Link session, the session does (live.Seq keeps it in step).

// Grid is the beat grid: Beat falls at At seconds of engine time, and the
// tempo from there is BPM.
type Grid struct {
	At   float64
	Beat float64
	BPM  float64
}

// Grid returns the beat grid as it is now.
func (e *Engine) Grid() Grid {
	e.mu.Lock()
	defer e.mu.Unlock()
	return Grid{At: float64(e.anchorS) / SampleRate, Beat: e.anchorBeat, BPM: e.bpm}
}

// SetGrid replaces the beat grid.
func (e *Engine) SetGrid(g Grid) {
	e.mu.Lock()
	defer e.mu.Unlock()
	bpm, ok := clampBPM(g.BPM)
	if !ok || math.IsNaN(g.At) || math.IsInf(g.At, 0) || math.IsNaN(g.Beat) || math.IsInf(g.Beat, 0) {
		return // not a grid: the one there is stays
	}
	e.anchorS, e.anchorBeat = int64(math.Round(g.At*SampleRate)), g.Beat
	e.bpm = bpm
}

// BeatAt is the grid's beat at t seconds of engine time.
func (g Grid) BeatAt(t float64) float64 { return g.Beat + (t-g.At)*g.BPM/60 }

// TimeAt is the engine time, in seconds, of a beat of the grid.
func (g Grid) TimeAt(beat float64) float64 { return g.At + (beat-g.Beat)*60/g.BPM }

// WallAt is the moment the sound at t seconds of engine time is heard, by
// this machine's clock. ok is false when the engine is not playing to a
// device (a render to a file has no such moment).
func (e *Engine) WallAt(t float64) (at time.Time, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	w := e.wallAt(int64(math.Round(t * SampleRate)))
	return w, !w.IsZero()
}

// SecAt is the engine time, in seconds, of the sound heard at a moment of
// this machine's clock: WallAt the other way round.
func (e *Engine) SecAt(at time.Time) (t float64, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.wallBegin.IsZero() {
		return 0, false
	}
	d := at.Sub(e.wallBegin) - e.heardDelay()
	return float64(e.samplesAtBegin)/SampleRate + d.Seconds(), true
}

// HeardAt is the engine time, in seconds, of the sound the playhead has
// leaving the speakers at moment t: Heard for any moment, to the sample
// (Heard moves on only as blocks are rendered). ok is false while the
// engine is not playing to a device.
func (e *Engine) HeardAt(t time.Time) (float64, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.wallBegin.IsZero() {
		return 0, false
	}
	s := e.samplesAtBegin + int64(t.Sub(e.wallBegin).Seconds()*SampleRate) - e.sinkLate - e.sinkMiss - e.mixLate()
	return float64(s) / SampleRate, true
}

// Heard is the engine time, in seconds, of the sound leaving the speakers
// now: Now less what is rendered but not yet played.
func (e *Engine) Heard() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return float64(e.heardNow()) / SampleRate
}
