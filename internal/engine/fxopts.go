package engine

import "math"

// The built-in effects' options, as a chain's or a bus's comment gives
// them (chainfx.go): times in beats, made seconds here.

func opt(o map[string]float64, k string, d float64) float64 {
	if v, ok := o[k]; ok {
		return v
	}
	return d
}

// scaleBeats gives the effect its options as the code has them, its times in seconds. A render
// and what is heard live are given the same: nothing is added here for either.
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
