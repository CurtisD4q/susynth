package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// render -levels: how loud each track was in each section of the song (or
// over the whole render, for a set that is not a song), as its fader left
// it and before the master mixer and mastering, so a set can be balanced
// from one render.

const (
	levelSilent = -70.0 // dB: below this a track is not playing there
	// what of each section is measured: not its first moments, which hold
	// what rings on from the section before, nor its last
	levelSkipStart, levelSkipEnd = 0.3, 0.05 // seconds
)

type levelSpan struct {
	name     string
	from, to int64 // samples
}

type levelRow struct {
	track string
	db    []float64 // by span; NaN where it is not playing
	// crest is how far its peaks stand above its level, in dB: the most of
	// the sections it plays in (NaN: it plays in none). A pad is about 6,
	// a kick about 15, a hat over 20: the spiky ones are what a limiter
	// has to hold down, and so what keep a mix from being made louder.
	crest float64
	// peak is its highest sample in the sections it plays in, in dB (NaN:
	// it plays in none). The limiter holds down the mix's highest peaks,
	// so the track with the highest is what keeps a mix from being made
	// louder, however spiky or smooth it is.
	peak float64
}

// levelTable makes the table of what e kept (engine.KeepLevels), over a
// render of total samples.
func levelTable(e *engine.Engine, total int64) (spans []levelSpan, rows []levelRow) {
	tracks, marks := e.Levels()
	if len(tracks) == 0 {
		return nil, nil
	}
	peaks := e.LevelPeaks()
	// the sections, each from its mark to the next ("" ends the song)
	seen := map[string]int{}
	for i, m := range marks {
		if m.Name == "" || m.At >= total {
			continue
		}
		to := total
		if i+1 < len(marks) {
			to = min(marks[i+1].At, total)
		}
		name := m.Name
		if seen[m.Name]++; seen[m.Name] > 1 { // the song again, or a section played twice
			name += " " + strconv.Itoa(seen[m.Name])
		}
		spans = append(spans, levelSpan{name, m.At, to})
	}
	if len(spans) == 0 {
		spans = []levelSpan{{"whole", 0, total}}
	}
	names := make([]string, 0, len(tracks))
	for name := range tracks {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		bins, pk := tracks[name], peaks[name]
		r := levelRow{track: name, crest: math.NaN(), peak: math.NaN()}
		for _, sp := range spans {
			a := sp.from + int64(levelSkipStart*engine.SampleRate)
			b := sp.to - int64(levelSkipEnd*engine.SampleRate)
			sum, n, peak := 0.0, 0, 0.0
			from, to := binsInside(a, b, len(bins))
			for i := from; i < to; i++ {
				sum += bins[i]
				n++
				if i < len(pk) {
					peak = max(peak, pk[i])
				}
			}
			db := math.NaN()
			if n > 0 && sum > 0 {
				if v := 10 * math.Log10(sum/float64(n)); v > levelSilent {
					db = v
					if c := crestDB(peak, sum/float64(n)); math.IsNaN(r.crest) || c > r.crest {
						r.crest = c
					}
					if peak > 0 {
						if p := 20 * math.Log10(peak); math.IsNaN(r.peak) || p > r.peak {
							r.peak = p
						}
					}
				}
			}
			r.db = append(r.db, db)
		}
		rows = append(rows, r)
	}
	return spans, rows
}

// crestDB is how far a peak (a sample, from 0 up) stands above a level
// (a mean square), in dB.
func crestDB(peak, meanSquare float64) float64 {
	if peak <= 0 || meanSquare <= 0 {
		return 0
	}
	return 20*math.Log10(peak) - 10*math.Log10(meanSquare)
}

// peakBar is a peak drawn: a block for each 3 dB it stands above -36 dB,
// so the tracks whose peaks reach highest stand out down the column.
func peakBar(peak float64) string {
	if math.IsNaN(peak) || peak <= -36 {
		return ""
	}
	return strings.Repeat("█", min(12, int(math.Round((peak+36)/3))))
}

// binsInside are the bins (of engine.LevelBin samples, n of them) wholly
// inside samples a to b, from the first to the one after the last: a bin
// across a section's edge holds some of the section beside it, as a kick
// that starts the next section, and is left out.
func binsInside(a, b int64, n int) (from, to int) {
	from = int((max(a, 0) + engine.LevelBin - 1) / engine.LevelBin)
	to = min(n, int(b/engine.LevelBin))
	return from, max(from, to)
}

// printLevels writes the table.
func printLevels(spans []levelSpan, rows []levelRow) {
	if len(rows) == 0 {
		return
	}
	nameW := len("track")
	for _, r := range rows {
		nameW = max(nameW, len(r.track))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "levels (dB, each track as its fader leaves it, before the master; peak: its highest sample; crest: its peaks above its level):\n  %-*s", nameW, "")
	widths := make([]int, len(spans))
	for i, sp := range spans {
		name := sp.name
		if name == "peak" || name == "crest" { // a section named as a column is
			name = "[" + name + "]"
		}
		widths[i] = max(5, len(name))
		fmt.Fprintf(&b, "  %*s", widths[i], name)
	}
	b.WriteString("   peak  crest\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "  %-*s", nameW, r.track)
		for i, v := range r.db {
			cell := "·"
			if !math.IsNaN(v) {
				cell = fmt.Sprintf("%.0f", v)
			}
			fmt.Fprintf(&b, "  %*s", widths[i], cell)
		}
		if math.IsNaN(r.peak) {
			b.WriteString("      ·      ·\n")
			continue
		}
		fmt.Fprintf(&b, "  %5.0f  %5.0f  %s\n", r.peak, r.crest, peakBar(r.peak))
	}
	fmt.Fprint(stdout, b.String())
}
