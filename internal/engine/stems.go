package engine

// Stems: a set rendered once per track, each time with only that track
// heard, gives one file per track that lines up with the full mix. Every
// pass makes exactly the same sounds (the other tracks play at zero gain,
// so random voices and effects run as they did), which is what keeps the
// stems in step. The master limiter turns a loud mix down; a stem on its
// own would not trip it, so the full mix's pass keeps the limiter's gain
// (TraceLimiter) and every stem's pass uses that same gain (ReplayLimiter).
// The stems then add up to the full mix.

// LimiterTrace is the master limiter's gain, sample by sample, over a
// render.
type LimiterTrace struct {
	blocks   [][]float32 // per block; nil where the gain stayed at 1
	replay   bool
	mismatch bool
}

// Mismatched says whether a replay met blocks that did not line up with
// the recording (a different set, or a different length).
func (t *LimiterTrace) Mismatched() bool { return t.mismatch }

// TraceLimiter starts keeping the master limiter's gain, and returns
// where it is kept.
func (e *Engine) TraceLimiter() *LimiterTrace {
	e.mu.Lock()
	defer e.mu.Unlock()
	t := &LimiterTrace{}
	e.mixer.trace, e.mixer.block = t, 0
	return t
}

// ReplayLimiter makes the master limiter use the gain kept in t instead
// of working out its own. The trace it returns says afterwards whether
// the render lined up with the one that was kept.
func (e *Engine) ReplayLimiter(t *LimiterTrace) *LimiterTrace {
	e.mu.Lock()
	defer e.mu.Unlock()
	r := &LimiterTrace{blocks: t.blocks, replay: true}
	e.mixer.trace, e.mixer.block = r, 0
	return r
}

// OnlyTrack makes only the named track heard ("" hears every track). The
// others play at zero gain, so what they would do is unchanged.
func (e *Engine) OnlyTrack(name string) {
	e.mu.Lock()
	e.only = name
	e.mu.Unlock()
}

// Played lists the tracks that have played a sound, in the order they
// first did.
func (e *Engine) Played() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.played...)
}

// notePlayed records that a track played a sound. e.mu is held.
func (e *Engine) notePlayed(name string) {
	if e.seen == nil {
		e.seen = map[string]bool{}
	}
	if !e.seen[name] {
		e.seen[name] = true
		e.played = append(e.played, name)
	}
}
