package langtest

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// broken is rounds with a fault put in.
type broken struct {
	*rounds.Player
	until func(p *rounds.Player, to float64, most int) (lang.Given, error)
	run   func(p *rounds.Player, r lang.Run) ([]lang.Mistake, error)
	came  func(p *rounds.Player, c lang.Came) error
	stop  func(p *rounds.Player, at float64, part string) error
}

func (b *broken) Until(to float64, most int) (lang.Given, error) {
	if b.until != nil {
		return b.until(b.Player, to, most)
	}
	return b.Player.Until(to, most)
}

func (b *broken) Run(r lang.Run) ([]lang.Mistake, error) {
	if b.run != nil {
		return b.run(b.Player, r)
	}
	return b.Player.Run(r)
}

func (b *broken) Came(c lang.Came) error {
	if b.came != nil {
		return b.came(b.Player, c)
	}
	return b.Player.Came(c)
}

func (b *broken) Stop(at float64, part string) error {
	if b.stop != nil {
		return b.stop(b.Player, at, part)
	}
	return b.Player.Stop(at, part)
}

// CheckNotes finds each fault a language of notes is likely to have. A
// check that nothing fails holds nothing.
func TestCheckNotesFindsWhatIsWrong(t *testing.T) {
	opened := 0
	for name, c := range map[string]struct {
		make func() *broken
		want string // in a fault it finds
	}{
		"nothing wrong": {func() *broken { return &broken{} }, ""},
		"times counted from the last question": {func() *broken {
			given := 0.0
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				g, err := p.Until(to, most)
				for i := range g.Events { // near enough to look right
					g.Events[i].At = max(given, given+(g.Events[i].At-given)*(1+1e-15))
				}
				given = max(given, g.UpTo)
				return g, err
			}}
		}, "is not the same"},
		"a note on the edge of two questions given with the first": {func() *broken {
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				g, err := p.Until(math.Nextafter(to, math.Inf(1)), most)
				g.UpTo = min(g.UpTo, to)
				return g, err
			}}
		}, "and an event at"},
		"a note on the edge of two questions lost": {func() *broken {
			from := 0.0
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				g, err := p.Until(to, most)
				if len(g.Events) > 0 && g.Events[0].At == from && from > 0 {
					g.Events = g.Events[1:]
				}
				from = to
				return g, err
			}}
		}, "in pieces that end at each event"},
		"asked again, it gives the last notes again": {func() *broken {
			var last lang.Given
			at := -1.0
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				if to == at {
					return last, nil
				}
				g, err := p.Until(to, most)
				if g.UpTo >= to {
					last, at = g, to
				}
				return g, err
			}}
		}, "each asked twice"},
		"other notes each time it is opened": {func() *broken {
			opened++
			by := float64(opened % 5)
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				g, err := p.Until(to, most)
				for i := range g.Events {
					if g.Events[i].Kind == lang.EventNote {
						g.Events[i].Pitch += by
					}
				}
				return g, err
			}}
		}, "opened for the"},
		"more than was asked for": {func() *broken {
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) { return p.Until(to, 0) }}
		}, "events at most, it gave"},
		"a note after its effect's end": {func() *broken {
			over := map[int64]bool{}
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				g, err := p.Until(to, most)
				for i, e := range g.Events {
					if e.Kind == lang.EventEffectEnd {
						over[e.ID] = true
					}
					if e.Kind == lang.EventNote && e.Into == 0 && len(over) > 0 {
						for id := range over {
							g.Events[i].Into = id
						}
					}
				}
				return g, err
			}}
		}, "it plays into an effect that has ended"},
		"what is over the bound dropped": {func() *broken {
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				g, err := p.Until(to, 0)
				if most > 0 && len(g.Events) > most {
					g.Events = g.Events[:most]
				}
				return g, err
			}}
		}, "one event at a time"},
		"never any further": {func() *broken {
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				if to > 1 {
					return lang.Given{UpTo: 0}, nil
				}
				return p.Until(to, most)
			}}
		}, "gives nothing and gets no further"},
		"what comes in happens at once, whatever its time": {func() *broken {
			asked := 0.0
			return &broken{
				until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
					asked = max(asked, to)
					return p.Until(to, most)
				},
				came: func(p *rounds.Player, c lang.Came) error { c.At = asked; return p.Came(c) },
			}
		}, "in a thousand pieces"},
		"what comes late left out": {func() *broken {
			asked := 0.0
			return &broken{
				until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
					asked = max(asked, to)
					return p.Until(to, most)
				},
				came: func(p *rounds.Player, c lang.Came) error {
					if c.At < asked {
						return nil
					}
					return p.Came(c)
				},
			}
		}, "told late"},
		"silent before a set is run": {func() *broken {
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				if g, err := p.Until(to, most); err == nil {
					return g, nil
				}
				return lang.Given{UpTo: to}, nil
			}}
		}, "asked before a set is run"},
		"a stop that does not stop": {func() *broken {
			return &broken{stop: func(*rounds.Player, float64, string) error { return nil }}
		}, "was stopped at"},
		"a stop that stops what was before it": {func() *broken {
			return &broken{stop: func(p *rounds.Player, at float64, part string) error { return p.Stop(at/2, part) }}
		}, "before the stop"},
		"afresh is not": {func() *broken {
			return &broken{run: func(p *rounds.Player, r lang.Run) ([]lang.Mistake, error) { r.Afresh = false; return p.Run(r) }}
		}, "run afresh"},
		"a set with a mistake stops the music": {func() *broken {
			return &broken{run: func(p *rounds.Player, r lang.Run) ([]lang.Mistake, error) {
				m, err := p.Run(r)
				if len(m) > 0 && !m[0].Warning {
					p.Stop(r.At, "")
				}
				return m, err
			}}
		}, "a set with a mistake"},
		"a note of a part there is not": {func() *broken {
			return &broken{until: func(p *rounds.Player, to float64, most int) (lang.Given, error) {
				g, err := p.Until(to, most)
				for i := range g.Events {
					g.Events[i].Part += "?"
				}
				return g, err
			}}
		}, "a part the set does not have"},
		"no answer": {func() *broken {
			return &broken{until: func(*rounds.Player, float64, int) (lang.Given, error) {
				return lang.Given{}, errors.New("no answer in 10s")
			}}
		}, "no answer in 10s"},
	} {
		var faults []string
		for _, s := range Rounds[1 : len(Rounds)-1] {
			n := noteCheck{song: s, open: func() (lang.Reader, error) {
				b := c.make()
				b.Player = rounds.New()
				return b, nil
			}}
			faults = append(faults, n.faults()...)
		}
		all := strings.Join(faults, "\n")
		switch {
		case c.want == "" && all != "":
			t.Errorf("%s: %s", name, all)
		case c.want != "" && !strings.Contains(all, c.want):
			t.Errorf("%s: looked for %q in %d faults:\n%s", name, c.want, len(faults), all)
		}
	}
	// and what is no language of notes at all
	n := noteCheck{song: Rounds[0], open: func() (lang.Reader, error) { return Taps, nil }}
	if f := n.faults(); len(f) != 1 || !strings.Contains(f[0], "it is no lang.NotePlayer") {
		t.Errorf("a language of no notes ahead: %q", f)
	}
}
