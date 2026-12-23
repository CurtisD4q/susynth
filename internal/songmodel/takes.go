package songmodel

import (
	"regexp"
	"slices"
	"strconv"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// Samples can come from the room and be fitted to the tempo, by comments:
//
//	record \take 4 beats             4 beats of live input, from the next bar
//	record \riff 8 beats from lead   8 beats of the part lead's own sound (a bounce)
//	fit \guitar 4 beats              the sample stretched to 4 beats, at the tempo
//	fit \vocal 8 beats tones         stretched as a melody (not cut at its hits)
//	fit \take 4 beats to 16ths       and each hit moved to the nearest 16th
//
// A recording is made when the line is new or changed; until it is, the
// name plays silence. A fitted sample is made again when the tempo
// changes. internal/score reads what a fit line says (score.ReadFit).
var (
	recordLine = regexp.MustCompile(`^record\s+\\([A-Za-z0-9_-]+)\s+([0-9]*\.?[0-9]+)\s+beats?(?:\s+from\s+([a-z][a-z0-9_]*))?$`)
	fitLine    = regexp.MustCompile(`^(fit\s+\\[A-Za-z0-9_-]+\s+(?:[0-9]*\.?[0-9]+\s+beats?|(?:tones\s+)?to\s).*?)$`)
)

// RecordFields are a record line's sample, its beats and the part it
// records ("": live input).
func RecordFields(text string) []string { return recordLine.FindStringSubmatch(text) }

// FitFields are a fit line's words, for score.ReadFit.
func FitFields(text string) []string { return fitLine.FindStringSubmatch(text) }

// Take is a recording a set asks for.
type Take struct {
	Name  string
	Beats float64
	// From is the part whose own sound is recorded: a bounce. "" records
	// live input.
	From string
	Line int
}

// Takes are the recordings the comments ask for, in the order of their
// lines.
func Takes(lines []score.Line) []Take {
	var out []Take
	for _, l := range lines {
		if f := recordLine.FindStringSubmatch(l.Text); f != nil {
			b, _ := strconv.ParseFloat(f[2], 64)
			out = append(out, Take{Name: f[1], Beats: b, From: f[3], Line: l.No})
		}
	}
	return out
}

// Fits are the samples the comments fit to the tempo, and the lines that
// begin as a fit line and are not one.
func Fits(lines []score.Line) (fits []score.Fit, bad []int) {
	for _, l := range lines {
		f := fitLine.FindStringSubmatch(l.Text)
		if f == nil {
			continue
		}
		if fit, ok := score.ReadFit(f[1]); ok {
			fit.Line = l.No
			fits = append(fits, fit)
		} else {
			bad = append(bad, l.No)
		}
	}
	return fits, bad
}

// TakeMistakes are what is wrong with a set's recordings and fits: a
// length no sample can have, a bounce of a part that is not heard
// (missing says what is wrong with a part, or "" for one that is heard),
// a fit line that is not one (bad, as Fits gave them), and a fit to a grid
// alone of a sample whose length is not known.
func TakeMistakes(takes []Take, fits []score.Fit, bad []int, w Words, missing func(part string) string) []lang.Mistake {
	var out []lang.Mistake
	for _, t := range takes {
		if t.Beats <= 0 || t.Beats > 64 {
			out = append(out, lang.Mistake{Line: t.Line, Text: "record \\" + t.Name + ": from a beat to 64 beats"})
		}
		if t.From != "" {
			if why := missing(t.From); why != "" {
				out = append(out, lang.Mistake{Line: t.Line, Text: "record \\" + t.Name + ": " + why})
			}
		}
	}
	for _, l := range bad {
		out = append(out, lang.Mistake{Line: l, Text: "a fit line is " + w.Mark + " fit \\NAME 4 beats, then tones for a melody, then to 16ths (4ths, 8ths, 32nds, triplets) for its hits to be moved there, at 60% for part of the way"})
	}
	for _, f := range fits {
		taken := slices.ContainsFunc(takes, func(t Take) bool { return t.Name == f.Name })
		if f.Beats == 0 && f.Grid > 0 {
			if !taken {
				out = append(out, lang.Mistake{Line: f.Line, Text: "fit \\" + f.Name + ": say how many beats it is (" + w.Mark + " fit \\" + f.Name + " 4 beats to 16ths); only a recording the set makes is known"})
			}
			continue
		}
		if f.Beats <= 0 || f.Beats > 64 {
			out = append(out, lang.Mistake{Line: f.Line, Text: "fit \\" + f.Name + ": from a beat to 64 beats"})
		}
	}
	return out
}
