package synth

import (
	"math"
	"sync"
)

// The high-quality pitch shifter: pitch_shift with quality: 1, and what
// an offline render uses unless the code says quality: 0.
//
// A phase vocoder: the sound is taken apart into 2049 frequencies 85 ms at
// a time, eight times over each stretch (every 10.7 ms). Each frequency's
// true pitch is read from how far its phase moved since the stretch before;
// it is moved to the frequency it becomes at the new pitch, its phase
// carried on from there, and the stretches put back together. A steady
// tone comes out at its new pitch to a fraction of a cent, at its level,
// and clean (the grain shifter's two grains beat against each other on a
// steady tone, at the grain rate). It costs 85 ms of delay, which the
// engine makes up for by holding back what plays beside it: right for a
// render, too late to play live through, where the grain shifter stays.
//
// pitch_dis: and time_dis: are the grains' own character: with either,
// pitch_shift uses the grains whatever the quality.

const (
	pvN     = 4096 // samples a stretch
	pvOver  = 8    // stretches over each sample
	pvHop   = pvN / pvOver
	pvBins  = pvN/2 + 1
	pvDelay = pvN - pvHop // where in a stretch new samples begin
	// pvLatency is how late a sample comes out: a whole stretch (85 ms)
	pvLatency = pvN
)

// pvWindow and the FFT's tables are made once, for every shifter.
var (
	pvOnce   sync.Once
	pvWindow []float64
	pvFFT    *fftTables
)

type pvChannel struct {
	in, out     []float64 // the last stretch in, and what is ready to go out
	acc         []float64 // the stretches being added together
	lastPhase   []float64
	sumPhase    []float64 // each landing place's phase, carried on stretch to stretch
	re, im      []float64
	mag, freq   []float64 // analysed: each frequency's strength and phase
	smag, sfreq []float64 // after the shift: the real and imaginary parts
	// the level match: the power in and out (the input from as long ago as
	// the delay), the share of the spectrum's power a shift keeps, and the
	// gain that makes them meet
	pin, pout, kept, gain float64
}

type pvShift struct {
	sr   float64
	o    map[string]float64
	ch   [2]*pvChannel
	at   int // where in the stretch the next sample goes
	kill float64
	// the level match's pace: power over 0.3 s, the gain moving over 50 ms
	slow, glide float64
}

func newPVShift(sr float64, o map[string]float64) *pvShift {
	pvOnce.Do(func() {
		pvWindow = make([]float64, pvN)
		for i := range pvWindow {
			pvWindow[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/pvN)
		}
		pvFFT = newFFTTables(pvN)
	})
	s := &pvShift{sr: sr, o: map[string]float64{"pitch": 0}, at: pvDelay, kill: 1 + float64(pvN)/sr,
		slow: math.Exp(-1 / (0.3 * sr)), glide: math.Exp(-1 / (0.05 * sr))}
	for c := range s.ch {
		s.ch[c] = &pvChannel{
			in: make([]float64, pvN), out: make([]float64, pvHop), acc: make([]float64, 2*pvN),
			lastPhase: make([]float64, pvBins), sumPhase: make([]float64, pvBins),
			re: make([]float64, pvN), im: make([]float64, pvN),
			mag: make([]float64, pvBins), freq: make([]float64, pvBins),
			smag: make([]float64, pvBins), sfreq: make([]float64, pvBins),
			kept: 1, gain: 1,
		}
	}
	s.Set(o)
	return s
}

func (s *pvShift) Set(o map[string]float64) {
	for k, v := range o {
		s.o[k] = v
	}
}

func (s *pvShift) KillDelay() float64 { return s.kill }

// Latency is the delay: the engine holds back what plays beside it to match.
func (s *pvShift) Latency() int { return pvLatency }

func (s *pvShift) Process(out, in []float32) {
	ratio := math.Pow(2, s.o["pitch"]/12)
	for i := 0; i+1 < len(in); i += 2 {
		for c := 0; c < 2; c++ {
			ch := s.ch[c]
			ch.in[s.at] = float64(in[i+c])
			y := ch.out[s.at-pvDelay]
			// Stretches of a tone overlap in step; of noise, out of step,
			// and part cancel (2.5 dB lost unshifted). So the power out is
			// matched to the power in, of what the shift keeps of it:
			// slowly, within 8 dB, so a tone (already right) is left be
			x := ch.in[s.at-pvDelay] // what went in as long ago as the delay
			ch.pin = s.slow*ch.pin + (1-s.slow)*x*x
			ch.pout = s.slow*ch.pout + (1-s.slow)*y*y
			want := 1.0
			if ch.pout > 1e-12 && ch.pin > 1e-12 {
				want = math.Min(2.5, math.Max(0.4, math.Sqrt(ch.pin*ch.kept/ch.pout)))
			}
			ch.gain = s.glide*ch.gain + (1-s.glide)*want
			out[i+c] = float32(y * ch.gain)
		}
		s.at++
		if s.at == pvN {
			s.at = pvDelay
			for _, ch := range s.ch {
				ch.frame(ratio)
			}
		}
	}
}

// frame shifts one stretch and adds it in, by Laroche and Dolson's peak
// shifting: each peak of the spectrum, with the frequencies around it down
// to the dips either side, moves as one to where its pitch goes, keeping
// its shape (so its level) and the phases around it as they were against
// it; the peak's own phase moves on at its exact new pitch, stretch to
// stretch.
func (ch *pvChannel) frame(ratio float64) {
	expect := 2 * math.Pi / pvOver // how far a bin's phase moves in a hop, per bin
	for i := range ch.re {
		ch.re[i], ch.im[i] = ch.in[i]*pvWindow[i], 0
	}
	pvFFT.run(ch.re, ch.im, false)
	mag, ph := ch.mag, ch.freq // freq holds the analysis phases here
	for k := 0; k < pvBins; k++ {
		mag[k] = math.Hypot(ch.re[k], ch.im[k])
		ph[k] = math.Atan2(ch.im[k], ch.re[k])
	}
	sre, sim := ch.smag, ch.sfreq // the shifted spectrum, positive half
	clear(sre)
	clear(sim)
	lo := 0 // where the region of the peak being moved begins
	for k := 0; k < pvBins; {
		// the next peak: higher than the two either side
		p := -1
		for j := k; j < pvBins; j++ {
			if pvPeak(mag, j) {
				p = j
				break
			}
		}
		if p < 0 {
			break
		}
		// its region runs to the dip before the next peak
		hi := pvBins - 1
		for j := p + 1; j < pvBins; j++ {
			if pvPeak(mag, j) {
				hi = p
				for m := p + 1; m < j; m++ {
					if mag[m] < mag[hi] {
						hi = m
					}
				}
				break
			}
		}
		// its true pitch, from how far its phase moved since the last stretch
		d := ph[p] - ch.lastPhase[p]
		d -= float64(p) * expect
		d -= 2 * math.Pi * math.Round(d/(2*math.Pi))
		f := float64(p) + d*pvOver/(2*math.Pi) // in bins
		t := f * ratio                         // where it goes, in bins
		to := int(math.Round(t))
		if to >= 0 && to < pvBins {
			// Read with the window centred (each bin's sign turned by
			// (-1)^k, as the window's middle is half a stretch in), a
			// peak's phase is its sinusoid's phase at the middle of the
			// stretch; at its new pitch that moves on by its new
			// frequency each hop (kept by where it lands).
			ch.sumPhase[to] = math.Remainder(ch.sumPhase[to]+t*expect, 2*math.Pi)
			rot := ch.sumPhase[to] - (ph[p] + math.Pi*float64(p&1))
			sn, cs := math.Sincos(rot)
			// moved by a fraction of a bin: between the two whole bins either side
			sh := t - float64(p)
			s0 := math.Floor(sh)
			frac := sh - s0
			// what the interpolation loses of the window's shape (its
			// bins, centred, are 1/2 and 1/4 either side): its energy
			// falls to (1-f)^2 + f^2 + 4/3 f(1-f)
			keep := 1 / math.Sqrt((1-frac)*(1-frac)+frac*frac+4.0/3*frac*(1-frac))
			sn, cs = sn*keep, cs*keep
			for k := lo; k <= hi; k++ {
				re, im := ch.re[k], ch.im[k]
				if k&1 == 1 {
					re, im = -re, -im
				}
				zr, zi := re*cs-im*sn, re*sn+im*cs // centred, and turned
				j := k + int(s0)
				for _, w := range [2]struct {
					j int
					g float64
				}{{j, 1 - frac}, {j + 1, frac}} {
					if w.j < 0 || w.j >= pvBins || w.g == 0 {
						continue
					}
					g := w.g
					if w.j&1 == 1 {
						g = -g
					}
					sre[w.j] += g * zr
					sim[w.j] += g * zi
				}
			}
		}
		lo, k = hi+1, hi+1
	}
	copy(ch.lastPhase, ph)
	// the share of the power the shift kept (a shift up loses what goes
	// past half the rate)
	var ein, eout float64
	for k := 0; k < pvBins; k++ {
		ein += mag[k] * mag[k]
		eout += sre[k]*sre[k] + sim[k]*sim[k]
	}
	if ein > 1e-20 {
		ch.kept = 0.8*ch.kept + 0.2*math.Min(1.5, eout/ein)
	}
	// the whole spectrum, the negative half mirrored, so the sound is real
	for k := 0; k < pvBins; k++ {
		ch.re[k], ch.im[k] = sre[k], sim[k]
	}
	ch.im[0], ch.im[pvN/2] = 0, 0
	for k := 1; k < pvN/2; k++ {
		ch.re[pvN-k], ch.im[pvN-k] = ch.re[k], -ch.im[k]
	}
	pvFFT.run(ch.re, ch.im, true)
	// the window twice over, overlapping eight times, adds to 3/8 of 8
	g := 1 / (float64(pvN) * 0.375 * pvOver)
	for i := 0; i < pvN; i++ {
		ch.acc[i] += g * pvWindow[i] * ch.re[i]
	}
	copy(ch.out, ch.acc[:pvHop]) // read as out[at-pvDelay], at from pvDelay to pvN
	copy(ch.acc, ch.acc[pvHop:])
	clear(ch.acc[2*pvN-pvHop:])
	copy(ch.in, ch.in[pvHop:])
}

// pvPeak says whether bin k stands above the two either side of it.
func pvPeak(mag []float64, k int) bool {
	v := mag[k]
	if v == 0 {
		return false
	}
	for d := 1; d <= 2; d++ {
		if k-d >= 0 && mag[k-d] >= v {
			return false
		}
		if k+d < len(mag) && mag[k+d] > v {
			return false
		}
	}
	return true
}

// fftTables are a radix-2 FFT's twiddles and bit-reversal order for n.
type fftTables struct {
	n      int
	cs, sn []float64
	rev    []int
}

func newFFTTables(n int) *fftTables {
	t := &fftTables{n: n, cs: make([]float64, n/2), sn: make([]float64, n/2), rev: make([]int, n)}
	for i := range t.cs {
		t.sn[i], t.cs[i] = math.Sincos(-2 * math.Pi * float64(i) / float64(n))
	}
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i := range t.rev {
		r := 0
		for b := 0; b < bits; b++ {
			if i&(1<<b) != 0 {
				r |= 1 << (bits - 1 - b)
			}
		}
		t.rev[i] = r
	}
	return t
}

// run transforms re, im in place: forward, or inverse (unscaled).
func (t *fftTables) run(re, im []float64, inverse bool) {
	n := t.n
	for i, r := range t.rev {
		if i < r {
			re[i], re[r] = re[r], re[i]
			im[i], im[r] = im[r], im[i]
		}
	}
	sign := 1.0
	if inverse {
		sign = -1
	}
	for size := 2; size <= n; size <<= 1 {
		half, step := size/2, n/size
		for start := 0; start < n; start += size {
			for j := 0; j < half; j++ {
				wr, wi := t.cs[j*step], sign*t.sn[j*step]
				a, b := start+j, start+j+half
				xr := re[b]*wr - im[b]*wi
				xi := re[b]*wi + im[b]*wr
				re[b], im[b] = re[a]-xr, im[a]-xi
				re[a], im[a] = re[a]+xr, im[a]+xi
			}
		}
	}
}
