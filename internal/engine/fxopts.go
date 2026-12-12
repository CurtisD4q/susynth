package engine

import (
	"math"
	"strings"
)

// The built-in effects' options, as a chain's or a bus's comment gives
// them (chainfx.go): times in beats, made seconds here.

func opt(o map[string]float64, k string, d float64) float64 {
	if v, ok := o[k]; ok {
		return v
	}
	return d
}

// fxOptions are an effect's options as it is made: beats made seconds,
// and, rendering offline, pitch_shift at its high quality unless the code
// chose (its 85 ms of delay is made up for, and nobody plays along to a
// render).
func (e *Engine) fxOptions(name string, o map[string]float64, bpm float64) map[string]float64 {
	out := scaleBeats(o, bpm)
	if name, _, _ := strings.Cut(name, "\x1f"); name == "pitch_shift" && e.offline.Load() {
		if _, set := out["quality"]; !set {
			out["quality"] = 1
		}
	}
	return out
}

// scaleBeats gives the effect its time options in seconds.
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

// fxLevel is the level the effects' DSP was made for, against the
// engine's own mix: they hear the sound this much louder, and give it
// back as much quieter.
const fxLevel = float64(outScale)

func clampF(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }
