package glicolrun

import (
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/glicoljs"
	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/runner"
)

// Runner is Glicol as the sequencer runs it (runner.Runner).
var Runner runner.Runner = glicolRunner{}

type glicolRunner struct{}

func (glicolRunner) Reader() lang.Reader          { return glicol.Lang }
func (glicolRunner) OwnSound() string             { return glicol.OwnSound }
func (glicolRunner) DefaultVersion() string       { return glicol.DefaultVersion }
func (glicolRunner) VersionOf(code string) string { return glicol.Version(code) }

func (glicolRunner) Start(o lang.Options, bpm float64, engines int) (runner.Player, error) {
	p, err := Start(o, bpm, engines)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (glicolRunner) StartTrial(o lang.Options, bpm float64) (runner.Trial, error) {
	t, err := StartTrial(o, bpm)
	if err != nil {
		return nil, err
	}
	return t, nil
}

func (glicolRunner) Refused(err error) bool {
	_, _, _, ok := Refused(err)
	return ok
}

func (glicolRunner) Explain(code string, err error) (int, string, bool) { return Explain(code, err) }

// prepared is a set as Glicol plays it in a section (runner.Prepared).
type prepared struct{ s *glicol.Scored }

// scoredOf is Glicol's own of a prepared set; nil for none.
func scoredOf(p runner.Prepared) *glicol.Scored {
	if q, ok := p.(prepared); ok {
		return q.s
	}
	return nil
}

func (p prepared) Code() string    { return p.s.Code }
func (p prepared) Section() string { return p.s.Section }
func (p prepared) At() float64     { return p.s.At }
func (p prepared) Key() int        { return p.s.Key }

func (p prepared) Fresh(was runner.Prepared) bool { return p.s.Fresh(scoredOf(was)) }

func (p prepared) Begun(beat float64) runner.Prepared { return prepared{p.s.Begun(beat)} }

func (p prepared) Steps(bpm float64) map[string]lang.Steps { return p.s.Steps(bpm) }

func (glicolRunner) Prepare(a runner.Asked, try func(code string) error, say func(text string, warn bool)) (runner.Prepared, string, []string) {
	ready := glicol.Prepare(glicol.Asked{Set: a.Set, Code: a.Code, Section: a.Section, Key: a.Key, BPM: a.BPM, At: a.At, NextBar: a.NextBar, Before: scoredOf(a.Before), Buses: a.Buses}, try, say)
	return prepared{ready.Scored}, ready.Played, ready.Voices
}

func (glicolRunner) Rescore(set, section string, key int, bpm, at float64, was runner.Prepared, nextBar float64) runner.Prepared {
	s := glicol.ScoreFor(set, section, bpm, at, scoredOf(was), nextBar)
	s.Key = key
	return prepared{s}
}

func (glicolRunner) Variant(set string, p runner.Prepared, key int, bpm float64, voices []string, buses int) string {
	return glicol.Variant(set, scoredOf(p), key, bpm, voices, buses)
}

func (glicolRunner) WithOld(code, old string, oldBPM float64) string {
	return glicol.WithOld(code, old, oldBPM)
}

func (glicolRunner) OldNames(heard []string) map[string]string { return glicol.OldNames(heard) }

func (glicolRunner) OldPart(part string) (string, bool) {
	return strings.CutPrefix(part, glicol.OldPrefix)
}

func (glicolRunner) Split(code string, engines int, home map[string]int) ([]string, map[string]int) {
	return glicol.Split(code, engines, home)
}

func (glicolRunner) Samples(code string) []runner.SampleUse {
	var out []runner.SampleUse
	for _, u := range glicol.Samples(code) {
		out = append(out, runner.SampleUse{Name: u.Name, Line: u.Line})
	}
	return out
}

func (glicolRunner) RenameSamples(code string, names map[string]string) string {
	return glicol.RenameSamples(code, names)
}

func (glicolRunner) Sings(code, part string) []string { return glicol.Sings(code, part) }
func (glicolRunner) Pitches(code, part string) []int  { return glicol.Pitches(code, part) }

// AsPrepared is a set as Glicol scored it, as the sequencer keeps one.
func AsPrepared(s *glicol.Scored) runner.Prepared { return prepared{s} }

func (glicolRunner) Expand(code string, samples []string) (string, []runner.Said, runner.Places, []runner.Want) {
	if !glicoljs.Has(code) {
		return code, nil, nil, nil
	}
	res := glicoljs.Run(code, samples)
	var said []runner.Said
	for _, n := range res.Notes {
		said = append(said, runner.Said{Line: n.Line, Warn: n.Warn, Text: n.Text})
	}
	var wants []runner.Want
	for _, w := range res.Wants {
		wants = append(wants, runner.Want{Name: w.Name, URL: w.URL, Line: w.Line})
	}
	if res.Map == nil {
		return res.Code, said, nil, wants
	}
	return res.Code, said, res.Map, wants
}
