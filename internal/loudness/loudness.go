// Package loudness measures how loud sound is as people hear it, the way
// broadcasters and streaming services do (ITU-R BS.1770, EBU R 128): in
// LUFS, where -14 is about what streaming services play music at and -23
// what television is. It also finds the true peak, the highest the sound
// goes between its samples, which is what clips when a file is played.
package loudness

import "math"

// Silence is the loudness given for sound too quiet to measure.
const Silence = -70.0

// The two filters that weigh sound as an ear does (K-weighting), for
// sound at 48000 frames a second: a shelf that lifts the highs, as a
// head does, and a high-pass that leaves the deep bass out.
var kWeight = [2][5]float64{
	{1.53512485958697, -2.69169618940638, 1.19839281085285, -1.69065929318241, 0.73248077421585},
	{1.0, -2.0, 1.0, -1.99004745483398, 0.99007225036621},
}

// Rate is the rate of the sound a Meter measures.
const Rate = 48000

const (
	step     = Rate / 10 // a tenth of a second: loudness is taken over four of them
	inBlock  = 4
	inShort  = 30  // three seconds, the "short-term" loudness
	absGate  = -70 // blocks under this are silence, and do not count
	relGate  = -10 // nor do blocks this far under the mean of the rest
	overRate = 4   // the true peak is looked for at four times the rate
	taps     = 12  // of the filter that finds what lies between samples, each side
)

// Meter measures stereo sound, interleaved, at Rate.
type Meter struct {
	z      [2][2][2]float64 // each side's two filters' memory
	sum    float64          // of the weighted squares of both sides in this step
	n      int
	steps  []float64 // each tenth of a second's mean square, both sides added
	blocks []float64 // each 400 ms block's, a tenth of a second apart
	// TruePeak is off for a meter that only shows the loudness as it goes
	// (it costs four times the rest).
	truePeak bool
	keeps    bool // every block, for the loudness of all of it
	hist     [2][2 * taps]float64
	pos      int
	peak     float64
}

// New makes a meter. With truePeak it also finds the true peak.
func New(truePeak bool) *Meter { return &Meter{truePeak: truePeak, keeps: truePeak} }

// NewIntegrated makes a meter of the loudness of all it is given, with no
// true peak, which takes longer to find than all the rest.
func NewIntegrated() *Meter { return &Meter{keeps: true} }

// between are the filters that give the three points between two samples:
// a windowed sinc, one row for each quarter of the way.
var between = func() (h [overRate - 1][2 * taps]float64) {
	for p := 1; p < overRate; p++ {
		frac := float64(p) / overRate
		for i := range h[p-1] {
			// the sample at i is (i - taps + 1 - frac) samples from the point
			x := float64(i-taps+1) - frac
			w := 0.5 + 0.5*math.Cos(math.Pi*x/float64(taps)) // Hann, over the 2*taps samples
			if x == 0 {
				h[p-1][i] = w
			} else {
				h[p-1][i] = w * math.Sin(math.Pi*x) / (math.Pi * x)
			}
		}
	}
	return h
}()

// Write measures more sound.
func (m *Meter) Write(samples []float32) {
	for i := 0; i+1 < len(samples); i += 2 {
		for c := 0; c < 2; c++ {
			x := float64(samples[i+c])
			if m.truePeak {
				m.peak = math.Max(m.peak, math.Abs(x))
				m.hist[c][m.pos] = x
			}
			for f := range kWeight {
				k, z := &kWeight[f], &m.z[c][f]
				y := k[0]*x + z[0]
				z[0] = k[1]*x - k[3]*y + z[1]
				z[1] = k[2]*x - k[4]*y
				x = y
			}
			m.sum += x * x
		}
		if m.truePeak {
			m.pos = (m.pos + 1) % (2 * taps)
			for c := 0; c < 2; c++ {
				for p := range between {
					var v float64
					for t, h := range between[p] {
						// the newest sample is the filter's last
						v += h * m.hist[c][(m.pos+t)%(2*taps)]
					}
					m.peak = math.Max(m.peak, math.Abs(v))
				}
			}
		}
		if m.n++; m.n == step {
			m.steps = append(m.steps, m.sum/step)
			m.sum, m.n = 0, 0
			if n := len(m.steps); n >= inBlock {
				var b float64
				for _, s := range m.steps[n-inBlock:] {
					b += s
				}
				m.blocks = append(m.blocks, b/inBlock)
			}
			// a meter that only shows the loudness as it goes keeps what it shows
			if !m.keeps && len(m.steps) > 2*inShort {
				m.steps = append(m.steps[:0], m.steps[len(m.steps)-inShort:]...)
				m.blocks = m.blocks[:0]
			}
		}
	}
}

func lufs(meanSquare float64) float64 {
	if meanSquare <= 0 {
		return Silence
	}
	return math.Max(Silence, -0.691+10*math.Log10(meanSquare))
}

// Integrated is the loudness of all the sound written, in LUFS: the mean
// of its 400 ms blocks, leaving out the silent ones and those more than
// 10 LU under the rest, so pauses and fades do not make a song read
// quieter than it sounds.
func (m *Meter) Integrated() float64 {
	var sum float64
	n := 0
	for _, b := range m.blocks {
		if lufs(b) > absGate {
			sum += b
			n++
		}
	}
	if n == 0 {
		return Silence
	}
	gate := lufs(sum/float64(n)) + relGate
	sum, n = 0, 0
	for _, b := range m.blocks {
		if l := lufs(b); l > absGate && l > gate {
			sum += b
			n++
		}
	}
	if n == 0 {
		return Silence
	}
	return lufs(sum / float64(n))
}

// ShortTerm is the loudness of the last three seconds written, in LUFS.
func (m *Meter) ShortTerm() float64 {
	n := min(len(m.steps), inShort)
	if n == 0 {
		return Silence
	}
	var sum float64
	for _, s := range m.steps[len(m.steps)-n:] {
		sum += s
	}
	return lufs(sum / float64(n))
}

// TruePeak is the highest the sound goes, between its samples too, in dB
// against full scale (dBTP): over 0, it clips when it is played.
func (m *Meter) TruePeak() float64 {
	if m.peak <= 0 {
		return -120
	}
	return math.Max(-120, 20*math.Log10(m.peak))
}

// Gain is the number to multiply sound by to change its level by db.
func Gain(db float64) float64 { return math.Pow(10, db/20) }
