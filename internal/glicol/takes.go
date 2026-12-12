package glicol

import (
	"regexp"
	"strconv"
	"strings"
)

// Samples can come from the room and be fitted to the tempo, by comments:
//
//	// record \take 4 beats        4 beats of live input, from the next bar
//	// fit \guitar 4 beats          the sample stretched to 4 beats, at the tempo
//	// fit \vocal 8 beats tones     stretched as a melody (not cut at its hits)
//
// A recording is made when the line is new or changed; until it is, the
// name plays silence. A fitted sample is made again when the tempo changes.

// Take is a recording a set asks for.
type Take struct {
	Name  string
	Beats float64
	Line  int
}

// Fit is a sample a set fits to a number of beats.
type Fit struct {
	Name  string
	Beats float64
	Tones bool // stretched as a melody; else cut at its hits
	Line  int
}

var (
	recordLine = regexp.MustCompile(`^\s*//\s*record\s+\\([A-Za-z0-9_-]+)\s+([0-9]*\.?[0-9]+)\s+beats?\s*$`)
	fitLine    = regexp.MustCompile(`^\s*//\s*fit\s+\\([A-Za-z0-9_-]+)\s+([0-9]*\.?[0-9]+)\s+beats?(\s+tones|\s+beats)?\s*$`)
)

// Takes are the recordings code asks for.
func Takes(code string) []Take {
	var out []Take
	for i, line := range strings.Split(code, "\n") {
		if m := recordLine.FindStringSubmatch(line); m != nil {
			b, _ := strconv.ParseFloat(m[2], 64)
			out = append(out, Take{Name: m[1], Beats: b, Line: i + 1})
		}
	}
	return out
}

// Fits are the samples code fits to the tempo.
func Fits(code string) []Fit {
	var out []Fit
	for i, line := range strings.Split(code, "\n") {
		if m := fitLine.FindStringSubmatch(line); m != nil {
			b, _ := strconv.ParseFloat(m[2], 64)
			out = append(out, Fit{Name: m[1], Beats: b, Tones: strings.TrimSpace(m[3]) == "tones", Line: i + 1})
		}
	}
	return out
}

// RenameSamples gives code with each sample of names (\take) called as
// names says (\take__r2), for Glicol: a sample changed under the same
// name would not reach the sp already playing it.
func RenameSamples(code string, names map[string]string) string {
	if len(names) == 0 {
		return code
	}
	lines := strings.Split(code, "\n")
	for i, line := range lines {
		body, comment := line, ""
		if j := strings.Index(line, "//"); j >= 0 {
			body, comment = line[:j], line[j:]
		}
		body = sampleName.ReplaceAllStringFunc(body, func(w string) string {
			if to, ok := names[w[1:]]; ok {
				return `\` + to
			}
			return w
		})
		lines[i] = body + comment
	}
	return strings.Join(lines, "\n")
}

func takeMistakes(code string) []Mistake {
	var out []Mistake
	for _, t := range Takes(code) {
		if t.Beats <= 0 || t.Beats > 64 {
			out = append(out, Mistake{t.Line, "record \\" + t.Name + ": from a beat to 64 beats"})
		}
	}
	for _, f := range Fits(code) {
		if f.Beats <= 0 || f.Beats > 64 {
			out = append(out, Mistake{f.Line, "fit \\" + f.Name + ": from a beat to 64 beats"})
		}
	}
	return out
}
