package plan

import (
	"regexp"
	"slices"
	"strings"
)

// A drum in a plan is a word (kick, open hat, 808 kick), and what plays it is
// found where the plan is made: a sample of the person's own by that name, or
// else the drum the set's language has of its own for the word
// (lang.PlanDrummer). Nothing else plays in its place.

// DrumUse is a drum word that a part's sound is, and where it is said.
type DrumUse struct {
	Word, Part string
	Line       int
}

// DrumsUsed are the drum words a plan's parts sound by, in the order of their
// lines: a part's own, and those a section gives it.
func (p *Plan) DrumsUsed() []DrumUse {
	var out []DrumUse
	add := func(part string, e entry) {
		if s, _ := readSound(e.text); s.Source == "drum" {
			out = append(out, DrumUse{s.Name, part, e.line})
		}
	}
	for _, o := range p.Parts {
		add(o.Name, o.said["sound"])
	}
	for _, s := range p.Sections {
		for part, said := range s.Change {
			add(part, said["sound"])
		}
	}
	slices.SortFunc(out, func(a, b DrumUse) int { return a.Line - b.Line })
	return slices.CompactFunc(out, func(a, b DrumUse) bool { return a == b })
}

// SampleNames are the names a sample can have to be the one that a drum word
// means: the word itself, as a file or a bank is named.
func SampleNames(word string) []string {
	one := strings.ReplaceAll(word, " ", "")
	if one == word {
		return []string{word}
	}
	return []string{strings.ReplaceAll(word, " ", "_"), one}
}

// WithSample is a plan's text with the drum word of use made the sample called
// name on its line, and every other character as it is.
func WithSample(text string, use DrumUse, name string) string {
	lines := strings.Split(text, "\n")
	if use.Line < 1 || use.Line > len(lines) {
		return text
	}
	l := lines[use.Line-1]
	from, to := strings.IndexByte(l, ':')+1, len(strings.TrimSpace(l))+strings.Index(l, strings.TrimSpace(l))
	for _, mark := range []*regexp.Regexp{rolledMark, guessMark} {
		if m := mark.FindStringIndex(l[:to]); m != nil {
			to = m[0]
			break
		}
	}
	quoted := false
	for at, i := from, from; i <= to; i++ {
		switch {
		case i < to && l[i] == '"':
			quoted = !quoted
		case i == to || l[i] == ',' && !quoted:
			if item := strings.TrimSpace(l[at:i]); strings.EqualFold(item, use.Word) {
				at += strings.Index(l[at:i], item)
				lines[use.Line-1] = l[:at] + "sample " + name + l[at+len(item):]
				return strings.Join(lines, "\n")
			}
			at = i + 1
		}
	}
	return text
}
