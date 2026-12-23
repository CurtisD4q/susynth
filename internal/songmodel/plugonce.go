package songmodel

import "strings"

// A set has one of each plug-in: two lines that name the same one would
// share it, and so be wrong both ways (an instrument two parts play was
// heard twice over, each part hearing both parts' notes; an effect two
// parts go through made two blocks for each one, at twice its speed). So
// the first line that names a plug-in, on a part heard or on a bus, has
// it, and a later line that names it again is left out, and said to be.

// Repeat is a line that names a plug-in an earlier line has.
type Repeat struct {
	Line   int
	Plugin string
	First  int    // the line that has it
	Owner  string // what has it: "bass plays it", "bus hall goes through it"
	Part   string // the part the later line is on ("" for a bus)
	Bus    string // the bus the later line makes ("" for a part)
	Effect bool   // the later line puts sound through it
}

// RepeatKey is a line and the part or bus it is read for: a line that
// names several parts (// c1 c2 plays Kars) is read once for each.
type RepeatKey struct {
	Line int
	Name string
}

// Repeats are the lines that name a plug-in an earlier line has, by line
// and by the part or bus the line is read for.
func (s *Set) Repeats() map[RepeatKey]Repeat {
	heard := map[string]bool{}
	for _, n := range s.HeardParts() {
		heard[n] = true
	}
	type claim struct {
		line         int
		plugin       string
		owner, chain string
		bus          string
		effect       bool
	}
	var claims []claim
	for _, u := range s.Plugs {
		if u.Builtin || u.SFZ || u.Name == "" || !heard[u.Part] {
			continue
		}
		owner := u.Part + " plays it"
		if u.Effect {
			owner = u.Part + " goes through it"
		}
		claims = append(claims, claim{u.Line, u.Name, owner, u.Part, "", u.Effect})
	}
	for _, b := range s.Buses {
		if b.Plugin == "" || heard[b.Name] || b.Bad != "" {
			continue
		}
		claims = append(claims, claim{b.Line, b.Plugin, "bus " + b.Name + " goes through it", "", b.Name, true})
	}
	// in the order of their lines
	for i := 1; i < len(claims); i++ {
		for j := i; j > 0 && claims[j].line < claims[j-1].line; j-- {
			claims[j], claims[j-1] = claims[j-1], claims[j]
		}
	}
	first := map[string]claim{}
	out := map[RepeatKey]Repeat{}
	for _, c := range claims {
		k := strings.ToLower(strings.TrimSpace(c.plugin))
		if f, had := first[k]; had {
			out[RepeatKey{c.line, c.chain + c.bus}] = Repeat{Line: c.line, Plugin: c.plugin, First: f.line, Owner: f.owner, Part: c.chain, Bus: c.bus, Effect: c.effect}
			continue
		}
		first[k] = c
	}
	return out
}
