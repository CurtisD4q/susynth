package glicol

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The arrangement is the song's sections as a grid: a column a section,
// a row a chain. These write a change to it into the set's section lines.

// MaxSectionBars is the most bars the arrangement gives a section.
const MaxSectionBars = 999

// text is the section's line as it is written.
func (sec Section) text() string {
	chains := "all"
	if !sec.All {
		chains = strings.Join(sec.Chains, " ")
	}
	bars := " bars: "
	if sec.Bars == 1 {
		bars = " bar: "
	}
	return "// section " + sec.Name + " " + strconv.Itoa(sec.Bars) + bars + chains
}

// Plays reports whether the chain called name plays in the section.
func (sec Section) Plays(name string) bool {
	return sec.All || slices.Contains(sec.Chains, name)
}

// after puts lines under line n of the set.
func (r *Rewrite) after(n int, lines ...string) {
	if n < len(r.set.Lines) {
		r.Above(n+1, lines...)
		return
	}
	r.Append(false, strings.Join(lines, "\n"))
}

func (s *Set) section(i int) (Section, error) {
	if i < 0 || i >= len(s.Song.Sections) {
		return Section{}, fmt.Errorf("the song has no such section")
	}
	return s.Song.Sections[i], nil
}

// ToggleInSection has the chain called name play in section i if it did
// not, and not if it did. A section left with every heard chain says all;
// the last chain of a section stays.
func (s *Set) ToggleInSection(i int, name string) (*Rewrite, error) {
	sec, err := s.section(i)
	if err != nil {
		return nil, err
	}
	if !s.Hears(name) {
		return nil, fmt.Errorf("%s", chainMissing(name))
	}
	var chains []string
	for _, c := range s.Heard { // in the order of the code
		if sec.Plays(c) != (c == name) {
			chains = append(chains, c)
		}
	}
	if len(chains) == 0 {
		return nil, fmt.Errorf("%s is the last chain of %s: a section plays something (x takes the section out)", name, sec.Name)
	}
	sec.All, sec.Chains = len(chains) == len(s.Heard), chains
	r := s.Rewrite()
	r.SetLine(sec.Line, sec.text())
	return r, nil
}

// SetSectionBars makes section i so many bars long.
func (s *Set) SetSectionBars(i, bars int) (*Rewrite, error) {
	sec, err := s.section(i)
	if err != nil {
		return nil, err
	}
	if bars < 1 || bars > MaxSectionBars {
		return nil, fmt.Errorf("a section is from 1 to %d bars", MaxSectionBars)
	}
	sec.Bars = bars
	r := s.Rewrite()
	r.SetLine(sec.Line, sec.text())
	return r, nil
}

// SetSectionTempo gives section i a tempo of its own, in a line under its
// own; 0 takes the line out, and the section plays at the set's tempo.
func (s *Set) SetSectionTempo(i int, bpm float64) (*Rewrite, error) {
	sec, err := s.section(i)
	if err != nil {
		return nil, err
	}
	if bpm != 0 && (bpm < MinSecTempo || bpm > MaxSecTempo) {
		return nil, fmt.Errorf("a section's tempo is from %d to %d bpm", MinSecTempo, MaxSecTempo)
	}
	r := s.Rewrite()
	line := "// " + sec.Name + " tempo " + strconv.FormatFloat(bpm, 'f', -1, 64)
	switch {
	case bpm == 0 && sec.TempoLine > 0:
		r.Delete(sec.TempoLine)
	case bpm == 0:
	case sec.TempoLine > 0:
		r.SetLine(sec.TempoLine, line)
	default:
		r.after(sec.Line, line)
	}
	return r, nil
}

// SetSectionLevel turns section i's chains up or down by so many dB, in a
// line under its own; 0 takes the line out.
func (s *Set) SetSectionLevel(i int, db float64) (*Rewrite, error) {
	sec, err := s.section(i)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(db) || db < MinSecLevel || db > MaxSecLevel {
		return nil, fmt.Errorf("a section's level is from %g to +%g dB", MinSecLevel, MaxSecLevel)
	}
	r := s.Rewrite()
	line := fmt.Sprintf("// %s level %+g dB", sec.Name, math.Round(db*10)/10)
	switch {
	case db == 0 && sec.LevelLine > 0:
		r.Delete(sec.LevelLine)
	case db == 0:
	case sec.LevelLine > 0:
		r.SetLine(sec.LevelLine, line)
	default:
		at := sec.Line
		for at+1 == sec.TempoLine || at+1 == sec.KeyLine {
			at++ // under what is said of it already
		}
		r.after(at, line)
	}
	return r, nil
}

// SetSectionKey moves section i's notes by so many semitones, in a line
// under its own; 0 takes the line out.
func (s *Set) SetSectionKey(i, key int) (*Rewrite, error) {
	sec, err := s.section(i)
	if err != nil {
		return nil, err
	}
	if key < -MaxKey || key > MaxKey {
		return nil, fmt.Errorf("a section's key is from -%d to +%d semitones", MaxKey, MaxKey)
	}
	if _, why := s.keyed(key); why != "" {
		return nil, fmt.Errorf("%s", why)
	}
	r := s.Rewrite()
	line := "// " + sec.Name + " key " + signed(key)
	switch {
	case key == 0 && sec.KeyLine > 0:
		r.Delete(sec.KeyLine)
	case key == 0:
	case sec.KeyLine > 0:
		r.SetLine(sec.KeyLine, line)
	default:
		at := sec.Line
		if sec.TempoLine == sec.Line+1 {
			at = sec.TempoLine // under the tempo, when that is under the section
		}
		r.after(at, line)
	}
	return r, nil
}

func signed(n int) string {
	if n > 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

var sectionName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// GoodSectionName reports whether name can be a section's.
func GoodSectionName(name string) bool {
	return sectionName.MatchString(name) && name != "all" && len(name) <= 24
}

// freeSection is a name no section has: base, or base with a number.
func (s *Set) freeSection(base string) string {
	base = strings.TrimRight(base, "0123456789")
	if base == "" {
		base = "part"
	}
	for i := 2; ; i++ {
		if n := base + strconv.Itoa(i); s.Song.Index(n) < 0 {
			return n
		}
	}
}

// AddSection adds a section after section i, with that section's chains
// and bars (its tempo and key are its own, and are not copied), and gives
// its name. A set with no sections is given its first, of every chain,
// under the comments the set begins with.
func (s *Set) AddSection(i int) (*Rewrite, string, error) {
	r := s.Rewrite()
	if len(s.Song.Sections) == 0 {
		if len(s.Heard) == 0 {
			return nil, "", fmt.Errorf("the set has no chain to hear yet: a section plays chains")
		}
		at := 1
		for at <= len(s.Lines) && strings.HasPrefix(strings.TrimSpace(s.Lines[at-1]), "//") {
			at++
		}
		sec := Section{Name: "intro", Bars: 8, All: true}
		if at > len(s.Lines) {
			r.Append(false, sec.text())
		} else if at == 1 {
			r.Above(1, sec.text(), "")
		} else {
			r.Above(at, sec.text())
		}
		return r, sec.Name, nil
	}
	sec, err := s.section(i)
	if err != nil {
		return nil, "", err
	}
	under := max(sec.Line, sec.TempoLine, sec.KeyLine, sec.LevelLine)
	if under > sec.Line+3 {
		under = sec.Line // its tempo, key or level is written elsewhere: the new one goes under the section
	}
	sec.Name = s.freeSection(sec.Name)
	r.after(under, sec.text())
	return r, sec.Name, nil
}

// DeleteSection takes section i out, with what is said of it.
func (s *Set) DeleteSection(i int) (*Rewrite, error) {
	sec, err := s.section(i)
	if err != nil {
		return nil, err
	}
	r := s.Rewrite()
	for _, n := range []int{sec.Line, sec.TempoLine, sec.KeyLine, sec.LevelLine} {
		if n > 0 {
			r.Delete(n)
		}
	}
	return r, nil
}

// MoveSection has section i play one place earlier (by -1) or later (by
// 1): the two sections' lines change places, and what is said of each
// stays where it is, about the section it names.
func (s *Set) MoveSection(i, by int) (*Rewrite, error) {
	a, err := s.section(i)
	if err != nil {
		return nil, err
	}
	b, err := s.section(i + by)
	if err != nil || (by != 1 && by != -1) {
		return nil, fmt.Errorf("%s is at the end already", a.Name)
	}
	r := s.Rewrite()
	r.SetLine(a.Line, b.text())
	r.SetLine(b.Line, a.text())
	return r, nil
}

// RenameSection calls section i name, in its line and in what is said of it.
func (s *Set) RenameSection(i int, name string) (*Rewrite, error) {
	sec, err := s.section(i)
	if err != nil {
		return nil, err
	}
	switch {
	case !GoodSectionName(name):
		return nil, fmt.Errorf("a section's name is small letters, digits and _, beginning with a letter (verse2)")
	case s.Song.Index(name) >= 0 && s.Song.Index(name) != i:
		return nil, fmt.Errorf("the song has a section called %s already", name)
	}
	r := s.Rewrite()
	old := sec.Name
	sec.Name = name
	r.SetLine(sec.Line, sec.text())
	for _, n := range []int{sec.TempoLine, sec.KeyLine, sec.LevelLine} {
		if n > 0 {
			line := s.Lines[n-1]
			if j := strings.Index(line, old); j >= 0 {
				r.SetLine(n, line[:j]+name+line[j+len(old):])
			}
		}
	}
	return r, nil
}

// SetSongRepeat has the song go round again after its last section, or not.
func (s *Set) SetSongRepeat(on bool) (*Rewrite, error) {
	if len(s.Song.Sections) == 0 {
		return nil, fmt.Errorf("the set has no sections")
	}
	r := s.Rewrite()
	said := s.Said(KindSongRepeat)
	switch {
	case on && len(said) == 0:
		last := s.Song.Sections[len(s.Song.Sections)-1]
		r.after(max(last.Line, last.TempoLine, last.KeyLine, last.LevelLine), "// song repeat")
	case !on:
		for _, c := range said {
			r.Delete(c.Line)
		}
	}
	return r, nil
}
