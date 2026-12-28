package ui

import (
	"fmt"
	"math"
	"sync"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// A preview on the Sounds page is the sound's example played by Glicol: it
// is made offline, on an engine of its own, then played once beside
// whatever the set is playing. What a preview made is kept, so a second
// Enter plays at once.

// previewBars is how much of an example a preview plays.
const previewBars = 2

// previewMax is the longest a preview plays, in seconds, at a slow tempo.
const previewMax = 5.0

var previews struct {
	sync.Mutex
	made map[string][2][]float32
}

// makePreview renders code for its preview: two bars at its tempo, the
// end faded out.
func makePreview(in tongue, code string) ([]float32, []float32, error) {
	previews.Lock()
	if p, ok := previews.made[in.name+"\x00"+code]; ok {
		previews.Unlock()
		return p[0], p[1], nil
	}
	previews.Unlock()
	bpm := 120.0
	if b := songmodel.For(in.run.Reader(), code).Tempo; b != 0 {
		bpm = b
	}
	secs := math.Min(previewMax, previewBars*float64(engine.BeatsPerCycle)*60/bpm)
	var l, r []float32
	notes, err := live.RenderIn(in.run, engine.New(), paths.CacheDir(), code, secs, func(b []float32) error {
		for i := 0; i+1 < len(b); i += 2 {
			l, r = append(l, b[i]), append(r, b[i+1])
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	for _, n := range notes {
		if n.Kind == "err" {
			return nil, nil, fmt.Errorf("%s", n.Text)
		}
	}
	fade := min(len(l), engine.SampleRate/20)
	for i := 0; i < fade; i++ {
		g := float32(i) / float32(fade)
		l[len(l)-1-i] *= g
		r[len(r)-1-i] *= g
	}
	previews.Lock()
	if previews.made == nil {
		previews.made = map[string][2][]float32{}
	}
	previews.made[in.name+"\x00"+code] = [2][]float32{l, r}
	previews.Unlock()
	return l, r, nil
}

// previewSound plays a sound's example: made in the background the first
// time, then played on the engine.
func (a *App) previewSound(it soundItem) {
	if it.missing != "" {
		a.say(it.missing, true)
		return
	}
	a.say("▶ "+it.name+"…", false)
	eng, in := a.eng, a.tongue()
	if in.run == nil { // its sets are not played
		in = tongue{chosen.Name, chosen.Runner()}
	}
	go func() {
		l, r, err := makePreview(in, it.example)
		if err != nil {
			a.later(it.name+": "+err.Error(), true)
			return
		}
		eng.PlayPreview(l, r)
		a.later("▶ "+it.name+" · i puts it in your set", false)
	}()
}
