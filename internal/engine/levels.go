package engine

import (
	"slices"

	"github.com/susynth/susynth-glicol/internal/synth"
)

// Levels kept for a render (render -levels): each track's sound, as its
// meter takes it, added up in tenths of a second, and where each section
// of a song began, so what plays can be said section by section.

// LevelBin is the samples each of Levels' sums covers.
const LevelBin = SampleRate / 10

// LevelMark is a section of a song beginning, at sample At; Name "" is the
// song ending.
type LevelMark struct {
	At   int64
	Name string
}

type levelLog struct {
	sums  map[string][]float64 // by track: the sum of squares of each bin's samples, both sides
	peaks map[string][]float64 // by track: the largest sample of each bin, either side
	marks []LevelMark
	bands map[string]*bandLog // nil: not kept
}

type bandLog struct {
	split *synth.Bands
	still int // frames it has been silent for
	sums  [][synth.BandCount]float64
}

// KeepBands is KeepLevels that keeps where in the range each track's sound
// sits as well.
func (e *Engine) KeepBands() {
	e.KeepLevels()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.levels.bands = map[string]*bandLog{}
}

// LevelBands are, by track, the mean square of each band (synth.BandEdges)
// in each bin of LevelBin samples, both sides together.
func (e *Engine) LevelBands() map[string][][synth.BandCount]float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.levels == nil || e.levels.bands == nil {
		return nil
	}
	out := map[string][][synth.BandCount]float64{}
	for name, b := range e.levels.bands {
		ms := slices.Clone(b.sums)
		for i := range ms {
			for k := range ms[i] {
				ms[i][k] /= LevelBin
			}
		}
		out[name] = ms
	}
	return out
}

// KeepLevels has the engine keep each track's level from now on.
func (e *Engine) KeepLevels() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.levels = &levelLog{sums: map[string][]float64{}, peaks: map[string][]float64{}}
}

// MarkSection says a song's section name begins at sample at ("" the song
// ends there), for the levels kept. Without KeepLevels it does nothing.
func (e *Engine) MarkSection(at int64, name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.levels == nil {
		return
	}
	e.levels.marks = append(e.levels.marks, LevelMark{At: at, Name: name})
}

// Levels are the levels kept: by track, the mean square of each bin of
// LevelBin samples (both sides), and the sections' marks in order.
func (e *Engine) Levels() (tracks map[string][]float64, marks []LevelMark) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.levels == nil {
		return nil, nil
	}
	tracks = map[string][]float64{}
	for name, sums := range e.levels.sums {
		ms := make([]float64, len(sums))
		for i, s := range sums {
			ms[i] = s / (2 * LevelBin)
		}
		tracks[name] = ms
	}
	marks = slices.Clone(e.levels.marks)
	slices.SortStableFunc(marks, func(a, b LevelMark) int { return int(a.At - b.At) })
	return tracks, marks
}

// LevelPeaks are, by track, the largest sample (either side, from 0 up)
// of each bin of LevelBin samples: beside Levels, how far a track's peaks
// stand above its level.
func (e *Engine) LevelPeaks() map[string][]float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.levels == nil {
		return nil
	}
	out := map[string][]float64{}
	for name, p := range e.levels.peaks {
		out[name] = slices.Clone(p)
	}
	return out
}

// keepLevel adds a track's block (n frames, from sample at) to its sums.
// e.mu is held.
func (l *levelLog) keep(name string, at int64, buf []float32, n int) {
	sums, peaks := l.sums[name], l.peaks[name]
	var bands *bandLog
	if l.bands != nil {
		if bands = l.bands[name]; bands == nil {
			bands = &bandLog{split: synth.NewBands(SampleRate)}
			l.bands[name] = bands
		}
	}
	if bands != nil && !slices.ContainsFunc(buf[:min(2*n, len(buf))], func(v float32) bool { return v > 1e-7 || v < -1e-7 }) {
		if bands.still = bands.still + n; bands.still > SampleRate/4 {
			bands = nil // silent, and its filters have died away
		}
	} else if bands != nil {
		bands.still = 0
	}
	for i := 0; i < n && 2*i+1 < len(buf); i++ {
		bin := int((at + int64(i)) / LevelBin)
		if bands != nil {
			for len(bands.sums) <= bin {
				bands.sums = append(bands.sums, [synth.BandCount]float64{})
			}
			for k, v := range bands.split.Split((float64(buf[2*i]) + float64(buf[2*i+1])) / 2) {
				bands.sums[bin][k] += v * v
			}
		}
		for len(sums) <= bin {
			sums, peaks = append(sums, 0), append(peaks, 0)
		}
		l, r := float64(buf[2*i]), float64(buf[2*i+1])
		sums[bin] += l*l + r*r
		peaks[bin] = max(peaks[bin], l, -l, r, -r)
	}
	l.sums[name], l.peaks[name] = sums, peaks
}
