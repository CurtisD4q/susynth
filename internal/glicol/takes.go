package glicol

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Samples can come from the room and be fitted to the tempo, by comments:
//
//	// record \take 4 beats        4 beats of live input, from the next bar
//	// record \riff 8 beats from lead    8 beats of the chain lead's own sound (a bounce)
//	// fit \guitar 4 beats          the sample stretched to 4 beats, at the tempo
//	// fit \vocal 8 beats tones     stretched as a melody (not cut at its hits)
//
// A recording is made when the line is new or changed; until it is, the
// name plays silence. A fitted sample is made again when the tempo changes.

// Take is a recording a set asks for.
type Take struct {
	Name  string
	Beats float64
	// From is the chain whose own sound is recorded: a bounce. "" records
	// live input.
	From string
	Line int
}

// Fit is a sample a set fits to a number of beats.
type Fit struct {
	Name  string
	Beats float64
	Tones bool // stretched as a melody; else cut at its hits
	Line  int
}

var (
	recordLine = regexp.MustCompile(`^\s*//\s*record\s+\\([A-Za-z0-9_-]+)\s+([0-9]*\.?[0-9]+)\s+beats?(?:\s+from\s+([a-z][a-z0-9_]*))?\s*$`)
	fitLine    = regexp.MustCompile(`^\s*//\s*fit\s+\\([A-Za-z0-9_-]+)\s+([0-9]*\.?[0-9]+)\s+beats?(\s+tones|\s+beats)?\s*$`)
)

// Takes are the recordings code asks for.
func Takes(code string) []Take { return slices.Clone(Parse(code).Takes) }

func (s *Set) readTakes() {
	for _, c := range s.Said(KindRecord) {
		b, _ := strconv.ParseFloat(c.m[2], 64)
		s.Takes = append(s.Takes, Take{Name: c.m[1], Beats: b, From: c.m[3], Line: c.Line})
	}
	for _, c := range s.Said(KindFit) {
		b, _ := strconv.ParseFloat(c.m[2], 64)
		s.Fits = append(s.Fits, Fit{Name: c.m[1], Beats: b, Tones: strings.TrimSpace(c.m[3]) == "tones", Line: c.Line})
	}
}

// Fits are the samples code fits to the tempo.
func Fits(code string) []Fit { return slices.Clone(Parse(code).Fits) }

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

func (s *Set) takeMistakes() []Mistake {
	var out []Mistake
	for _, t := range s.Takes {
		if t.Beats <= 0 || t.Beats > 64 {
			out = append(out, Mistake{t.Line, "record \\" + t.Name + ": from a beat to 64 beats"})
		}
		if t.From != "" && !s.Hears(t.From) {
			out = append(out, Mistake{t.Line, "record \\" + t.Name + ": " + chainMissing(t.From)})
		}
	}
	for _, f := range s.Fits {
		if f.Beats <= 0 || f.Beats > 64 {
			out = append(out, Mistake{f.Line, "fit \\" + f.Name + ": from a beat to 64 beats"})
		}
	}
	return out
}
