package score

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// What a set says of its samples, whatever language it is written in (its
// adapter hands over the comment's words without their mark):
//
//	fit \guitar 4 beats                  stretched to 4 beats, cut at its hits
//	fit \vocal 8 beats tones             stretched as a melody
//	fit \take 4 beats to 16ths           and each hit moved to the nearest 16th
//	fit \take to 8ths at 60%             60% of the way (a recording's beats are known)
//	chop plays slices of \take           a note a hit, from middle C up
//	chop plays 8 slices of \take         a note an eighth of it

// Fit is a sample fitted to the tempo.
type Fit struct {
	Name  string
	Beats float64 // 0: as many as it was recorded for
	Tones bool    // stretched as a melody; else cut at its hits
	// Grid is the beats between the places its hits are moved to (0: they
	// keep their timing), and Pull how much of the way, up to 1.
	Grid, Pull float64
	Line       int
}

var (
	fitWords   = regexp.MustCompile(`^fit\s+\\([A-Za-z0-9_-]+)(?:\s+([0-9]*\.?[0-9]+)\s+beats?)?(?:\s+(tones|beats))?(?:\s+to\s+([a-z0-9]+)(?:\s+at\s+([0-9]+)%)?)?$`)
	sliceWords = regexp.MustCompile(`^(?:([0-9]+)\s+)?slices?\s+of\s+\\([A-Za-z0-9_-]+)$`)
)

// grids are the names of the places hits are moved to, in beats.
var grids = map[string]float64{
	"4ths": 1, "quarters": 1, "8ths": 0.5, "eighths": 0.5, "16ths": 0.25, "sixteenths": 0.25, "32nds": 0.125, "triplets": 1.0 / 3,
}

// ReadFit reads a fit line.
func ReadFit(words string) (Fit, bool) {
	m := fitWords.FindStringSubmatch(strings.TrimSpace(words))
	if m == nil || m[2] == "" && m[4] == "" {
		return Fit{}, false
	}
	f := Fit{Name: m[1], Tones: m[3] == "tones", Pull: 1}
	f.Beats, _ = strconv.ParseFloat(m[2], 64)
	if m[4] != "" {
		if f.Grid = grids[m[4]]; f.Grid == 0 {
			return Fit{}, false
		}
		if m[5] != "" {
			p, _ := strconv.ParseFloat(m[5], 64)
			f.Pull = math.Min(1, p/100)
		}
	}
	return f, true
}

// Slices is a sample cut in pieces for a part's notes to play.
type Slices struct {
	Of string
	N  int // so many equal ones; 0: one for each hit
}

// SliceBase is the note of the first slice; the next is a semitone up,
// and past the last they come round again.
const SliceBase = 60

// MaxSlices is the most equal slices a sample is cut in.
const MaxSlices = 64

// ReadSlices reads what an instrument's name says of slices.
func ReadSlices(name string) (Slices, bool) {
	m := sliceWords.FindStringSubmatch(strings.TrimSpace(name))
	if m == nil {
		return Slices{}, false
	}
	n, _ := strconv.Atoi(m[1])
	return Slices{Of: m[2], N: n}, true
}
