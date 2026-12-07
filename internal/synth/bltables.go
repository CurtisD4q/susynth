package synth

import (
	"math"
	"sync"
)

// Band-limited ramps and triangles, read from tables made with fewer and
// fewer harmonics, a quarter of an octave apart: whatever the note, the
// table played has every harmonic under half the sample rate, and its top
// one within a quarter-octave of it (above 20 kHz at 48 kHz). The saws,
// squares and pulses are all made from the ramp (a pulse is one ramp less
// another a width behind), so they share it. They were made with polyBLEP
// edges, which leave folded-back tones 45 to 60 dB under the note; the
// tables leave them 75 dB or more under.

const (
	blLen    = 4096 // samples a cycle: the top harmonic, 1024, gets four
	blMaxH   = 1024
	blTables = 41 // 1024 harmonics down to 1, a quarter-octave apart
)

type blTable [blLen + 1]float32 // one more, the first again, so a read needs no wrap

type blTableSet [blTables]*blTable

// blHarmonics is how many harmonics table j keeps.
func blHarmonics(j int) int {
	return max(1, int(float64(blMaxH)*math.Exp2(-float64(j)/4)))
}

// blKeeps is blHarmonics for every table, as floats, falling.
var blKeeps = func() (k [blTables]float64) {
	for j := range k {
		k[j] = float64(blHarmonics(j))
	}
	return k
}()

// blIndex is the table to play at dt cycles a sample: the first (the one
// with the most harmonics) whose harmonics all stay under half the
// sample rate.
func blIndex(dt float64) int {
	if dt < 0 {
		dt = -dt
	}
	most := 0.5 / math.Max(dt, 1e-9) // harmonics that fit
	lo, hi := 0, blTables-1          // the first j with blKeeps[j] <= most
	for lo < hi {
		m := (lo + hi) / 2
		if blKeeps[m] <= most {
			hi = m
		} else {
			lo = m + 1
		}
	}
	return lo
}

func (t *blTable) at(phase float64) float64 {
	x := phase * blLen
	i := int(x)
	if i >= blLen || i < 0 {
		i = ((i % blLen) + blLen) % blLen
		x = float64(i)
	}
	f := float32(x - float64(i))
	return float64(t[i] + (t[i+1]-t[i])*f)
}

// newBLTables makes the tables of a shape given as sine and cosine
// amplitudes for each harmonic (h from 1): each table the one before it
// with the harmonics past its count taken off.
func newBLTables(sinAmp, cosAmp func(h int) float64) *blTableSet {
	cs := make([]float64, blLen)
	sn := make([]float64, blLen)
	for i := range cs {
		a := 2 * math.Pi * float64(i) / blLen
		cs[i], sn[i] = math.Cos(a), math.Sin(a)
	}
	// built from the fewest harmonics up, each table the last with more
	sum := make([]float64, blLen)
	var ts blTableSet
	h := 1
	for j := blTables - 1; j >= 0; j-- {
		for ; h <= blHarmonics(j); h++ {
			a, b := sinAmp(h), cosAmp(h)
			if a == 0 && b == 0 {
				continue
			}
			for i := range sum {
				m := (h * i) & (blLen - 1)
				sum[i] += a*sn[m] + b*cs[m]
			}
		}
		t := new(blTable)
		for i, v := range sum {
			t[i] = float32(v)
		}
		t[blLen] = t[0]
		ts[j] = t
	}
	return &ts
}

var (
	rampOnce, triOnce sync.Once
	rampTabs, triTabs *blTableSet
)

// rampBL is a band-limited 2p-1 (a rising ramp from -1 to 1, falling back
// at phase 0) at phase p, stepping dt a sample: what 2p-1-polyBLEP(p, dt)
// was, without the folding back.
func rampBL(p, dt float64) float64 {
	rampOnce.Do(func() {
		// 2p-1 = -(2/pi) sum sin(2 pi h p) / h
		rampTabs = newBLTables(func(h int) float64 { return -2 / (math.Pi * float64(h)) }, func(int) float64 { return 0 })
	})
	return rampTabs[blIndex(dt)].at(p)
}

// triBL is a band-limited 4|p-0.5|-1: 1 at phase 0, -1 at a half.
func triBL(p, dt float64) float64 {
	triOnce.Do(func() {
		// 4|p-0.5|-1 = (8/pi^2) sum over odd h of cos(2 pi h p) / h^2
		triTabs = newBLTables(func(int) float64 { return 0 }, func(h int) float64 {
			if h%2 == 0 {
				return 0
			}
			return 8 / (math.Pi * math.Pi * float64(h*h))
		})
	})
	return triTabs[blIndex(dt)].at(p)
}

// pulseRamp is a band-limited pulse of width w (0..1) at phase p: one ramp
// less another a width behind, -2w+... as blepPulse was: 2(w-1) for the
// first w of the cycle, 2w for the rest, so it has no lean.
func pulseRamp(p, dt, w float64) float64 {
	q := p + (1 - w)
	q -= math.Floor(q)
	return rampBL(p, dt) - rampBL(q, dt)
}
