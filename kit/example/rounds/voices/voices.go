// Package voices is what sounds the notes of the kit's example language that
// gives notes (kit/example/rounds), as a module's helper has it: two synths and
// two samples, made by sums. It is an example of a voicehelp.Source, and what
// susynth's tests prove the whole road with.
package voices

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sync"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// Source is the voices: bell, which a note of rounds plays unless its set says
// another, and organ; and the samples thud and tick.
type Source struct{}

func (Source) Names() voicehelp.Names {
	return voicehelp.Names{Voices: []string{"bell", "organ"}, Samples: []string{"thud", "tick"}}
}

func (Source) Open(rate int) voicehelp.Voices { return &player{rate: float64(rate)} }

// player is the voices of a set that plays. Its samples are made as a note that
// names one is on its way (Prepare), and kept.
type player struct {
	rate    float64
	mu      sync.Mutex
	samples map[string][]float32
}

func (p *player) Prepare(ev lang.Event) {
	if ev.Drum != "" {
		p.sample(ev.Drum)
	}
}

// sample is the one called name; nil where there is none.
func (p *player) sample(name string) []float32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if x, had := p.samples[name]; had {
		return x
	}
	var x []float32
	chance := rand.New(rand.NewPCG(1, 2))
	for t := 0.0; t < 0.25; t += 1 / p.rate {
		switch name {
		case "thud":
			x = append(x, float32(0.8*math.Exp(-t/0.06)*math.Sin(2*math.Pi*55*t)))
		case "tick":
			x = append(x, float32(0.3*math.Exp(-t/0.01)*(2*chance.Float64()-1)))
		default:
			return nil
		}
	}
	if p.samples == nil {
		p.samples = map[string][]float32{}
	}
	p.samples[name] = x
	return x
}

func (p *player) Start(ev lang.Event) (voicehelp.Voice, error) {
	level := ev.Level
	if level == 0 {
		level = 0.5
	}
	if ev.Drum != "" {
		x := p.sample(ev.Drum)
		if x == nil {
			return nil, fmt.Errorf("the sample %s does not exist", ev.Drum)
		}
		return &recording{x: x, level: float32(level)}, nil
	}
	length := ev.Length
	if length == 0 {
		length = 0.25
	}
	t := &tone{step: 2 * math.Pi * 440 * math.Pow(2, (ev.Pitch-69)/12) / p.rate, held: int(length * p.rate), level: level, rate: p.rate}
	switch ev.Voice {
	case "bell": // dies away as it is held
		t.decay = math.Pow(0.01, 1/(0.6*p.rate))
	case "organ":
		t.decay, t.second = 1, 0.5
	default:
		return nil, fmt.Errorf("the synth %s does not exist", ev.Voice)
	}
	// what the code says of a note beyond that: here, where it is between the
	// sides
	for _, o := range ev.Options {
		if o.Name == "pan" {
			t.pan = max(-1, min(1, o.Value))
		}
	}
	return t, nil
}

// recording is a sample as it plays.
type recording struct {
	x     []float32
	at    int
	level float32
}

func (r *recording) Make(out []float32) (more bool) {
	for i := 0; i+1 < len(out) && r.at < len(r.x); i += 2 {
		out[i] += r.x[r.at] * r.level
		out[i+1] += r.x[r.at] * r.level
		r.at++
	}
	return r.at < len(r.x)
}

// tone is a note of a synth: a sine, with one an octave up as loud as second. It
// lasts for held frames, and then fades for a hundredth of a second.
type tone struct {
	step, phase, second float64
	level, decay        float64
	pan, rate           float64
	held, at            int
}

func (t *tone) Make(out []float32) (more bool) {
	fade := int(t.rate / 100)
	for i := 0; i+1 < len(out); i += 2 {
		if t.at >= t.held+fade {
			return false
		}
		x := t.level * (math.Sin(t.phase) + t.second*math.Sin(2*t.phase)) / (1 + t.second)
		if t.at < 48 { // begins without a click
			x *= float64(t.at) / 48
		}
		if t.at > t.held {
			x *= 1 - float64(t.at-t.held)/float64(fade)
		}
		out[i] += float32(x * min(1, 1-t.pan))
		out[i+1] += float32(x * min(1, 1+t.pan))
		t.phase += t.step
		t.level *= t.decay
		t.at++
	}
	return true
}
