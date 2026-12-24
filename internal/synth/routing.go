package synth

import (
	"maps"
	"math"

	"github.com/CurtisD4q/susynth/internal/fx"
)

// Routing is what the engine has that sits where an effect sits and
// changes no sound: it records what passes, or stands where a copy of the
// sound would be sent elsewhere. These are the program's own, and stay in
// it when the effects that change sound come from a module.
type Routing struct{}

// routes are Routing's names, sorted.
var routes = []string{"record", "scope_out", "sound_out", "sound_out_stereo"}

func (Routing) Names() []string                   { return append([]string(nil), routes...) }
func (Routing) DefaultMix(string) float64         { return 1 }
func (Routing) FromHz(string, map[string]float64) {}

func (Routing) New(name string, sr float64, o map[string]float64) fx.Unit {
	switch name {
	case "record":
		r := &recordRoute{sr: sr, o: map[string]float64{"buffer": 0, "seconds": 8, "skip": 0}}
		r.Set(o)
		return r
	case "scope_out", "sound_out", "sound_out_stereo":
		// a copy of the sound would go to a scope or an audio output the
		// program does not have; the sound itself goes on as it is
		return passRoute{}
	}
	return nil
}

// passRoute lets the sound through as it is.
type passRoute struct{}

func (passRoute) Set(map[string]float64)    {}
func (passRoute) KillDelay() float64        { return 0 }
func (passRoute) Process(out, in []float32) { copy(out, in) }

// recordRoute writes what passes through into a buffer, once from the
// start, and lets the sound go on. skip is seconds of sound to let pass
// before it starts writing: live input arrives late, and skipping that
// much lines the recording up with the beat.
type recordRoute struct {
	sr   float64
	o    map[string]float64
	buf  *Sample
	pos  int
	skip int
	init bool
}

func (r *recordRoute) Set(o map[string]float64) { maps.Copy(r.o, o) }
func (r *recordRoute) KillDelay() float64       { return 0 }

func (r *recordRoute) Process(out, in []float32) {
	if r.buf == nil {
		r.buf = RegisterBuffer(int(r.o["buffer"]), r.o["seconds"])
	}
	if !r.init {
		r.init = true
		r.skip = int(math.Max(0, r.o["skip"]) * r.sr)
	}
	for i := 0; i+1 < len(in); i += 2 {
		if r.skip > 0 {
			r.skip--
			continue
		}
		if r.pos < len(r.buf.Data) {
			r.buf.Data[r.pos], r.buf.Right[r.pos] = in[i], in[i+1]
			r.pos++
		}
	}
	copy(out, in)
}
