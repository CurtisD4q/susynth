package engine

import "slices"

// InputFeed gives the engine live input one block at a time: interleaved
// stereo at SampleRate, silence where there is none. audio.Feed is one.
type InputFeed interface {
	Take(dst []float32)
}

// SetInput connects live input for sound_in and live_audio (nil: none,
// and they play silence).
func (e *Engine) SetInput(f InputFeed) {
	e.mu.Lock()
	e.input = f
	e.mu.Unlock()
}

// takeInput is this block's input. With a feed connected it takes a block
// every time, used or not, so what a sound_in plays is always recent.
// e.mu is held.
func (e *Engine) takeInput(n int) []float32 {
	if cap(e.inBlock) < 2*n {
		e.inBlock = make([]float32, 2*n)
	}
	blk := e.inBlock[:2*n]
	if e.input == nil {
		clear(blk)
		return blk
	}
	e.input.Take(blk)
	return blk
}

// inputRec is live input being recorded: from sample at of the engine's
// clock, frames of it.
type inputRec struct {
	chain       string // a chain whose own sound is recorded; "": live input
	id          int
	at          int64
	left, right []float32
	pos         int
}

// RecordInput records frames of live input from sample at of the engine's
// clock on (the input heard then: give at the beat it is for plus how late
// input arrives). TakeRecordings gives it once it is whole. Without live
// input it records silence.
func (e *Engine) RecordInput(id int, at int64, frames int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.recs = append(e.recs, &inputRec{id: id, at: at, left: make([]float32, frames), right: make([]float32, frames)})
}

// RecordChain records frames of a chain's own sound, as Glicol makes it
// (its nodes, with Glicol's own effects; before its fader, its mute and
// what the set puts it through), from sample at of the engine's clock on:
// a bounce. While the chain is not playing it records silence.
// TakeRecordings gives it once it is whole.
func (e *Engine) RecordChain(id int, at int64, frames int, chain string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.recs = append(e.recs, &inputRec{id: id, at: at, chain: chain, left: make([]float32, frames), right: make([]float32, frames)})
}

// Recording is a whole recording of live input.
type Recording struct {
	ID          int
	Left, Right []float32
}

// TakeRecordings gives the recordings finished since it was last asked.
func (e *Engine) TakeRecordings() []Recording {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.recsDone
	e.recsDone = nil
	return out
}

// HasInput reports whether live input is connected.
func (e *Engine) HasInput() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.input != nil
}

// recordInput copies this block's input into the recordings that want it.
// e.mu is held.
func (e *Engine) recordInput(in []float32, n int) {
	if len(e.recs) == 0 {
		return
	}
	kept := e.recs[:0]
	for _, r := range e.recs {
		src := in
		if r.chain != "" { // a chain's own sound for this block, or silence
			if e.playsInstrument(r.chain) {
				kept = append(kept, r) // its instrument's sound comes later in the block (recordInstrument)
				continue
			}
			src = nil
			if c := slices.Index(e.blockChains, r.chain); c >= 0 && c < len(e.blockBufs) {
				src = e.blockBufs[c]
			}
		}
		if !e.writeRec(r, src, n, 1) {
			kept = append(kept, r)
		}
	}
	e.recs = kept
}

// playsInstrument says whether chain's own sound is an instrument's: a
// plug-in that is ready, or an SFZ instrument, or the sampler that plays
// some of its notes. A bounce of it records the instrument, as the chain is
// heard, and not the Glicol synth under it.
func (e *Engine) playsInstrument(chain string) bool {
	return e.chainInstrument(chain) != "" || e.chainPlugs[chain].SFZ != nil || e.chainPlugs[chain].Drums
}

// recordInstrument gives the bounces of chain this block of its
// instrument's sound, buf: as loud in the sample as Glicol's own sound
// of that loudness would be.
func (e *Engine) recordInstrument(chain string, buf []float32, n int) {
	if len(e.recs) == 0 {
		return
	}
	kept := e.recs[:0]
	for _, r := range e.recs {
		if r.chain != chain || !e.writeRec(r, buf, n, 1/chainScale) {
			kept = append(kept, r)
		}
	}
	e.recs = kept
}

// writeRec writes this block of src, times gain, into r from where r
// begins. It reports whether r is whole, and has been handed on.
func (e *Engine) writeRec(r *inputRec, src []float32, n int, gain float32) bool {
	for i := 0; i < n && r.pos < len(r.left); i++ {
		if e.samples+int64(i) < r.at {
			continue
		}
		if 2*i+1 < len(src) {
			r.left[r.pos], r.right[r.pos] = src[2*i]*gain, src[2*i+1]*gain
		}
		r.pos++
	}
	if r.pos >= len(r.left) {
		e.recsDone = append(e.recsDone, Recording{ID: r.id, Left: r.left, Right: r.right})
		return true
	}
	return false
}
