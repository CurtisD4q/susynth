package score

import (
	"fmt"
	"strconv"
	"strings"
)

// Undrummed says why the part called name, a drum by the drummer's lines, is not
// heard once in the sections it plays in ("" for a set with none), and the line
// of the drummer that has it so: he plays it in place of its own notes, and has
// no hit for it. "" where it is heard, or is no drum of his.
func (s Score) Undrummed(name string, sections []string) (line int, why string) {
	var by *Rule
	role := ""
	for _, sec := range sections {
		d := s.last(KindDrummer, "", sec)
		if d == nil {
			return 0, ""
		}
		r, _ := d.Drum(name)
		if r == "" {
			return 0, ""
		}
		p, err := s.Play(name, Part{Beats: s.bar(), Notes: []Note{{Pitch: 60}}}, sec, 120)
		if err != nil || len(p.Notes) > 0 {
			return 0, ""
		}
		if by == nil {
			by, role = d, r
		}
	}
	if by == nil {
		return 0, ""
	}
	least := 10
	for _, c := range styles[by.How].in(s).more[role] {
		if c >= '1' && c <= '9' {
			least = min(least, int(c-'0'))
		}
	}
	what := map[string]string{"open": "an open hat", "perc": "percussion"}[role]
	if what == "" {
		what = "a " + role
	}
	why = "the drummer gives it no hit, so it is not heard: he plays it in place of its own notes, and " + by.How
	switch busy := float64(least) / 10; {
	case least == 10:
		why += " has no " + strings.TrimPrefix(strings.TrimPrefix(what, "an "), "a ")
	case by.Busy < busy:
		why += fmt.Sprintf(" has %s from busy %s", what, strconv.FormatFloat(busy, 'f', -1, 64))
	default:
		why += fmt.Sprintf(" has %s so seldom at busy %s that it does not come: a busier drummer has more", what, strconv.FormatFloat(by.Busy, 'f', -1, 64))
	}
	return by.Line, why
}
