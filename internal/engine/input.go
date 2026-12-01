package engine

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
