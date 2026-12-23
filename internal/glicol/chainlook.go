package glicol

import (
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A chain's look is everything the set says of one chain, gathered for a
// panel to show and change: what plays it, its gain, its effects in order,
// what it sends, what it ducks under, and how its notes are played. Each
// thing is a line of the set, and a change to it is a change to that line.

// ChainLook is what a set says of one chain.
type ChainLook struct {
	Name string
	// Own is the chain as Glicol's own words have it (its first line,
	// after its name).
	Own   string
	Plays *PlugUse // the instrument that plays its notes; nil: Glicol's own sound
	Gain  *Gain
	FX    []PlugUse // its effects, in order
	Buses []string  // the set's buses, in order
	Sends map[string]Send
	Duck  *Duck
	// how its notes are played: each the rule about it everywhere
	Arp, Strum, Follow, Slide *score.Rule
	// Shared are the lines above that are about other chains too, and so
	// are changed where they are written, not for this chain alone.
	Shared map[int]bool
}

// Look is what the set says of the chain called name.
func (s *Set) Look(name string) ChainLook {
	l := ChainLook{Name: name, Sends: map[string]Send{}, Shared: map[int]bool{}}
	if c, ok := s.Chain(name); ok {
		_, l.Own, _ = strings.Cut(stripComment(s.Lines[c.First-1]), ":")
		l.Own = strings.TrimSpace(l.Own)
	}
	perLine := map[int]int{}
	for _, u := range s.Plugs {
		perLine[u.Line]++
	}
	for i, u := range s.Plugs {
		if u.Part != name {
			continue
		}
		if perLine[u.Line] > 1 {
			l.Shared[u.Line] = true
		}
		if u.Effect {
			l.FX = append(l.FX, u)
		} else {
			l.Plays = &s.Plugs[i]
		}
	}
	for _, g := range s.Gains() {
		if g.Part == name {
			l.Gain = &g
		}
	}
	for _, b := range s.Buses {
		l.Buses = append(l.Buses, b.Name)
	}
	for _, sd := range s.Sends {
		if sd.Part == name {
			l.Sends[sd.Bus] = sd
		}
	}
	for i, d := range s.Ducks {
		if d.Part == name {
			l.Duck = &s.Ducks[i]
		}
	}
	for i := range s.Score.Rules {
		r := &s.Score.Rules[i]
		if r.Err != "" || len(r.Sections) > 0 || !slices.Contains(r.Names, name) {
			continue
		}
		var to **score.Rule
		switch r.Kind {
		case score.KindArp:
			to = &l.Arp
		case score.KindStrum:
			to = &l.Strum
		case score.KindFollow:
			to = &l.Follow
		case score.KindSlide:
			if len(r.Notes) > 0 || r.ToBar > 0 {
				continue // some of its notes: Alt+G's
			}
			to = &l.Slide
		default:
			continue
		}
		*to = r
		if len(r.Names) > 1 {
			l.Shared[r.Line] = true
		}
	}
	return l
}

// PutLine writes a line about a chain: text, a comment without its //, in
// place of line have (0: there is none, and it goes above the chain). With
// text empty the line is taken out.
func (r *Rewrite) PutLine(have int, chain, text string) {
	switch {
	case text == "" && have > 0:
		r.Delete(have)
	case text == "":
	case have > 0:
		r.SetLine(have, "// "+text)
	default:
		r.AboveChain(chain, "// "+text)
	}
}

// BypassFX has the effect on line go by (its line gains off), or back.
func (r *Rewrite) BypassFX(u PlugUse) {
	text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(r.Now(u.Line)), "//"))
	if u.Off {
		text = strings.TrimSpace(strings.TrimSuffix(text, "off"))
	} else {
		text += " off"
	}
	r.SetLine(u.Line, "// "+text)
}

// SwapLines has two lines change places: an effect goes before another.
func (r *Rewrite) SwapLines(a, b int) {
	if !r.HasLine(a) || !r.HasLine(b) {
		return
	}
	ta, tb := r.Now(a), r.Now(b)
	r.SetLine(a, tb)
	r.SetLine(b, ta)
}
