package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
)

// render -levels: how loud each track was in each section of the song (or
// over the whole render, for a set that is not a song), as its fader left
// it and before the master mixer and mastering, so a set can be balanced
// from one render. A track that keeps getting louder, section after
// section, though nothing in the set turns it up, is said: an instrument
// whose notes ring on and pile up does that.

const (
	levelSilent = -70.0 // dB: below this a track is not playing there
	levelRise   = 6.0   // dB a track may grow, first section to last, before it is said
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
	rise  float64   // dB it grew, when it is said to (0: not)
}

// levelTable makes the table of what e kept (engine.KeepLevels), for code,
// over a render of total samples.
func levelTable(e *engine.Engine, code string, total int64) (spans []levelSpan, rows []levelRow) {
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
	// a track whose level the set moves as it plays may rise as it likes
	// (one set once, at the start, is only where its fader stands)
	moved := map[string]bool{}
	for _, m := range glicol.Parse(code).Moves {
		if m.Kind == "level" && (m.Beat > 0 || m.Over > 0) {
			moved[m.Name] = true
		}
	}
	buses := map[string]bool{}
	for _, b := range glicol.Buses(code) {
		buses[b.Name] = true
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
			for i := int(a / engine.LevelBin); i < len(bins) && int64(i)*engine.LevelBin < b; i++ {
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
		if !moved[name] && !buses[name] {
			r.rise = rising(r.db)
		}
		rows = append(rows, r)
	}
	return spans, rows
}

// rising is how far a track grew from the first section it plays in to
// the last, when it grew all the way (never dropping by more than a dB)
// and by more than levelRise; else 0.
func rising(db []float64) float64 {
	var heard []float64
	for _, v := range db {
		if !math.IsNaN(v) {
			heard = append(heard, v)
		}
	}
	if len(heard) < 3 {
		return 0
	}
	for i := 1; i < len(heard); i++ {
		if heard[i] < heard[i-1]-1 {
			return 0
		}
	}
	if d := heard[len(heard)-1] - heard[0]; d > levelRise {
		return d
	}
	return 0
}

// printLevels writes the table, and says each track that rose.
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
		if r.rise > 0 {
			fmt.Fprintf(&b, "  ← rises %.0f dB", r.rise)
		}
		b.WriteByte('\n')
	}
	fmt.Print(b.String())
	for _, r := range rows {
		if r.rise > 0 {
			fmt.Fprintf(os.Stderr, "warning: %s gets %.0f dB louder, section by section, though nothing in the set turns it up: an instrument whose notes ring on and pile up does this (a plug-in's sustain)\n", r.track, r.rise)
		}
	}
}

// writeLevels writes the table to a CSV file: a row a track, a column a
// section, empty where the track is not playing.
func writeLevels(file string, spans []levelSpan, rows []levelRow) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	head := []string{"track"}
	for _, sp := range spans {
		head = append(head, sp.name)
	}
	w.Write(head)
	for _, r := range rows {
		rec := []string{r.track}
		for _, v := range r.db {
			if math.IsNaN(v) {
				rec = append(rec, "")
			} else {
				rec = append(rec, strconv.FormatFloat(v, 'f', 1, 64))
			}
		}
		w.Write(rec)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
