package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// Panels tuned by hand. A plug-in's face is made from what the plug-in
// says of itself, and some say little: the LSP plug-ins give no words for
// their values and keep times, frequencies and ratios as places from 0 to
// 1, and the Zam plug-ins give plain numbers with no unit. For those a
// tuning says what was found out by hand: the kind of plug-in it is, the
// controls its Play strip has, and its values in words (which the curves
// read as they read a plug-in's own). Each was checked on the plug-in
// itself; one that is not installed has no tuning.

// tuning is what is known by hand of a plug-in.
type tuning struct {
	kind  string   // the kind it is, or "" for what it is taken to be
	play  []string // its Play strip: controls' names, lower case, in order
	words func(name string, p plugin.Param, v float64) (string, bool)
}

// tuningOf is the tuning for the plug-in called name, by maker (its
// vendor and identifier), or nil.
func tuningOf(name, maker string) *tuning {
	n, mk := strings.ToLower(name), strings.ToLower(maker)
	switch {
	case strings.Contains(mk, "lsp"):
		return lspTuning(n)
	case strings.HasPrefix(n, "zam") || strings.HasPrefix(n, "zamaxim") || strings.HasPrefix(n, "zamulti"):
		return zamTuning(n)
	}
	return nil
}

func hzText2(hz float64) string {
	if hz >= 1000 {
		return fmt.Sprintf("%.3g kHz", hz/1000)
	}
	return fmt.Sprintf("%.3g Hz", hz)
}

func msText(ms float64) string {
	if ms >= 1000 {
		return fmt.Sprintf("%.3g s", ms/1000)
	}
	return fmt.Sprintf("%.3g ms", ms)
}

func dbText2(db float64) string { return fmt.Sprintf("%.1f dB", db) }

// ---- LSP ----------------------------------------------------------------

// lspLog is a place from 0 to 1 on LSP's scale for a time that starts at
// nothing: from a ten-thousandth of a unit to most, evenly in ratio. (An
// attack of 20 ms is at 0.726 of 0 to 2000 ms, a release of 100 ms at
// 0.779 of 0 to 5000 ms: both fall on this scale.)
func lspLog(frac, most float64) float64 { return 1e-4 * math.Pow(most/1e-4, frac) }

// lspTuning is the LSP plug-ins: their controls are places from 0 to 1
// with no words, on scales found from the values they start at.
func lspTuning(n string) *tuning {
	dyn := strings.Contains(n, "compressor") || strings.Contains(n, "gate") || strings.Contains(n, "expander") || strings.Contains(n, "dynamic")
	t := &tuning{}
	switch {
	case strings.HasPrefix(n, "filter "):
		t.kind = "filter"
		t.play = []string{"filter type", "frequency", "gain", "quality factor", "filter slope", "filter mode", "input gain", "output gain"}
	case strings.HasPrefix(n, "oscillator "):
		t.kind = "utility"
		t.play = []string{"function", "frequency", "output gain", "duty ratio", "dc offset", "initial phase", "operation mode"}
	case strings.Contains(n, "parametric equalizer"):
		t.play = []string{"input gain", "output gain", "filter type 0", "frequency 0", "gain 0", "quality factor 0", "equalizer mode"}
	case strings.HasPrefix(n, "limiter "):
		t.play = []string{"threshold", "knee", "lookahead", "attack time", "release time", "operating mode", "input gain", "output gain"}
	}
	t.words = func(_ string, p plugin.Param, v float64) (string, bool) {
		l := strings.ToLower(p.Name)
		unit := p.Min == 0 && p.Max == 1
		frac := math.Max(0, math.Min(1, v))
		switch {
		case p.Flags&plugin.FlagStepped != 0:
			return "", false
		case p.Min < 0 && p.Max <= 80 && (strings.Contains(l, "gain") || strings.Contains(l, "threshold") || hasWord(l, "knee") ||
			hasWord(l, "reduction") || strings.Contains(l, "zone") || strings.Contains(l, "preamp") || strings.Contains(l, "makeup")):
			return dbText2(v), true
		case unit && strings.Contains(l, "frequency") && !strings.HasPrefix(n, "oscillator "):
			return hzText2(10 * math.Pow(2400, frac)), true // 10 Hz to 24 kHz
		case unit && dyn && hasWord(l, "ratio"):
			return fmt.Sprintf("%.3g:1", math.Pow(100, frac)), true // 1:1 to 100:1
		case unit && dyn && (l == "attack" || l == "attack time"):
			return msText(lspLog(frac, 2000)), true
		case unit && dyn && (l == "release" || l == "release time"):
			return msText(lspLog(frac, 5000)), true
		}
		return "", false
	}
	return t
}

// ---- Zam ----------------------------------------------------------------

// zamTuning is the Zam plug-ins: their numbers are in units their names
// do not give (their source does): milliseconds, decibels, hertz.
func zamTuning(n string) *tuning {
	t := &tuning{}
	switch {
	case strings.HasPrefix(n, "zamcomp"):
		t.play = []string{"threshold", "ratio", "attack", "release", "knee", "makeup", "slew", "sidechain"}
	case strings.HasPrefix(n, "zamgate"):
		t.play = []string{"threshold", "max gate close", "attack", "release", "makeup", "mode open/shut", "sidechain"}
	case strings.HasPrefix(n, "zamaxim"):
		t.play = []string{"threshold", "output ceiling", "release"}
	case strings.HasPrefix(n, "zamdelay"):
		t.play = []string{"time", "sync bpm", "divisor", "feedback", "dry/wet", "lpf", "output gain", "invert"}
	case strings.HasPrefix(n, "zameq2"):
		t.play = []string{"boost/cut l", "frequency l", "boost/cut 1", "frequency 1", "boost/cut 2", "frequency 2", "boost/cut h", "frequency h"}
	case strings.HasPrefix(n, "zamulticomp"):
		t.play = []string{"threshold 1", "threshold 2", "threshold 3", "ratio1", "ratio2", "ratio3", "crossover freq 1", "crossover freq 2"}
	case strings.HasPrefix(n, "zamdynamiceq"):
		t.kind = "dynamics" // its curve is its compressor's: the band it moves has no gain of its own to draw
		t.play = []string{"threshold", "ratio", "target frequency", "target width", "max boost/cut", "detect frequency", "attack", "release"}
	case strings.HasPrefix(n, "zamtube"):
		t.play = []string{"tube drive", "bass", "mids", "treble", "tone stack model", "input level", "insane boost"}
	}
	delay := strings.HasPrefix(n, "zamdelay")
	t.words = func(_ string, p plugin.Param, v float64) (string, bool) {
		l := strings.ToLower(p.Name)
		switch {
		case delay && l == "divisor":
			// a whole note cut in two this many times less one
			return fmt.Sprintf("1/%d", 1<<max(0, min(4, int(math.Round(v))-1))), true
		case delay && l == "time":
			return msText(v), true
		case strings.HasPrefix(l, "attack") || strings.HasPrefix(l, "release"):
			return msText(v), true
		case strings.HasPrefix(l, "ratio"):
			return fmt.Sprintf("%.3g:1", v), true
		case strings.HasPrefix(l, "threshold") || strings.HasPrefix(l, "makeup") || strings.HasPrefix(l, "knee") || strings.Contains(l, "boost/cut") ||
			strings.Contains(l, "gain") || l == "max gate close" || l == "output ceiling" || l == "master trim" || strings.HasSuffix(l, "hz"):
			return dbText2(v), true
		case strings.Contains(l, "freq") || l == "lpf":
			return hzText2(v), true
		}
		return "", false
	}
	return t
}
