package engine

import (
	"cmp"
	"slices"
	"sync/atomic"

	"github.com/susynth/susynth-glicol/internal/synth"
)

// Making a voice means asking for memory (a sample read from disk the
// first time), and the system may take milliseconds to give it. Done
// inside the render, that was the longest thing a block ever waited for.
// So voices are made when they are scheduled, ahead and on the
// scheduler's thread, and the render only puts them to work.

// prepSeeds numbers the voices made ahead, for their noise: 1, 2, 3… in
// the order they are scheduled, as the render numbered them in the order
// they started, so a set renders as it did.
type prepSeeds struct{ n atomic.Uint32 }

// prepare makes what each hit will need, and returns the hits (a copy:
// the caller's are left as they were). It holds no lock while it works.
func (e *Engine) prepare(hs []Hit) []Hit {
	hs = slices.Clone(hs)
	// in the order they will start, so the voices are numbered as before
	slices.SortStableFunc(hs, func(a, b Hit) int { return cmp.Compare(a.At, b.At) })
	for i := range hs {
		h := &hs[i]
		if h.Plugin == nil && h.Word != "" {
			if v, err := synth.New(h.Word, SampleRate, 0, h.Gate, h.Params, e.prep.n.Add(1)); err == nil {
				h.voice = v
			}
		}
	}
	return hs
}
