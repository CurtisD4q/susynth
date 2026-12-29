package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/plan"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// language is the language of the set a command has in hand. It is the one
// place they learn that: a command that asks what a set says asks the song
// model for the set in this language, and names none itself. It is the main
// one (internal/chosen) until a set of another is read (speak), or another
// is asked for by a command that is given no set (takeLang). A command has
// one set in hand at a time.
var language = mainLanguage()

// mainLanguage loads the main one, as the program starts, and tells who waits for it.
func mainLanguage() lang.Reader {
	if needsLanguage(os.Args[1:]) {
		defer slowly(chosen.Name)()
	}
	return chosen.Reader()
}

// playing is that language as a sequencer runs it: nil for one that is read
// and not played.
var playing runner.Runner = chosen.Runner()

// saidAs are the files that were said to be read as another language's.
var saidAs = map[string]bool{}

// speak makes the language of the set in file, by the file's ending, the one
// in hand: the main one where no language says the ending is its own, as in
// the editor.
func speak(file string) error {
	l := chosen.For(file)
	if err := chosen.NotHere(file); err != nil {
		return err
	}
	if l == nil || l.Main {
		language, playing = chosen.Reader(), chosen.Runner()
		if why := chosen.Why(); why != nil {
			return fmt.Errorf("no language that has been added plays %s: %w", filepath.Base(file), why)
		}
		if as := chosen.ReadAs(file); as != "" && !saidAs[file] {
			saidAs[file] = true
			fmt.Fprintf(stderr, "%s: note: %s\n", file, as)
		}
		return nil
	}
	defer sayStarting(l)()
	r, err := l.Reader()
	if err != nil {
		return err
	}
	language = r
	playing, _ = l.Runner() // why it is not played is for plays to say
	return nil
}

// plays is speak for a command that needs the set played: an error for one
// in a language that the sequencer does not play.
func plays(file string) error {
	err := speak(file)
	if err == nil && playing == nil {
		err = fmt.Errorf("%s is a set in %s, which this susynth can read and does not play: susynth check %s says what is wrong in it", file, chosen.For(file).Name, file)
	}
	return err
}

// languageOf is what the language of the set in file is called.
func languageOf(file string) string {
	if l := chosen.For(file); l != nil {
		return l.Name
	}
	return chosen.Name
}

// sayStarting tells the person where a language takes a while to be loaded,
// as the first time does, until the function it gives is called.
func sayStarting(l *chosen.Language) (done func()) {
	if l.Loaded() {
		return func() {}
	}
	return slowly(l.Name)
}

// slowly tells the person that a language is being got ready, where that takes a
// while, and that it is at it yet every half minute, until the function it gives is
// called.
func slowly(name string) (done func()) {
	over := make(chan struct{})
	go func() {
		began, wait := time.Now(), 2*time.Second
		for {
			select {
			case <-over:
				return
			case <-time.After(wait):
			}
			if wait == 2*time.Second {
				fmt.Fprintf(stderr, "starting %s (the first run compiles it, which takes a moment)…\n", name)
			} else {
				fmt.Fprintf(stderr, "still compiling %s, for %d s now: it is done once, and takes longer on a slow or a busy computer…\n", name, int(time.Since(began).Seconds()))
			}
			wait = 30 * time.Second
		}
	}()
	return sync.OnceFunc(func() { close(over) })
}

// soundless is the error for a command that is about the sound a language's
// own engine makes, for one that makes none; nil for one that does.
func soundless(what string) error {
	if language.Describe().Kind != lang.Notes {
		return nil
	}
	return errors.New(inWords("{Lang} gives notes and no sound, and what plays them (its module's voices, or susynth's own) comes after: there is no sound of {Lang}'s own to " + what))
}

// asItPlayed is what went wrong in a set as it was played, of ns, which its
// playing gave: a language that gives its notes runs the set to have them, and
// some of it can fail then that could not be seen before. Of one that makes
// its own sound it is nothing: what is wrong there is refused before it plays.
func asItPlayed(ns []live.Note) []live.Note {
	if language.Describe().Kind != lang.Notes {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(ns), func(n live.Note) bool { return n.Kind != "log" || !n.Warn })
}

// anothers reports whether what the program was started with is a command
// about a set in another language than the main one, or a folder with one in
// it: it can be done where the main one has not been added. What writes a set needs the main one.
func anothers(args []string) bool {
	if len(args) < 2 || !slices.Contains([]string{"check", "render", "export", "midi", "events", "soak", "bench", "hear", "balance", "convert", "vary", "web"}, args[0]) {
		return false
	}
	other := func(file string) bool { l := chosen.For(file); return l != nil && !l.Main }
	return slices.ContainsFunc(args[1:], func(a string) bool {
		a = paths.Expand(a)
		if st, err := os.Stat(a); err == nil && st.IsDir() {
			return slices.ContainsFunc(chosen.SetsIn(a), other)
		}
		return other(a)
	})
}

// ofNone reports whether what the program was started with is a command about a set
// that is there, with an ending that none of the languages here has, and there is
// one: it is told which endings there are (chosen.NotHere), and not of a language
// that it did not ask for.
func ofNone(args []string) bool {
	if len(args) < 2 || chosen.Else() == nil || !slices.Contains([]string{"check", "render", "export", "events", "soak", "bench", "balance"}, args[0]) {
		return false
	}
	for i, a := range args[1:] {
		if strings.HasPrefix(a, "-") || strings.HasPrefix(args[i], "-") && !strings.Contains(args[i], "=") { // a flag, or what may be its value
			continue
		}
		if st, err := os.Stat(paths.Expand(a)); err == nil && st.Mode().IsRegular() && !strings.EqualFold(filepath.Ext(a), chosen.Ending) && chosen.NotHere(a) != nil {
			return true
		}
	}
	return false
}

// takesLang are the commands that are given no set, and speak a language:
// -lang NAME says which, where there is more than the main one.
var takesLang = []string{"guide", "chords", "compose"}

// takeLang takes -lang NAME out of what such a command was started with,
// and makes that language the one in hand.
func takeLang(args []string) ([]string, error) {
	if len(args) == 0 || !slices.Contains(takesLang, args[0]) {
		return args, nil
	}
	for i, a := range args[1:] {
		at := i + 1
		flag, name, one := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if flag != "lang" || !strings.HasPrefix(a, "-") {
			continue
		}
		rest := args[at+1:]
		if !one {
			if len(rest) == 0 {
				return nil, errors.New("-lang needs a language's name")
			}
			name, rest = rest[0], rest[1:]
		}
		l, err := chosen.Called(name)
		if err != nil {
			return nil, err
		}
		r, err := l.Reader()
		if err != nil {
			return nil, err
		}
		language = r
		return slices.Concat(args[:at], rest), nil
	}
	return args, nil
}

// songOf is the set code makes, as the song model knows it in any
// language: its lines, its parts and the song its comments make.
func songOf(code string) *songmodel.Set { return songmodel.For(language, code) }

// exampleOf is the language's own code for a kind of thing
// (lang.Exampler's kinds), about name; "" in a language that has none.
func exampleOf(kind, name string) string {
	if e, ok := lang.As[lang.Exampler](language); ok {
		return e.Example(kind, name)
	}
	return ""
}

// ending is the ending of a set in the sets' language, with its dot.
func ending() string {
	if e := language.Describe().Extensions; len(e) > 0 {
		return e[0]
	}
	return chosen.Ending
}

// mark is what a comment starts with in the sets' language.
func mark() string { return language.Describe().CommentMark }

// tempoOf is the tempo code asks for in a comment, or else the one the code
// itself sets, if it does: the one it is played at (internal/live).
func tempoOf(code string) (bpm float64, ok bool) {
	if bpm = songOf(code).Tempo; bpm == 0 {
		bpm = language.Read(code).Tempo
	}
	return bpm, bpm != 0
}

// timeOf is the time signature of code.
func timeOf(code string) (num, den int) { s := songOf(code); return s.Num, s.Den }

// masterOf is the loudness code asks to be exported at, or nil: the
// caller's own, to change.
func masterOf(code string) *songmodel.Mastering {
	if m := songOf(code).Master; m != nil {
		c := *m
		return &c
	}
	return nil
}

// mistakesOf are what code says that cannot be done; hintsOf what is done
// but not as it may seem; aimlessOf the lines aimed at nothing the set has.
// A language that checks no more than it reads has only its reading's
// mistakes.
func mistakesOf(code string) []lang.Mistake {
	// with what it asks for that no added module brings: it is not played
	lacks := live.Missing(language, code)
	if c, ok := language.(lang.Checker); ok {
		return append(c.Mistakes(code), lacks...)
	}
	return append(language.Read(code).Mistakes, lacks...)
}

// toldWithout is what a command has said of the effects its set is played
// without, for sayNotes not to say it again of each time it listens to it.
var toldWithout string

// withoutEffects is a set made from a plan, to be played without the effects it
// asks for that no added module brings: it says so in a line of its own, and with
// the module added the same set has them. said is which they are, "" for none.
func withoutEffects(code string) (set, said string) {
	said = live.WouldLack(language, code)
	toldWithout = said
	if said == "" || len(live.Missing(language, code)) == 0 {
		return code, said
	}
	line := mark() + " " + live.OptionalEffects + "\n"
	if i := strings.Index(code, "\n\n"); i >= 0 { // under what the set says of itself
		return code[:i+1] + line + code[i+1:], said
	}
	return line + code, said
}

// lacksOf is why a set made from a plan cannot be played here though
// nothing in the plan is wrong: parts, those made from the plan, play a
// sample there is none of. nil: it lacks nothing.
func lacksOf(parts map[string]*plan.Part) error {
	const not = "nothing is written, as what the plan asks for is not all here: "
	loadSamples()
	for _, chain := range slices.Sorted(maps.Keys(parts)) {
		if s := parts[chain].Sound; s.Source == "sample" {
			if files, builtin := synth.SampleFiles(s.Name); len(files) == 0 && !builtin {
				return errors.New(not + live.NoSample(s.Name))
			}
		}
	}
	return nil
}

func hintsOf(code string) []lang.Mistake {
	if c, ok := language.(lang.Checker); ok {
		return c.Hints(code)
	}
	return nil
}

func aimlessOf(code string) []lang.Mistake {
	if c, ok := language.(lang.Checker); ok {
		return c.Aimless(code)
	}
	return nil
}

// What only some languages can do is asked of the sets' language as an
// ability (songmodel's). A command that needs one says that the language
// has no way to do it.

// cannot is the error for what the sets' language has no way to do.
func cannot(what string) error {
	return fmt.Errorf("%s has no way to %s", language.Describe().Titled(), what)
}

// setWriter is the language's way to write sets from a plan or from notes.
func setWriter() (planWriter, error) {
	if w, ok := lang.As[lang.SetWriter](language); ok {
		return planWriter{w}, nil
	}
	return planWriter{}, cannot("write a set from a plan or from notes")
}

// planWriter is the language's SetWriter, asked with a plan as the
// commands hold one: the language is given the plan as it is written
// (text, which p was read from), and says which part of it each of the
// set's parts is by name.
type planWriter struct{ w lang.SetWriter }

func planParts(p *plan.Plan, of []lang.PartOf) map[string]*plan.Part {
	parts := map[string]*plan.Part{}
	for _, o := range of {
		for _, part := range p.Parts {
			if part.Name == o.Of {
				parts[o.Part] = part
				break
			}
		}
	}
	return parts
}

func (w planWriter) FromPlan(text string, p *plan.Plan) (string, map[string]*plan.Part, error) {
	code, of, err := w.w.FromPlan(text)
	return code, planParts(p, of), err
}

func (w planWriter) AddPart(code, text string, p *plan.Plan, name string, over bool) (string, map[string]*plan.Part, error) {
	out, of, err := w.w.AddPart(code, text, name, over)
	return out, planParts(p, of), err
}

func (w planWriter) FromDoc(d score.Doc, title string, has func(sfz string) bool) string {
	var there []string
	for _, sfz := range w.w.DocInstruments(d) {
		if has(sfz) {
			there = append(there, sfz)
		}
	}
	return w.w.FromDoc(d, title, there)
}

func (w planWriter) ChordsFor(name, label, plays, hits string, chords [][]int) string {
	return w.w.ChordsFor(name, label, plays, hits, chords)
}

// apart reports whether each section of the set sounds by itself as it
// does in the song; false in a language that cannot write a section alone,
// so the set is played whole.
func apart(s *songmodel.Set) bool {
	solo, ok := lang.As[songmodel.Soloist](language)
	return ok && solo.Apart(s.Text())
}

// only is the set as section i alone, and onlyOf that with none but the
// parts in mine. They are asked only of a set that is apart.
func only(s *songmodel.Set, i int) string {
	if solo, ok := lang.As[songmodel.Soloist](language); ok {
		return live.AsOptional(language, s.Text(), solo.Only(s.Text(), i))
	}
	return strings.Join(s.Lines, "\n")
}

func onlyOf(s *songmodel.Set, i int, mine map[string]bool) (string, bool) {
	if solo, ok := lang.As[songmodel.Soloist](language); ok {
		code, ok := solo.OnlyOf(s.Text(), i, slices.Sorted(maps.Keys(mine)))
		return live.AsOptional(language, s.Text(), code), ok
	}
	return "", false
}

// ownSamples are the names of the samples a module brings: the program's
// to find, whatever the sets' language.
func ownSamples() []string { return synth.BuiltinSamples() }
