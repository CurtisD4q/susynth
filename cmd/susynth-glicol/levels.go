package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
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
}

// levelTable makes the table of what e kept (engine.KeepLevels), over a
// render of total samples.
func levelTable(e *engine.Engine, total int64) (spans []levelSpan, rows []levelRow) {
	tracks, marks := e.Levels()
	if len(tracks) == 0 {
		return nil, nil
	}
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
		bins := tracks[name]
		r := levelRow{track: name}
		for _, sp := range spans {
			a := sp.from + int64(levelSkipStart*engine.SampleRate)
			b := sp.to - int64(levelSkipEnd*engine.SampleRate)
			sum, n := 0.0, 0
			from, to := binsInside(a, b, len(bins))
			for i := from; i < to; i++ {
				sum += bins[i]
				n++
			}
			db := math.NaN()
			if n > 0 && sum > 0 {
				if v := 10 * math.Log10(sum/float64(n)); v > levelSilent {
					db = v
				}
			}
			r.db = append(r.db, db)
		}
		rows = append(rows, r)
	}
	return spans, rows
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
	fmt.Fprintf(&b, "levels (dB, each track as its fader leaves it, before the master):\n  %-*s", nameW, "")
	widths := make([]int, len(spans))
	for i, sp := range spans {
		widths[i] = max(5, len(sp.name))
		fmt.Fprintf(&b, "  %*s", widths[i], sp.name)
	}
	b.WriteByte('\n')
	for _, r := range rows {
		fmt.Fprintf(&b, "  %-*s", nameW, r.track)
		for i, v := range r.db {
			cell := "·"
			if !math.IsNaN(v) {
				cell = fmt.Sprintf("%.0f", v)
			}
			fmt.Fprintf(&b, "  %*s", widths[i], cell)
		}
		b.WriteByte('\n')
	}
	fmt.Print(b.String())
}
