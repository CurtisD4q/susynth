// Package builtinglicol is the Glicol compiled into the program, as the
// sequencer runs a language: its reader (internal/glicol), its JavaScript
// (internal/glicoljs) and the engines the program carries
// (internal/glicolvm's carried.go), asked directly. The added module is
// run without any of it (internal/chosen), so this package goes whole when
// Glicol is no longer compiled in.
package builtinglicol

import (
	"fmt"
	"strings"

	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/glicoljs"
	"github.com/CurtisD4q/susynth/internal/glicolrun"
	"github.com/CurtisD4q/susynth/internal/glicolvm"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Runner is Glicol as the sequencer runs it (runner.Runner).
var Runner runner.Runner = glicolRunner{}

// Engine is Glicol's engine, from the files the program carries.
var Engine = glicolrun.EngineFrom(glicol.Lang, func(version string) ([]byte, error) {
	gz, ok := glicolvm.Carried(version)
	if !ok {
		return nil, fmt.Errorf("there is no Glicol %s here", version)
	}
	return gz, nil
})

type glicolRunner struct{}

func (glicolRunner) Reader() lang.Reader          { return glicol.Lang }
func (glicolRunner) Engine() lang.Engine          { return Engine }
func (glicolRunner) OwnSound() string             { return glicol.OwnSound }
func (glicolRunner) VersionOf(code string) string { return glicol.Version(code) }

func (glicolRunner) Explain(code string, err error) (int, string, bool) { return Explain(code, err) }
func (glicolRunner) Failed(version, said string) string                 { return Failed(version, said) }

func (glicolRunner) Refused(err error) bool {
	_, _, _, ok := glicolrun.Refused(err)
	return ok
}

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

// Explain is a refusal of code in plain words, and the line it is at;
// ok is false for an error that is not a refusal.
func Explain(code string, err error) (line int, text string, ok bool) {
	line, col, text, ok := glicolrun.Refused(err)
	if !ok {
		return 0, "", false
	}
	if lines := strings.Split(code, "\n"); line >= 1 && line <= len(lines) {
		text = glicol.Explain(text, lines[line-1], col)
	}
	return line, glicol.Advise(text), true
}

// Failed is what is said of code a Glicol of a version failed on, where
// said is what it said as it did.
func Failed(version, said string) string {
	if v := version; v != "" && v != glicol.DefaultVersion {
		// a release as it was published: the fixes are in the default one
		return "Glicol " + v + " cannot play this: it fails on it (" + said + "). Without the // glicol: " + v + " line, Glicol " + glicol.DefaultVersion + " plays the set, and it has fixes for what the releases fail on (reverb, expr, meta scripts, patterns)"
	}
	return "Glicol cannot play this: it fails on it (" + said + ")"
}
