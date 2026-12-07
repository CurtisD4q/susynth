package mint

import (
	"strings"

	"github.com/CurtisD4q/min-kit/term"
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

// A slider's look, for drawing one in a place of your own.
//
// SliderLine is how a Slider row draws its value: a line up to the knob,
// then dots (━━━━●·······). The set part and the rest differ in shape, not
// only in colour, so they read apart without colour too; plain terminals
// draw ====*....... Use it wherever a level or a share is shown as a
// slider, such as a column of run lengths, so it matches the Slider rows.

// sliderCells is the slider's line and dots, without colour: width cells
// with the knob frac (0 to 1) of the way along.
func sliderCells(width int, frac float64) (line, dots string) {
	if width < 1 {
		return "", ""
	}
	if frac != frac || frac < 0 { // NaN, or less than nothing
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	at := floorf(frac * float64(width-1))
	return term.Profile().RepeatTo("━", at), term.Profile().RepeatTo("·", width-1-at)
}

// SliderLine is a slider width cells wide, its knob frac (0 to 1) of the
// way along, in the theme's colours.
func SliderLine(width int, frac float64) string {
	if width < 1 {
		return ""
	}
	line, dots := sliderCells(width, frac)
	return C.Accent + line + "●" + C.Dim + dots + term.Reset
}

// SliderText is the same slider without colours, for a place that takes
// plain text (a table cell, a row's value).
func SliderText(width int, frac float64) string {
	if width < 1 {
		return ""
	}
	line, dots := sliderCells(width, frac)
	return line + "●" + dots
}
