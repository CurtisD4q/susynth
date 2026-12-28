// Package testsamples is the samples susynth's tests play. No module and
// no part of the program brings a sample, so a test that needs one has it
// from here: made by sums as the test starts, and called nothing that a
// language calls a sample of its own.
package testsamples

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/CurtisD4q/susynth/internal/flacenc"
)

const rate = 48000

// The samples, each by what it is made to be.
const (
	Kick    = "test_kick"     // deep, and short
	Snare   = "test_snare"    // a tone and noise, short
	Clap    = "test_clap"     // three bursts of noise
	Hat     = "test_hat"      // a bright tick
	Tick    = "test_tick"     // nearly the same
	OpenHat = "test_open_hat" // a long bright hiss
	Sub     = "test_sub"      // a low tone that lasts
	Pad     = "test_pad"      // a dark chord that swells, two seconds
	Bell    = "test_bell"     // a high tone that rings
	Pluck   = "test_string"   // a plucked string: four notes, four seconds in all
)

// made is how each sample is made: how long it is in seconds, and its
// sound t seconds in, where n is a number by chance from -1 to 1.
var made = map[string]struct {
	secs float64
	at   func(t, n float64) float64
}{
	Kick:  {0.5, func(t, _ float64) float64 { return 0.9 * fades(t, 0.12) * tone(50*t+8*(1-math.Exp(-t/0.03))) }},
	Snare: {0.3, func(t, n float64) float64 { return fades(t, 0.07) * (0.4*tone(190*t) + 0.4*n) }},
	Clap: {0.4, func(t, n float64) float64 {
		v := fades(math.Mod(min(t, 0.0299), 0.01), 0.004)
		if t > 0.02 {
			v = fades(t-0.02, 0.06)
		}
		return 0.7 * v * n * tone(1200*t)
	}},
	Hat:     {0.2, func(t, n float64) float64 { return 0.6 * fades(t, 0.02) * n * tone(9000*t) }},
	Tick:    {0.2, func(t, n float64) float64 { return 0.6 * fades(t, 0.025) * n * tone(8500*t) }},
	OpenHat: {1, func(t, n float64) float64 { return 0.5 * fades(t, 0.25) * n * tone(9000*t) }},
	Sub:     {1.5, func(t, _ float64) float64 { return 0.8 * fades(t, 0.5) * tone(45*t) }},
	Pad: {2, func(t, _ float64) float64 {
		return 0.25 * min(1, t/0.4) * min(1, (2-t)/0.4) * (tone(110*t) + tone(165*t) + tone(220.7*t))
	}},
	Bell: {1.5, func(t, _ float64) float64 { return 0.5 * fades(t, 0.4) * (tone(1760*t) + 0.4*tone(4752*t)) }},
	Pluck: {4, func(t, _ float64) float64 {
		k := math.Floor(t)
		hz := 220 * math.Pow(2, []float64{0, 3, 7, 12}[min(int(k), 3)]/12)
		return 0.5 * fades(t-k, 0.35) * (tone(hz*t) + 0.4*tone(2*hz*t) + 0.2*tone(3*hz*t))
	}},
}

func tone(turns float64) float64    { return math.Sin(2 * math.Pi * turns) }
func fades(t, over float64) float64 { return min(1, t/0.001) * math.Exp(-t/over) }

// Set is the samples as the program takes a set of them
// (synth.SampleSet), and as a module's archive reads them.
type Set struct{}

// Names are the samples there are, sorted.
func (Set) Names() []string {
	var out []string
	for n := range made {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

var files sync.Map // name -> its FLAC file, once it is made

// FLAC is the file of the sample called name: one channel at 48000, in 16 bits.
func (Set) FLAC(name string) ([]byte, error) {
	if b, ok := files.Load(name); ok {
		return b.([]byte), nil
	}
	m, ok := made[name]
	if !ok {
		return nil, fmt.Errorf("there is no test sample called %s", name)
	}
	r := rand.New(rand.NewPCG(1, 2))
	x := make([]int32, int(m.secs*rate))
	for i := range x {
		x[i] = int32(math.Round(32767 * max(-1, min(1, m.at(float64(i)/rate, 2*r.Float64()-1)))))
	}
	var f file
	e, err := flacenc.NewTagged(&f, rate, 1, 16, nil)
	if err == nil {
		if err = e.Write(x); err == nil {
			err = e.Close()
		}
	}
	if err != nil {
		return nil, err
	}
	files.Store(name, f.b)
	return f.b, nil
}

// Zip is an archive of the samples, as a module that brings them has it.
func Zip() ([]byte, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range (Set{}).Names() {
		f, err := Set{}.FLAC(n)
		if err != nil {
			return nil, err
		}
		w, err := z.Create(n + ".flac")
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return b.Bytes(), err
}

// file is a file in memory, which the encoder goes back in.
type file struct {
	b  []byte
	at int
}

func (f *file) Write(p []byte) (int, error) {
	if need := f.at + len(p); need > len(f.b) {
		f.b = append(f.b, make([]byte, need-len(f.b))...)
	}
	copy(f.b[f.at:], p)
	f.at += len(p)
	return len(p), nil
}

func (f *file) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += int64(f.at)
	case io.SeekEnd:
		offset += int64(len(f.b))
	}
	if offset < 0 || offset > int64(len(f.b)) {
		return 0, fmt.Errorf("no such place in the file: %d", offset)
	}
	f.at = int(offset)
	return offset, nil
}
