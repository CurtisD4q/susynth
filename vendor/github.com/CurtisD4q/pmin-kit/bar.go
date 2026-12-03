package mint

import (
	"strings"

	"github.com/CurtisD4q/pmin-kit/term"
)

// A bar that fills smoothly.
//
// Bar draws how far something has got in width cells, filling an eighth
// of a cell at a time (▏▎▍▌▋▊▉█), so it moves in fine steps where a bar of
// whole cells would jump. The filled part is in the accent colour and the
// rest is a faint track. In the ascii look it is # and -.

var eighths = []string{"", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

// barCells is the bar as its filled cells and its empty ones, without
// colour: frac of width, from 0 to 1.
func barCells(width int, frac float64) (full, track string) {
	if width < 1 {
		return "", ""
	}
	if frac != frac || frac < 0 { // NaN, or less than nothing
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	if look.Name == "ascii" {
		n := int(frac*float64(width) + 0.5)
		return strings.Repeat("#", n), strings.Repeat("-", width-n)
	}
	e := int(frac*float64(width)*8 + 0.5)
	whole, part := e/8, e%8
	full = strings.Repeat("█", whole) + eighths[part]
	rest := width - whole
	if part > 0 {
		rest--
	}
	return full, strings.Repeat("░", max(0, rest))
}

// Bar is a bar of width cells filled to frac (0 to 1), in the theme's
// colours.
func Bar(width int, frac float64) string {
	full, track := barCells(width, frac)
	return C.Accent + full + term.Reset + C.Dim + track + term.Reset
}

// BarText is the same bar without colours, for a place that takes plain
// text (a row's value, a title).
func BarText(width int, frac float64) string {
	full, track := barCells(width, frac)
	return full + track
}
