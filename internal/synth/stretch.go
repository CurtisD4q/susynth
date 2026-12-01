package synth

import (
	"fmt"
	"math"
	"strings"
	"sync"
)

// Time-stretching: playing a sample over a different length of time
// without moving its pitch. sample's pitch_stretch: does it by playing
// faster or slower and shifting the pitch back with grains, as Sonic Pi
// does, which smears drums and warbles on held notes. stretch_mode:
// chooses a better way for the material, worked out once for the whole
// sample (and kept) rather than as it plays:
//
//	:tones  overlapping windows of the sound are laid closer together or
//	        further apart, each placed where it best continues the one
//	        before (WSOLA). Good for melodies, chords, voices, whole mixes.
//	:beats  the sample is cut at its hits; each hit's attack is kept exactly
//	        as recorded and only the ring after it is stretched. Good for
//	        drums and anything percussive.

// Stretch modes, as numbers Ruby sends.
const (
	StretchTones = 1
	StretchBeats = 2
)

// maxStretchSeconds is the longest sample stretched this way; a longer one
// would take too long to work out between the code asking and the beat.
const maxStretchSeconds = 90

var stretched struct {
	sync.Mutex
	words map[string]string // source word, speed and mode -> the stretched sample's word
	order []string
}

// Stretched gives the word of a copy of the sample word, stretched to play
// speed times as fast at the same pitch. The copy is made the first time
// and kept; a recording (which changes) is made again each time.
func Stretched(word string, speed float64, mode int) (string, error) {
	if speed <= 0 || math.IsNaN(speed) || math.IsInf(speed, 0) {
		return "", fmt.Errorf("a sample cannot be stretched by %v", speed)
	}
	speed = math.Max(0.1, math.Min(10, speed))
	if math.Abs(speed-1) < 1e-4 {
		return word, nil
	}
	name, variant := split(word)
	src := lookupSample(name, variant)
	if src == nil || len(src.Data) == 0 {
		return "", fmt.Errorf("sample %s is not loaded", word)
	}
	if src.Seconds() > maxStretchSeconds {
		return "", fmt.Errorf("stretch_mode: works on samples up to %d seconds; this one is %.0f (leave stretch_mode: off for it)", maxStretchSeconds, src.Seconds())
	}
	key := fmt.Sprintf("%s|%.4f|%d", word, speed, mode)
	live := strings.HasPrefix(name, "@rec")
	stretched.Lock()
	defer stretched.Unlock()
	if stretched.words == nil {
		stretched.words = map[string]string{}
	}
	out, have := stretched.words[key]
	if have && !live {
		return out, nil
	}
	ch := [][]float32{src.Data}
	if src.Right != nil {
		ch = append(ch, src.Right)
	}
	outLen := max(1, int(math.Round(float64(len(src.Data))/speed)))
	var res [][]float32
	if mode == StretchBeats {
		res = stretchBeats(ch, outLen, src.Rate)
	} else {
		res = wsola(ch, outLen, src.Rate/25)
	}
	s := &Sample{Name: key, Rate: src.Rate, Data: res[0]}
	if len(res) > 1 {
		s.Right = res[1]
	}
	s.prepare()
	if !have {
		out = fmt.Sprintf("@st%d", len(stretched.order)+1)
		// keep the newest few; an old one's slot is taken over
		if len(stretched.order) >= maxStretched {
			old := stretched.order[0]
			stretched.order = stretched.order[1:]
			out = stretched.words[old]
			delete(stretched.words, old)
		}
		stretched.words[key] = out
		stretched.order = append(stretched.order, key)
	}
	reg.Lock()
	if reg.banks == nil {
		reg.banks = map[string]*Bank{}
	}
	reg.banks[out] = &Bank{Name: out, Samples: []*Sample{s}}
	reg.Unlock()
	return out, nil
}

// maxStretched is how many stretched copies are kept.
const maxStretched = 48

// wsola stretches or squeezes sound to outLen frames at the same pitch,
// with windows of n frames. All the channels move together, placed by
// their sum.
func wsola(ch [][]float32, outLen, n int) [][]float32 {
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
	mid := ch[0]
	if len(ch) > 1 {
		mid = make([]float32, inLen)
		for i := range mid {
			mid[i] = ch[0][i] + ch[1][i]
		}
	}
	weight := make([]float32, outLen)
	lay := func(from, at int) {
		for i := 0; i < n && at+i < outLen; i++ {
			if from+i >= inLen {
				break
			}
			w := win[i]
			for c := range ch {
				out[c][at+i] += ch[c][from+i] * w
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
	lay(0, 0)
	for at := hop; at < outLen; at += hop {
		ideal := int(math.Round(float64(at) * step))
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

// stretchBeats stretches a percussive sound to outLen frames: each hit is
// moved to its new time with its attack untouched, and what rings after
// the attack is stretched or squeezed to reach the next hit.
func stretchBeats(ch [][]float32, outLen, rate int) [][]float32 {
	inLen := len(ch[0])
	mid := ch[0]
	if len(ch) > 1 {
		mid = make([]float32, inLen)
		for i := range mid {
			mid[i] = ch[0][i] + ch[1][i]
		}
	}
	cuts := append(onsets(mid, rate), inLen)
	out := make([][]float32, len(ch))
	for c := range out {
		out[c] = make([]float32, outLen)
	}
	scale := float64(outLen) / float64(inLen)
	attack := rate * 30 / 1000
	for i := 0; i+1 < len(cuts); i++ {
		a, b := cuts[i], cuts[i+1]
		oa, ob := int(math.Round(float64(a)*scale)), int(math.Round(float64(b)*scale))
		if i+2 == len(cuts) {
			ob = outLen
		}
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
		tail := wsola(rest, ob-oa-keep, rate/50)
		for c := range ch {
			copy(out[c][oa+keep:ob], tail[c])
		}
	}
	return out
}
