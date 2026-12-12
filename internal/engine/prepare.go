package engine

import (
	"cmp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// Making a voice or an effect means asking for memory (an echo's delay
// line, a reverb's, a sample read from disk the first time), and the
// system may take milliseconds to give it. Done inside the render, as a
// note or a with_fx block started, that was the longest thing a block
// ever waited for. So they are made when they are scheduled, a quarter of
// a second ahead and on the scheduler's thread, and the render only puts
// them to work.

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
	bpm := -1.0
	for i := range hs {
		h := &hs[i]
		switch {
		case h.Raw != nil, h.TrackCtl != nil, h.PluginSet != nil, h.OSC != nil, h.Mix != nil, h.Ctl != nil:
		case h.Unit != nil:
			op := h.Unit
			name, _, _ := strings.Cut(op.Name, "\x1f")
			if op.Op != "open" || strings.HasPrefix(name, plugUnitPrefix) {
				continue
			}
			b := op.BPM
			if b <= 0 {
				if bpm < 0 {
					bpm = e.BPM()
				}
				b = bpm
			}
			h.proc, h.procBPM = synth.NewFX(name, SampleRate, e.fxOptions(name, op.Opts, b)), b
		case h.Plugin == nil && h.Word != "":
			if v, err := synth.New(h.Word, SampleRate, 0, h.Gate, h.Params, e.prep.n.Add(1)); err == nil {
				h.voice = v
			}
		}
	}
	return hs
}
