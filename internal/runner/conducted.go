package runner

import (
	"context"
	"math/rand/v2"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// A language that is not compiled into the program is run by what it
// answers in plain data: its reader, its lang.Conductor (the road from
// the code a person wrote to the code an engine plays) and its
// lang.Expander (what is run before the code is read). Conducted makes a
// Runner of them.

// Conduct is what Conducted is given.
type Conduct struct {
	Reader    lang.Reader
	Conductor lang.Conductor
	// Expander gives what runs the code's own programs, when a set has
	// any (nil, or an error: such a set is played as it is written, and
	// the reason said).
	Expander func() (lang.Expander, error)
	Engine   lang.Engine
	// Refused is what an engine said against code: the line and column
	// it is at (from 1; 0: nowhere known) and what it said. ok is false
	// for an error that is no refusal of the code.
	Refused func(err error) (line, col int, text string, ok bool)
	// Seed is where the random numbers of a set's own programs begin
	// (nil: a new one, by chance, each time they are run).
	Seed func() int64
	// Voices is that a language which gives notes brings voices that sound
	// them: nothing of the program's stands in for one.
	Voices bool
	// Notes is that it gives its notes ahead of time, and has itself when a change
	// of the set is heard (Player.WaitForBar is nothing to it).
	Notes bool
}

// Conducted is a language as the sequencer runs it, from what it answers
// in plain data.
func Conducted(c Conduct) Runner { return conducted{c} }

type conducted struct{ c Conduct }

// readied is a set a Conductor made ready (Prepared).
type readied struct {
	c lang.Conductor
	r lang.Readied
}

// readiedOf is the plain data of a prepared set; the zero Readied for
// none, and for one another language made.
func readiedOf(p Prepared) lang.Readied {
	if q, ok := p.(readied); ok {
		return q.r
	}
	return lang.Readied{}
}

func (p readied) Code() string    { return p.r.Code }
func (p readied) Section() string { return p.r.Section }
func (p readied) At() float64     { return p.r.At }
func (p readied) Key() int        { return p.r.Key }

func (p readied) Fresh(was Prepared) bool { return p.c.Fresh(p.r, readiedOf(was)) }

func (p readied) Begun(beat float64) Prepared {
	r := p.c.Begun(p.r, beat)
	if !r.Made { // no answer: it is as it was
		return p
	}
	return readied{p.c, r}
}

func (p readied) Steps(bpm float64) map[string]lang.Steps {
	out := map[string]lang.Steps{}
	for _, s := range p.c.Steps(p.r, bpm) {
		out[s.Part] = s.Steps
	}
	return out
}

func (r conducted) Reader() lang.Reader          { return r.c.Reader }
func (r conducted) Engine() lang.Engine          { return r.c.Engine }
func (r conducted) GivesNotes() bool             { return r.c.Notes }
func (r conducted) HasVoices() bool              { return r.c.Voices }
func (r conducted) OwnSound() string             { return r.c.Conductor.OwnSound() }
func (r conducted) VersionOf(code string) string { return r.c.Conductor.VersionOf(code) }

func (r conducted) Explain(code string, err error) (int, string, bool) {
	line, col, text, ok := r.c.Refused(err)
	if !ok {
		return 0, "", false
	}
	if said := r.c.Conductor.Explain(code, line, col, text); said != "" {
		text = said
	}
	return line, text, true
}

func (r conducted) Refused(err error) bool {
	_, _, _, ok := r.c.Refused(err)
	return ok
}

func (r conducted) Failed(version, said string) string {
	if text := r.c.Conductor.Failed(version, said); text != "" {
		return text
	}
	return "the engine cannot play this: it fails on it (" + said + ")"
}

// Prepare asks the language to make the set ready, tries what it asks to
// be tried, and asks again with what the engine said, until the language
// asks for no more. A language that gives no answer, or never stops
// asking, leaves the set played as it is written.
func (r conducted) Prepare(a Asked, try func(code string) error, say func(text string, warn bool)) (Prepared, string, []string) {
	asked := lang.Asked{Set: a.Set, Code: a.Code, Section: a.Section, Key: a.Key, BPM: a.BPM, At: a.At, NextBar: a.NextBar, Before: readiedOf(a.Before), Buses: a.Buses}
	var tried []lang.Tried
	for range lang.MaxTries + 1 {
		got := r.c.Conductor.Ready(asked, tried)
		if got.Try == "" {
			if !got.Readied.Made {
				break
			}
			for _, s := range got.Said {
				say(s.Text, s.Warn)
			}
			return readied{r.c.Conductor, got.Readied}, got.Played, got.Voices
		}
		t := lang.Tried{Code: got.Try}
		if err := try(got.Try); err != nil {
			if t.Refused = err.Error(); t.Refused == "" {
				t.Refused = "refused"
			}
		}
		tried = append(tried, t)
	}
	say("the set could not be made ready, so it plays as it is written", true)
	return readied{r.c.Conductor, lang.Readied{Made: true, Code: a.Code, Section: a.Section, At: a.At}}, a.Code, nil
}

func (r conducted) Rescore(set, section string, key int, bpm, at float64, was Prepared, nextBar float64) Prepared {
	got := r.c.Conductor.Rescore(set, section, key, bpm, at, readiedOf(was), nextBar)
	if !got.Made {
		got = lang.Readied{Made: true, Code: set, Section: section, At: at}
	}
	return readied{r.c.Conductor, got}
}

func (r conducted) Variant(set string, p Prepared, key int, bpm float64, voices []string, buses int) string {
	return r.c.Conductor.Variant(set, readiedOf(p), key, bpm, voices, buses)
}

func (r conducted) WithOld(code, old string, oldBPM float64) string {
	return r.c.Conductor.WithOld(code, old, oldBPM)
}

func (r conducted) OldNames(heard []string) map[string]string {
	rename := map[string]string{}
	names := r.c.Conductor.OldNames(heard)
	for i, n := range heard {
		if i < len(names) && names[i] != "" {
			rename[n] = names[i]
		}
	}
	return rename
}

func (r conducted) OldPart(part string) (string, bool) { return r.c.Conductor.OldPart(part) }

func (r conducted) Split(code string, engines int, home map[string]int) ([]string, map[string]int) {
	var homeParts []string
	var homeIn []int
	if home != nil {
		homeParts, homeIn = []string{}, []int{}
		for name, in := range home {
			homeParts, homeIn = append(homeParts, name), append(homeIn, in)
		}
	}
	parts, names, in := r.c.Conductor.Split(code, engines, homeParts, homeIn)
	if len(parts) != max(engines, 1) { // no answer: the whole of it on the first engine
		parts = make([]string, max(engines, 1))
		parts[0] = code
		return parts, map[string]int{}
	}
	homes := map[string]int{}
	for i, name := range names {
		if i < len(in) && in[i] >= 0 && in[i] < len(parts) {
			homes[name] = in[i]
		}
	}
	return parts, homes
}

func (r conducted) Samples(code string) []SampleUse {
	var out []SampleUse
	for _, u := range r.c.Conductor.Samples(code) {
		out = append(out, SampleUse{Name: u.Name, Line: u.Line})
	}
	return out
}

func (r conducted) RenameSamples(code string, names map[string]string) string {
	if len(names) == 0 {
		return code
	}
	var from, to []string
	for f, t := range names {
		from, to = append(from, f), append(to, t)
	}
	return r.c.Conductor.RenameSamples(code, from, to)
}

func (r conducted) Sings(code, part string) []string { return r.c.Conductor.Sings(code, part) }
func (r conducted) Pitches(code, part string) []int  { return r.c.Conductor.Pitches(code, part) }

// StoppedExpander is a lang.Expander whose programs can be stopped before they are done.
type StoppedExpander interface {
	ExpandUntil(ctx context.Context, code string, samples []string, seed int64) lang.Expanded
}

// ExpandUntil is a Runner's Expand, for one that can stop a set's programs where ctx ends first: the
// code is then as it was given.
func ExpandUntil(ctx context.Context, r Runner, code string, samples []string) (string, []Said, Places, []Want) {
	if c, ok := inner(r).(conducted); ok {
		return c.expandUntil(ctx, code, samples)
	}
	return r.Expand(code, samples)
}

// HasPrograms reports whether a set may have programs of its own, which Expand runs.
func HasPrograms(r Runner, code string) bool {
	c, ok := inner(r).(conducted)
	return !ok || c.c.Conductor.Expands(code)
}

// ProgramsReady reports whether what runs a set's own programs is there to be used at once. The first time, it may have to
// be compiled. One that does not say is taken to be.
func ProgramsReady(r Runner) bool {
	c, ok := inner(r).(conducted)
	if !ok || c.c.Expander == nil {
		return true
	}
	x, err := c.c.Expander()
	if err != nil {
		return true
	}
	y, ok := x.(interface{ Ready() bool })
	return !ok || y.Ready()
}

// inner is a Runner without the engine it was given (WithEngine).
func inner(r Runner) Runner {
	for {
		w, ok := r.(withEngine)
		if !ok {
			return r
		}
		r = w.Runner
	}
}

func (r conducted) Expand(code string, samples []string) (string, []Said, Places, []Want) {
	return r.expandUntil(context.Background(), code, samples)
}

func (r conducted) expandUntil(ctx context.Context, code string, samples []string) (string, []Said, Places, []Want) {
	if !r.c.Conductor.Expands(code) {
		return code, nil, nil, nil
	}
	var x lang.Expander
	var err error
	if r.c.Expander != nil {
		x, err = r.c.Expander()
	}
	if x == nil {
		why := "this language has nothing to run it with"
		if err != nil {
			why = err.Error()
		}
		return code, []Said{{Warn: true, Text: "the set's own program is not run: " + why}}, nil, nil
	}
	seed := int64(rand.Uint64())
	if r.c.Seed != nil {
		seed = r.c.Seed()
	}
	var got lang.Expanded
	if u, ok := x.(StoppedExpander); ok {
		got = u.ExpandUntil(ctx, code, samples, seed)
	} else {
		got = x.Expand(code, samples, seed)
	}
	var said []Said
	for _, s := range got.Said {
		said = append(said, Said{Line: s.Line, Warn: s.Warn, Text: s.Text})
	}
	var wants []Want
	for _, w := range got.Wants {
		wants = append(wants, Want{Name: w.Name, URL: w.URL, Line: w.Line})
	}
	if !got.Moved.Ran() {
		return got.Code, said, nil, wants
	}
	return got.Code, said, got.Moved, wants
}
