package hear

import (
	"slices"
	"strings"
)

// Memory is what is kept of a set between one hearing and the next.
type Memory struct {
	Parts    map[string]string  `json:"parts"` // each part, and everything written about it
	Levels   map[string]float64 `json:"levels"`
	Findings []string           `json:"findings"` // their keys
	Said     []string           `json:"said"`     // and what they said
}

// Since is what is different from the last hearing.
type Since struct {
	New     []string  `json:"new,omitempty"` // parts
	Gone    []string  `json:"gone,omitempty"`
	Changed []string  `json:"changed,omitempty"`
	Fixed   int       `json:"fixed"`           // findings that are no more
	Added   []Finding `json:"added,omitempty"` // findings that were not there
}

// Since compares a hearing with the one before; nil for the first.
func (r Report) Since(was *Memory, parts map[string]string) *Since {
	if was == nil {
		return nil
	}
	out := &Since{}
	for n, text := range parts {
		switch old, ok := was.Parts[n]; {
		case !ok:
			out.New = append(out.New, n)
		case old != text:
			out.Changed = append(out.Changed, n)
		}
	}
	for n := range was.Parts {
		if _, ok := parts[n]; !ok {
			out.Gone = append(out.Gone, n)
		}
	}
	slices.Sort(out.New)
	slices.Sort(out.Changed)
	slices.Sort(out.Gone)
	now := map[string]bool{}
	for _, f := range r.Findings {
		now[f.Key()] = true
		if !slices.Contains(was.Findings, f.Key()) {
			out.Added = append(out.Added, f)
		}
	}
	for _, k := range was.Findings {
		if !now[k] {
			out.Fixed++
		}
	}
	return out
}

// Keep is what to remember of a hearing.
func (r Report) Keep(parts map[string]string) Memory {
	m := Memory{Parts: parts, Levels: map[string]float64{}}
	for _, f := range r.Findings {
		m.Findings = append(m.Findings, f.Key())
		at := ""
		if f.Section != "" {
			at = " in " + strings.Join(strings.Fields(f.Section), ", ")
		}
		m.Said = append(m.Said, f.Kind+at+": "+f.What)
	}
	for _, s := range r.Sections {
		m.Levels[s.Name] = s.DB
	}
	return m
}
