package live

import (
	"math"
	"slices"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// Forecast is a note a heard chain's seq is to play: when (a sample of
// the engine's clock), on which chain, which note (0 for one a ~chain
// names, which cannot be known here), how hard (0: as its chain makes
// it) and for how many beats it is held (0: until its next).
type Forecast struct {
	At    int64
	Chain string
	Note  float64
	Level float64
	Beats float64
	Until int64 // the sample of the chain's next note after it
}

// Forecast is the notes the seqs of the code Glicol plays now are to play
// from sample from up to to of the engine's clock: each heard chain's seq
// steps, bar after bar, from where its bar began. It is what the piano
// roll shows coming. It is a forecast: a change of code or section, a
// mute, or a seq that a ~chain moves changes what is played, and the
// notes as played are what the roll shows once they are.
func (s *Seq) Forecast(from, to int64) []Forecast {
	if s == nil || s.feed == nil || to <= from {
		return nil
	}
	return s.feed.forecast(from, to)
}

func (f *feed) forecast(from, to int64) []Forecast {
	// from what the feed last published: a block being made holds f.mu,
	// and what draws the forecast is not to wait for it
	p := f.plan.Load()
	bpm := math.Float64frombits(f.planBPM.Load())
	if p == nil || !f.planReady.Load() || bpm <= 0 {
		return nil
	}
	ahead, steps, anchors := f.planAhead.Load(), p.steps, p.anchors
	var out []Forecast
	for name, st := range steps {
		if len(st.Steps) == 0 || st.Speed <= 0 {
			continue
		}
		bar := 240 / bpm * engine.SampleRate / st.Speed // in samples
		if bar < 1 {
			continue
		}
		// the engine's sample the chain's bar began on, the last time
		// before from
		start := float64(anchors[name] + ahead)
		k := math.Floor((float64(from) - start) / bar)
		var mine []Forecast
		for ; ; k++ {
			b0 := start + k*bar
			if b0 > float64(to) {
				break
			}
			for _, step := range st.Steps {
				at := int64(math.Round(b0 + step.At*bar))
				if at < from || at > to {
					continue
				}
				mine = append(mine, Forecast{At: at, Chain: trackName(name), Note: float64(step.Note), Level: step.Level, Beats: step.Beats})
			}
		}
		slices.SortFunc(mine, func(a, b Forecast) int { return int(a.At - b.At) })
		for i := range mine {
			if i+1 < len(mine) {
				mine[i].Until = mine[i+1].At
			} else {
				mine[i].Until = mine[i].At + int64(bar)/int64(max(1, len(st.Steps)))
			}
		}
		out = append(out, mine...)
	}
	return out
}
