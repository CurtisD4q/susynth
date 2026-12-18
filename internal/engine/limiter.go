package engine

import "math"

// The master limiter: a look-ahead brickwall
// limiter on both channels at once (ceiling 0.99, 1.5 ms of look-ahead,
// 50 ms release). Instead of bending the waveform when the mix is loud, as
// a clipper does, it turns the level down smoothly just before the loud
// part arrives, so the sound itself is not distorted.
//
// For each sample it works out the gain that would keep that sample under
// the ceiling. The gain used is the smallest of those over the look-ahead
// window, released slowly back towards 1 afterwards and smoothed by two
// moving averages whose combined length fits inside the window, and it is
// applied to the signal delayed by the window. Every gain the smoothing
// averages is at most what the delayed sample needs, so the output never
// goes over the ceiling.
const (
	limLookahead = 0.0015 // seconds, which is also the delay it adds
	limRelease   = 0.05   // seconds
	limLevel     = 0.99   // the ceiling, full scale
)

type lookahead struct {
	d          int          // look-ahead in samples
	delay      [2][]float32 // the input, d samples back
	pos        int
	minv       []float64 // the sliding minimum: a deque of gains, rising from head to tail
	mini       []int     // and the sample each came from
	head, tail int
	count      int
	n          int // samples seen
	env        float64
	rel        float64 // release coefficient
	box        [2][]float64
	boxSum     [2]float64
	boxPos     [2]int
	gain       float64    // the gain applied to the last sample
	raw        [2]float32 // and that sample before it (for the bypass)
	ceil       float64    // in mix units
}

func newLookahead(sr float64, ceil float64) *lookahead {
	d := int(math.Round(limLookahead * sr))
	l := &lookahead{d: d, env: 1, gain: 1, ceil: ceil, rel: math.Exp(-1 / (limRelease * sr))}
	l.delay = [2][]float32{make([]float32, d), make([]float32, d)}
	l.minv, l.mini = make([]float64, d+3), make([]int, d+3)
	b := (d + 2) / 2 // two averages of b give a kernel of 2b-1 <= d+1 samples
	for i := range l.box {
		l.box[i] = make([]float64, b)
		for k := range l.box[i] {
			l.box[i][k] = 1
		}
		l.boxSum[i] = float64(b)
	}
	return l
}

// Latency is the delay the master limiter adds to everything, in samples.
func Latency() int { return int(math.Round(limLookahead * SampleRate)) }

func (l *lookahead) wrap(i int) int {
	if i >= len(l.minv) {
		return i - len(l.minv)
	}
	if i < 0 {
		return i + len(l.minv)
	}
	return i
}

// next takes one stereo sample and returns the limited one, d samples late.
func (l *lookahead) next(x, y float32) (float32, float32) {
	peak := math.Max(math.Abs(float64(x)), math.Abs(float64(y)))
	need := 1.0
	if peak > l.ceil {
		need = l.ceil / peak
	}
	// sliding minimum of need over the last d+1 samples
	for l.count > 0 && l.minv[l.wrap(l.tail-1)] >= need {
		l.tail = l.wrap(l.tail - 1)
		l.count--
	}
	l.minv[l.tail], l.mini[l.tail] = need, l.n
	l.tail = l.wrap(l.tail + 1)
	l.count++
	for l.count > 0 && l.n-l.mini[l.head] > l.d {
		l.head = l.wrap(l.head + 1)
		l.count--
	}
	m := l.minv[l.head]
	l.n++
	// down at once, back up at the release rate (never above m)
	if m <= l.env {
		l.env = m
	} else {
		l.env = m + (l.env-m)*l.rel
	}
	// smooth it: two moving averages (a triangle), so the gain has no corners
	g := l.env
	for i := range l.box {
		p := l.boxPos[i]
		l.boxSum[i] += g - l.box[i][p]
		l.box[i][p] = g
		l.boxPos[i] = (p + 1) % len(l.box[i])
		if l.boxPos[i] == 0 { // add the window up afresh now and then, so rounding can't drift
			l.boxSum[i] = 0
			for _, v := range l.box[i] {
				l.boxSum[i] += v
			}
		}
		g = l.boxSum[i] / float64(len(l.box[i]))
	}
	l.gain = g
	dx, dy := l.delay[0][l.pos], l.delay[1][l.pos]
	l.raw = [2]float32{dx, dy}
	l.delay[0][l.pos], l.delay[1][l.pos] = x, y
	l.pos = (l.pos + 1) % l.d
	return float32(g * float64(dx)), float32(g * float64(dy))
}

// Limiter is the master's look-ahead limiter by itself, for sound that is
// already made (a song being mastered): it holds stereo sound under a
// ceiling by turning it down just before each peak. What it gives is
// Latency frames late.
type Limiter struct{ l *lookahead }

// NewLimiter makes a limiter that holds sound under ceiling, where 1 is
// full scale.
func NewLimiter(ceiling float64) *Limiter {
	return &Limiter{newLookahead(SampleRate, ceiling)}
}

// Process limits interleaved stereo sound where it is.
func (m *Limiter) Process(samples []float32) {
	for i := 0; i+1 < len(samples); i += 2 {
		samples[i], samples[i+1] = m.l.next(samples[i], samples[i+1])
	}
}
