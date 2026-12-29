package live

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/near"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/music"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Doubts are the comment lines of code that were most likely meant to do
// something and do not, or do less than they say: the set plays, and is
// told so. What a language says is wrong in a line is not here
// (lang.Checker's Mistakes). A comment that is only words to a person is
// left alone, so each of these has to be all but the line it was meant
// for.
func Doubts(l lang.Reader, code string) []lang.Mistake {
	s := songmodel.For(l, code)
	var out []lang.Mistake
	say := func(line int, text string, a ...any) {
		out = append(out, lang.Mistake{Line: line, Text: fmt.Sprintf(text, a...), Warning: true})
	}
	for _, c := range s.Words {
		if why := doubt(s, c.Text); why != "" {
			say(c.Line, "%s %s %s", s.In.Mark, c.Text, why)
		}
	}
	for _, u := range s.Plugs {
		if u.Effect && u.Builtin {
			for _, why := range optionsDoubted(u.Name, u.Opts) {
				say(u.Line, "%s: %s", u.Part, why)
			}
		}
	}
	for _, b := range s.Buses {
		for _, why := range optionsDoubted(b.FX, b.Opts) {
			say(b.Line, "bus %s: %s", b.Name, why)
		}
	}
	for _, name := range s.HeardParts() {
		in := []string{""}
		if len(s.Song.Sections) > 0 {
			in = nil
			for _, sec := range s.Song.Sections {
				if sec.All || slices.Contains(sec.Parts, name) {
					in = append(in, sec.Name)
				}
			}
		}
		if line, why := s.Score.Undrummed(name, in); why != "" {
			say(line, "%s: %s", name, why)
		}
	}
	var told []lang.Mistake // what the language says of these lines itself
	if c, ok := lang.As[lang.Checker](l); ok && l.Describe().Kind == lang.Notes {
		told = append(c.Mistakes(code), c.Aimless(code)...)
	}
	for _, m := range slips(l, s, code) {
		if !slices.ContainsFunc(told, func(o lang.Mistake) bool { return o.Line == m.Line }) &&
			!slices.ContainsFunc(out, func(o lang.Mistake) bool { return o.Line == m.Line && o.Text == m.Text }) {
			out = append(out, m)
		}
	}
	slices.SortStableFunc(out, func(a, b lang.Mistake) int { return a.Line - b.Line })
	return out
}

var (
	numbered = regexp.MustCompile(`^[-+]?\.?[0-9]`)
	keyNote  = regexp.MustCompile(`^[A-G][#bs♯♭]?$`)
)

// doubt is what is said after a comment that says nothing, where it was
// meant to; "" for one that is only words.
func doubt(s *songmodel.Set, text string) string {
	f := strings.Fields(text)
	switch {
	case len(f) == 3 && f[1] == "pan" && numbered.MatchString(f[2]) && s.Hears(f[0]):
		return "is not read: a " + s.In.Part + " is panned by an effect, " + s.In.Mark + " " + f[0] + " through pan pan 0.5 (-1 is left, 1 is right)"
	case len(f) == 2 && f[0] == "time" && strings.Contains(f[1], "/"):
		return "is not read: a time signature is two numbers, as in " + s.In.Mark + " time 3/4"
	case len(f) >= 3 && f[0] == "key" && keyNote.MatchString(f[1]):
		named, scales := strings.ToLower(strings.Join(f[2:], " ")), music.ScaleNames()
		if meant := near.To(named, scales); meant != "" && meant != named {
			return "names no scale (did you mean " + meant + "?); it is only words to a person, as no line says a set's key"
		}
	}
	return ""
}

// optionsDoubted say each option given to an effect that it does not take:
// it is passed over, and the effect sounds as it would without it.
func optionsDoubted(effect string, given map[string]float64) []string {
	takes, known := modules.Options(effect)
	if !known {
		return nil
	}
	var out []string
	for _, o := range slices.Sorted(maps.Keys(given)) {
		if slices.Contains(takes, o) {
			continue
		}
		why := effect + " has no option " + o
		if meant := near.To(o, takes); meant != "" {
			why += " (did you mean " + meant + "?)"
		} else {
			why += " (it takes " + strings.Join(takes, ", ") + ")"
		}
		out = append(out, why+", so it does nothing")
	}
	return out
}
