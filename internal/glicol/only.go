package glicol

import (
	"regexp"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A section heard by itself: what a song's code is with nothing in it but
// one of its sections and the chains that play there, so it can be played
// (and remembered) without the rest.

var chainWord = regexp.MustCompile(`~?[a-z][a-z0-9_]*`)

var onlyWords = regexp.MustCompile(`^\s*//\s*(?:idea|title|artist|album)\b`)

// longer are nodes that go round in more than a bar, by themselves or with
// a number: where they are in it depends on what was played before.
var longer = regexp.MustCompile(`\b(speed|choose|arrange|meta)\b`)

// Apart reports whether each of the song's sections sounds by itself as it
// does in the song: nothing in the set moves, or goes round, over more than
// a section.
func (s *Set) Apart() bool {
	if len(s.Song.Sections) == 0 || s.Song.Repeat || len(s.LFOs) > 0 || len(s.Takes) > 0 || len(s.Fits) > 0 ||
		s.Input || s.FollowsLink || s.LinkTempo > 0 || len(s.MidiPlays) > 0 || strings.Contains(s.Code, "##") {
		return false
	}
	if slices.ContainsFunc(s.Moves, func(m Move) bool { return m.Beat > 0 || m.Over > 0 || m.Kind == "snapshot" }) {
		return false
	}
	for _, c := range s.Chains {
		for n := c.First; n <= c.Last; n++ {
			if longer.MatchString(stripComment(s.Lines[n-1])) {
				return false
			}
		}
	}
	return true
}

// Only is the set's code with section i alone: the lines of the other
// sections, and of the chains that do not play in it, are left empty, so
// every line keeps its number. Where a line that is left names a chain that
// would be gone, the chains all stay.
func (s *Set) Only(i int) string {
	code, _ := s.only(i, nil)
	return code
}

// OnlyOf is Only with none but the chains in mine, for what they add to a
// section heard before; false where they cannot be played without another.
func (s *Set) OnlyOf(i int, mine map[string]bool) (string, bool) { return s.only(i, mine) }

func (s *Set) only(i int, mine map[string]bool) (code string, alone bool) {
	keep := s.Song.Sections[i]
	drop := map[int]bool{}
	for j, x := range s.Song.Sections {
		if j != i {
			for _, l := range []int{x.Line, x.TempoLine, x.KeyLine, x.LevelLine} {
				drop[l] = true
			}
		}
	}
	for n, l := range s.Lines { // words that change no sound
		if onlyWords.MatchString(l) {
			drop[n+1] = true
		}
	}
	for _, c := range s.Words {
		drop[c.Line] = true
	}
	// what holds in other sections alone, and the patterns for them
	uses, gone := map[string]bool{}, map[string]bool{}
	for _, r := range s.Score.Rules {
		if len(r.Sections) > 0 && !slices.Contains(r.Sections, keep.Name) {
			drop[r.Line] = true
			gone[r.Use] = true
		} else {
			uses[r.Use] = true
		}
	}
	for _, r := range s.Score.Rules {
		if (r.Kind == score.KindPattern || r.Kind == score.KindAbout) && len(r.Names) == 1 && gone[r.Names[0]] && !uses[r.Names[0]] {
			drop[r.Line] = true
		}
	}
	// a line for this section and others is for this one
	narrow := map[int]string{}
	for _, r := range s.Score.Rules {
		if len(r.Sections) < 2 || drop[r.Line] {
			continue
		}
		l := s.Lines[r.Line-1]
		from, to := 0, strings.Index(l, " "+string(r.Kind)+" ")
		if r.Kind == score.KindIn {
			from, to = to, strings.Index(l, ":")
		}
		if from < 0 || to < from {
			continue
		}
		mid := chainWord.ReplaceAllStringFunc(l[from:to], func(w string) string {
			if w != keep.Name && slices.Contains(r.Sections, w) {
				return ""
			}
			return w
		})
		narrow[r.Line] = l[:from] + strings.Join(strings.Fields(mid), " ") + l[to:]
		if from > 0 {
			narrow[r.Line] = l[:from] + " " + strings.Join(strings.Fields(mid), " ") + l[to:]
		}
	}
	silent := s.Song.Silenced(i, s.Heard)
	// it names who is left, in the order they are written
	var here []string
	for _, c := range s.Heard {
		if mine != nil && !mine[c] {
			silent[c] = true
		} else if !silent[c] {
			here = append(here, c)
		}
	}
	head := s.Lines[keep.Line-1]
	head = head[:strings.Index(head, ":")+1] + " " + strings.Join(here, " ")
	alone = true
	if fewer := s.dropped(silent); len(silent) > 0 {
		for _, d := range s.Ducks { // nothing to duck under is no duck
			if silent[d.Key] {
				fewer[d.Line] = true
			}
		}
		sent := map[string]bool{} // nor is a bus that nothing left sends to
		for _, x := range s.Sends {
			sent[x.Bus] = sent[x.Bus] || !silent[x.Part]
		}
		for _, b := range s.Buses {
			if !sent[b.Name] {
				fewer[b.Line] = true
			}
		}
		for _, r := range s.Score.Rules { // nor a drummer with nothing to play
			if r.Kind == score.KindDrummer && !slices.ContainsFunc(here, func(c string) bool { role, _ := r.Drum(c); return role != "" }) {
				fewer[r.Line] = true
			}
		}
		named := false
		for n, l := range s.Lines {
			if drop[n+1] || fewer[n+1] || n+1 == keep.Line {
				continue
			}
			named = named || slices.ContainsFunc(chainWord.FindAllString(l, -1), func(w string) bool { return silent[w] })
		}
		alone = !named
		if !named {
			for l := range fewer {
				drop[l] = true
			}
		}
	}
	lines := slices.Clone(s.Lines)
	for l, text := range narrow {
		lines[l-1] = text
	}
	for l := range drop {
		if l > 0 && l <= len(lines) {
			lines[l-1] = ""
		}
	}
	if alone {
		lines[keep.Line-1] = head
	}
	return strings.Join(lines, "\n"), alone
}
