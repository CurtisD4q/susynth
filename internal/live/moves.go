package live

import (
	"math"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// glideSteps is how many steps a beat of a glide makes.
const glideSteps = 16

// playMoves has the engine make the code's moves (glicol.Moves) from at, in
// seconds on its clock: each at its beat, a glide in steps from where the
// move before it on the same control left it.
func (s *Seq) playMoves(code string, at float64) {
	moves := slices.Clone(s.in().songOf(code).Moves)
	if len(moves) == 0 {
		return
	}
	copies := s.in().songOf(code).Copies
	spb := 60 / s.Eng.BPM() * engine.SampleRate
	start := at * engine.SampleRate
	hit := func(mv songmodel.Move, beat, v float64) engine.Hit {
		h := engine.Hit{At: int64(math.Round(start + beat*spb))}
		switch mv.Kind {
		case "level", "filter", "mute":
			h.TrackCtl = &engine.TrackCtl{Name: mv.Name, Op: mv.Kind, Value: v}
		case "mixer":
			h.Mix = engine.MixerSet{mv.Name: v}
		case "set":
			h.PluginSet = &engine.PluginSet{Name: mv.Name, Sets: map[string]float64{mv.Control: v}, Also: copies[strings.ToLower(mv.Name)]}
		}
		return h
	}
	snaps := s.Eng.Snapshots()
	last := map[string]float64{} // by control: where the last move left it
	var hits []engine.Hit
	for _, mv := range moves {
		if mv.Kind == "snapshot" {
			snap, ok := snaps[mv.Name]
			if !ok {
				s.note(Note{Kind: "log", Warn: true, Line: mv.Line, Text: "move: no mix is kept as " + mv.Name + " with this song (the Mixer's k keeps one, and ^S saves it)"})
				continue
			}
			at := int64(math.Round(start + mv.Beat*spb))
			hits = append(hits, snap.Hits(at)...)
			// a glide after it goes on from where the snapshot put things
			for name, t := range snap.Tracks {
				last["level\x00"+name+"\x00"] = t.Level
				last["filter\x00"+name+"\x00"] = engine.FilterHz(t.Filter)
			}
			for name, v := range snap.Master {
				last["mixer\x00"+name+"\x00"] = v
			}
			continue
		}
		key := mv.Kind + "\x00" + mv.Name + "\x00" + mv.Control
		from, known := last[key]
		last[key] = mv.Value
		if mv.Over <= 0 || !known {
			hits = append(hits, hit(mv, mv.Beat, mv.Value))
			continue
		}
		n := max(1, int(math.Ceil(mv.Over*glideSteps)))
		for i := 1; i <= n; i++ {
			f := float64(i) / float64(n)
			v := from + (mv.Value-from)*f
			if mv.Kind == "filter" && from > 0 && mv.Value > 0 { // a filter glides as it is heard, in octaves
				v = from * math.Pow(mv.Value/from, f)
			}
			hits = append(hits, hit(mv, mv.Beat+mv.Over*f, v))
		}
	}
	// the engine keeps its queue in time order
	slicesSortHits(hits)
	for i := range hits {
		hits[i].Move = true
	}
	s.Eng.Schedule(hits...)
}

func slicesSortHits(h []engine.Hit) {
	for i := 1; i < len(h); i++ {
		for j := i; j > 0 && h[j].At < h[j-1].At; j-- {
			h[j], h[j-1] = h[j-1], h[j]
		}
	}
}
