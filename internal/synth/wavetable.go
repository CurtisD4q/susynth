package synth

import (
	"math"
	"sync"
)

// Band-limited wave tables: one shape, made again with fewer and fewer of
// its harmonics, so whatever note plays it, none passes half the sample
// rate (where it would fold back as a tone that is not in the music).
// Each table is one cycle, read with linear interpolation.

const (
	wtLen    = 2048 // samples a cycle
	wtTables = 11   // tables keep 1, 2, 4 ... 1024 harmonics
)

type waveTable []float64

type waveTables [wtTables]waveTable

// at reads the table at phase (0 to 1).
func (t waveTable) at(phase float64) float64 {
	x := phase * wtLen
	i := int(x)
	f := x - float64(i)
	i &= wtLen - 1
	return t[i] + (t[(i+1)&(wtLen-1)]-t[i])*f
}

// forStep is the table to play at dt cycles a sample: the one with the
// most harmonics that all stay under half the sample rate.
func (ts *waveTables) forStep(dt float64) waveTable {
	most := 0.5 / math.Max(dt, 1e-9) // harmonics that fit
	for k := wtTables - 1; k > 0; k-- {
		if float64(int(1)<<k) <= most {
			return ts[k]
		}
	}
	return ts[0]
}

// newWaveTables makes the tables for one cycle of shape, given as
// wtLen samples. Each table is the one before with the next harmonics
// added, and the sines come from one table of a cycle: a few milliseconds
// in all, as a voice is made the first time.
func newWaveTables(shape []float64) *waveTables {
	half := wtLen / 2
	cs, sn := make([]float64, wtLen), make([]float64, wtLen)
	for i := range cs {
		a := 2 * math.Pi * float64(i) / wtLen
		cs[i], sn[i] = math.Cos(a), math.Sin(a)
	}
	re, im := make([]float64, half), make([]float64, half)
	var dc float64
	for i, x := range shape {
		dc += x
		for h := 1; h < half; h++ {
			k := (h * i) & (wtLen - 1)
			re[h] += x * cs[k]
			im[h] -= x * sn[k]
		}
	}
	dc /= wtLen
	var ts waveTables
	sum := make([]float64, wtLen)
	for i := range sum {
		sum[i] = dc
	}
	h := 1
	for k := range ts {
		for ; h <= 1<<k && h < half; h++ {
			a, b := 2/float64(wtLen)*re[h], 2/float64(wtLen)*im[h]
			for i := range sum {
				m := (h * i) & (wtLen - 1)
				sum[i] += a*cs[m] - b*sn[m]
			}
		}
		ts[k] = append(waveTable(nil), sum...)
	}
	return &ts
}

var (
	chipOnce sync.Once
	chipTabs *waveTables
)

// chipTables are the band-limited tables of chipbass's 32-step triangle,
// made the first time a chipbass plays.
func chipTables() *waveTables {
	chipOnce.Do(func() {
		shape := make([]float64, wtLen)
		for i := range shape {
			shape[i] = chipbassLevel(i * 32 / wtLen)
		}
		chipTabs = newWaveTables(shape)
	})
	return chipTabs
}

var (
	pulseOnce [3]sync.Once
	pulseTabs [3]*waveTables
)

// pulseTables are the band-limited tables of chiplead's pulse, for widths
// 1/8, 1/4 and 1/2 (w is 0, 1 or 2), at -0.5 to 0.5 with no lean.
func pulseTables(w int) *waveTables {
	pulseOnce[w].Do(func() {
		width := [3]float64{0.125, 0.25, 0.5}[w]
		shape := make([]float64, wtLen)
		for i := range shape {
			if float64(i)/wtLen < width {
				shape[i] = width - 1
			} else {
				shape[i] = width
			}
		}
		pulseTabs[w] = newWaveTables(shape)
	})
	return pulseTabs[w]
}

// dcBlock is a one-pole high-pass: it takes out a steady lean to one
// side, and nothing that is heard. Its zero value has its corner at 3 Hz
// for 48 kHz (a C1 loses 0.04 dB).
type dcBlock struct{ x1, y1, pole float64 }

// newDCBlockAt is a dcBlock with its corner at hz.
func newDCBlockAt(hz, sr float64) *dcBlock { return &dcBlock{pole: 1 - 2*math.Pi*hz/sr} }

const dcPole3Hz = 1 - 2*math.Pi*3/48000

func (d *dcBlock) run(x float64) float64 {
	p := d.pole
	if p == 0 {
		p = dcPole3Hz
	}
	y := x - d.x1 + p*d.y1
	d.x1, d.y1 = x, y
	return y
}
