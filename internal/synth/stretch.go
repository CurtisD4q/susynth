package synth

import (
	"fmt"
	"math"
)

// Time-stretching: playing a sample over a different length of time
// without moving its pitch (// fit \loop 4 beats), worked out once for the
// whole sample rather than as it plays, in one of two ways:
//
//	tones   overlapping windows of the sound are laid closer together or
//	        further apart, each placed where it best continues the one
//	        before (WSOLA). Good for melodies, chords, voices, whole mixes.
//	beats   the sample is cut at its hits; each hit's attack is kept exactly
//	        as recorded and only the ring after it is stretched. Good for
//	        drums and anything percussive.

// maxStretchSeconds is the longest sample stretched this way: a longer one
// would take too long to work out.
const maxStretchSeconds = 90

// wsola stretches or squeezes sound to outLen frames at the same pitch,
// with windows of n frames. All the channels move together, placed by
// their sum. from, when given, is the frame of the sound to be heard at
// each frame of the result, in place of an even stretch.
func wsola(ch [][]float32, outLen, n int, from func(at int) int) [][]float32 {
	inLen := len(ch[0])
	out := make([][]float32, len(ch))
	for c := range out {
		out[c] = make([]float32, outLen)
	}
	if inLen == 0 || outLen == 0 {
		return out
	}
	// a window no longer than the sound, or than what is asked for
	n = min(n, inLen, max(outLen, 2))
	if n < 16 { // too short to place windows in: play it at another speed
		for c := range ch {
			for i := range out[c] {
				out[c][i] = ch[c][min(inLen-1, i*inLen/outLen)]
			}
		}
		return out
	}
	n &^= 1
	hop := n / 2
	win := make([]float32, n)
	for i := range win {
		win[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*(float64(i)+0.5)/float64(n)))
	}
	mid := mixed(ch)
	weight := make([]float32, outLen)
	lay := func(src, at int) {
		for i := 0; i < n && at+i < outLen; i++ {
			if src+i >= inLen {
				break
			}
			w := win[i]
			for c := range ch {
				out[c][at+i] += ch[c][src+i] * w
			}
			weight[at+i] += w
		}
	}
	// how far each window moves through the source for a hop of output
	step := 1.0
	if outLen > n {
		step = float64(inLen-n) / float64(outLen-n)
	}
	reach := n / 4 // how far from its ideal place a window may be put
	prev := 0
	if from != nil {
		prev = max(0, min(inLen-n, from(0)))
	}
	lay(prev, 0)
	for at := hop; at < outLen; at += hop {
		ideal := int(math.Round(float64(at) * step))
		if from != nil {
			ideal = from(at)
		}
		ideal = max(0, min(inLen-n, ideal))
		lo, hi := ideal-reach, ideal+reach
		if at+n >= outLen {
			// the last window ends where the sound does, or just before
			ideal = inLen - n
			lo, hi = ideal-reach, ideal
		}
		best := ideal
		// compared over as much of a window as the source still has there
		if want, m := prev+hop, min(n, inLen-prev-hop); m >= n/4 && want != ideal {
			// the place near ideal that most resembles what would have
			// come next had the last window simply carried on
			bestScore := float32(math.Inf(-1))
			for p := max(0, lo); p <= hi && p+n <= inLen; p += 2 {
				var score float32
				for i := 0; i < m; i += 4 {
					score += mid[p+i] * mid[want+i]
				}
				if score > bestScore {
					bestScore, best = score, p
				}
			}
		}
		lay(best, at)
		prev = best
	}
	for c := range out {
		for i, w := range weight {
			if w > 1e-3 {
				out[c][i] /= w
			}
		}
	}
	return out
}

// onsets finds where the hits in a sound begin, in frames, always starting
// with 0: places where the loudness jumps, at least 50 ms apart.
func onsets(mid []float32, rate int) []int {
	hop := max(1, rate/400) // 2.5 ms
	frames := len(mid) / hop
	if frames < 8 {
		return []int{0}
	}
	level := make([]float64, frames)
	for f := range level {
		var e float64
		for _, v := range mid[f*hop : (f+1)*hop] {
			e += float64(v) * float64(v)
		}
		level[f] = math.Log10(e/float64(hop) + 1e-9)
	}
	// the rise over the last 10 ms, where it is a rise
	rise := make([]float64, frames)
	var mean float64
	for f := 4; f < frames; f++ {
		rise[f] = math.Max(0, level[f]-math.Min(level[f-4], math.Min(level[f-2], level[f-1])))
		mean += rise[f]
	}
	mean /= float64(frames)
	floor := -5.0 // quieter than this is not a hit, however sudden
	gap := max(1, rate/20/hop)
	out := []int{0}
	last := -gap
	for f := 4; f < frames-1; f++ {
		if rise[f] < 0.45 || rise[f] < 4*mean || level[f] < floor || rise[f] < rise[f+1] || f-last < gap {
			continue
		}
		// step back to where the rise starts
		at := f
		for at > 0 && at > f-4 && level[at-1] < level[at]-0.1 {
			at--
		}
		last = f
		if p := at * hop; p > out[len(out)-1]+gap*hop/2 {
			out = append(out, p)
		}
	}
	return out
}

// mixed is a sound's channels as one.
func mixed(ch [][]float32) []float32 {
	if len(ch) < 2 {
		return ch[0]
	}
	mid := make([]float32, len(ch[0]))
	for i := range mid {
		mid[i] = ch[0][i] + ch[1][i]
	}
	return mid
}

// hits are where the hits in a sound begin, in frames: onsets, with the
// first of them only when the sound does not begin with silence.
func hits(mid []float32, rate int) []int {
	on := onsets(mid, rate)
	if len(on) < 2 {
		return on
	}
	loud := func(p []float32) float64 {
		var e float64
		for _, v := range p {
			e += float64(v) * float64(v)
		}
		return e / float64(max(1, len(p)))
	}
	// what comes before the first hit found is silence when it is 26 dB
	// under the hit
	if loud(mid[:max(0, on[1]-rate/200)]) < loud(mid[on[1]:min(len(mid), on[1]+rate/20)])/400 {
		return on[1:]
	}
	return on
}

// moves is where each hit of a sound of inLen frames goes in one of
// outLen: to the nearest place on a grid of grid frames, pull of the way
// (grid 0: where the stretch alone puts it). It gives the cuts, in both,
// from 0 to the end. Of the hits nearest one place the closest has it,
// and the others move with the sound around them.
func moves(at []int, inLen, outLen int, grid, pull float64) (cuts, outs []int) {
	scale := float64(outLen) / float64(inLen)
	place := func(a int) (o, g float64) {
		o = float64(a) * scale
		if grid <= 0 {
			return o, o
		}
		return o, math.Round(o/grid) * grid
	}
	nearest := map[float64]float64{} // by place: how far the nearest hit is
	for _, a := range at {
		o, g := place(a)
		if d, ok := nearest[g]; !ok || math.Abs(o-g) < d {
			nearest[g] = math.Abs(o - g)
		}
	}
	cuts, outs = []int{0}, []int{0}
	for i, a := range at {
		o, g := place(a)
		if math.Abs(o-g) > nearest[g] || g > float64(outLen)-grid/2 {
			continue
		}
		if grid > 0 {
			o += (g - o) * pull
		}
		p := int(math.Round(o))
		if i == 0 && p == 0 { // the silence before it goes
			cuts[0] = a
			continue
		}
		if a > cuts[len(cuts)-1] && p > outs[len(outs)-1] && p < outLen {
			cuts, outs = append(cuts, a), append(outs, p)
		}
	}
	return append(cuts, inLen), append(outs, outLen)
}

// stretchBeats stretches a percussive sound: each hit (cuts) is moved to
// its new time (outs) with its attack untouched, and what rings after the
// attack is stretched or squeezed to reach the next hit.
func stretchBeats(ch [][]float32, cuts, outs []int, rate int) [][]float32 {
	out := make([][]float32, len(ch))
	for c := range out {
		out[c] = make([]float32, outs[len(outs)-1])
	}
	attack := rate * 30 / 1000
	for i := 0; i+1 < len(cuts); i++ {
		a, b := cuts[i], cuts[i+1]
		oa, ob := outs[i], outs[i+1]
		if ob <= oa || b <= a {
			continue
		}
		keep := min(attack, (b-a)/2, (ob-oa)/2) // the attack, as it is
		for c := range ch {
			copy(out[c][oa:oa+keep], ch[c][a:a+keep])
		}
		rest := make([][]float32, len(ch))
		for c := range ch {
			rest[c] = ch[c][a+keep : b]
		}
		tail := wsola(rest, ob-oa-keep, rate/50, nil)
		for c := range ch {
			copy(out[c][oa+keep:ob], tail[c])
		}
	}
	return out
}

// Retime is how a sample is stretched (StretchTo).
type Retime struct {
	Frames int  // how long it is to be
	Tones  bool // by overlapping windows, for a melody; else cut at its hits
	// Grid is the frames between the places its hits are moved to (0: they
	// are not), and Pull how much of the way, 0 to 1.
	Grid, Pull float64
}

// StretchTo is a copy of src at the same pitch and another length: cut at
// its hits, each attack kept, or by overlapping windows (Tones). A sample
// longer than maxStretchSeconds is not stretched.
func StretchTo(src *Sample, to Retime) (*Sample, error) {
	if src == nil || len(src.Data) == 0 {
		return nil, fmt.Errorf("the sample is empty")
	}
	if src.Seconds() > maxStretchSeconds {
		return nil, fmt.Errorf("a sample up to %d seconds can be fitted; this one is %.0f", maxStretchSeconds, src.Seconds())
	}
	ch := [][]float32{src.Data}
	if src.Right != nil {
		ch = append(ch, src.Right)
	}
	frames := max(1, to.Frames)
	n := len(src.Data)
	var res [][]float32
	switch {
	case to.Tones && to.Grid <= 0:
		res = wsola(ch, frames, src.Rate/25, nil)
	case to.Tones:
		cuts, outs := moves(hits(mixed(ch), src.Rate), n, frames, to.Grid, to.Pull)
		res = wsola(ch, frames, src.Rate/25, func(at int) int {
			i := 1
			for i < len(outs)-1 && at >= outs[i] {
				i++
			}
			return cuts[i-1] + (at-outs[i-1])*(cuts[i]-cuts[i-1])/max(1, outs[i]-outs[i-1])
		})
	default:
		at := onsets(mixed(ch), src.Rate)
		if to.Grid > 0 {
			at = hits(mixed(ch), src.Rate)
		}
		cuts, outs := moves(at, n, frames, to.Grid, to.Pull)
		res = stretchBeats(ch, cuts, outs, src.Rate)
	}
	s := &Sample{Name: src.Name, Rate: src.Rate, Data: res[0]}
	if len(res) > 1 {
		s.Right = res[1]
	}
	return s, nil
}
