package ui

import (
	"cmp"
	"errors"
	"path/filepath"
	"regexp"

	"github.com/CurtisD4q/min-base/clean"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/presets"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// language is the language of the set the editor has open. It is the one
// place the editor's song panes learn that: they ask it, and the song
// model, and name no language themselves. a.lang is one that is not the
// main one, for a set that is in it (speak).
func (a *App) language() lang.Reader {
	a.langMu.RLock()
	defer a.langMu.RUnlock()
	if a.lang != nil {
		return a.lang
	}
	return builtIn
}

// tongue is a language as the editor needs it to have a set played.
type tongue struct {
	name string        // chosen.Language's
	run  runner.Runner // nil: its sets are read, and not played
}

// tongue is that of the set the editor has open.
func (a *App) tongue() tongue {
	a.langMu.RLock()
	defer a.langMu.RUnlock()
	if a.lang != nil {
		return tongue{a.langName, a.langRun}
	}
	return tongue{chosen.Name, chosen.Runner()}
}

// speak makes the language of the set in file, by the file's ending, the
// one of the set the editor has open: the main one where the ending is of
// no language. An error leaves it as it was. It is the language last used
// from then on.
func (a *App) speak(file string) error {
	l := chosen.For(file)
	if err := chosen.NotHere(file); err != nil {
		return err
	}
	if err := a.speakIn(l); err != nil {
		return err
	}
	used := ""
	if l != nil && !l.Main {
		used = l.Name
	}
	if a.cfg.Language != used {
		a.cfg.Language = used
		_ = a.saveCfg() // the next new set is in the main language then
	}
	return nil
}

// speakIn is speak for a language; nil is the main one. One whose module
// has no engine is read and not played: notPlayed says why.
func (a *App) speakIn(l *chosen.Language) error {
	var in lang.Reader
	var run runner.Runner
	var not error
	name := ""
	if why := chosen.Why(); why != nil && l != nil && l.Main {
		return errors.New(l.Name + " cannot be used, or was added since susynth was started: then start susynth again (" + why.Error() + ")")
	}
	if l == nil {
		l = chosen.Else()
	}
	if l != nil && !l.Main {
		var err error
		if in, err = l.Reader(); err != nil {
			return err
		}
		run, not = l.Runner()
		name = l.Name
	}
	a.langMu.Lock()
	defer a.langMu.Unlock()
	a.lang, a.langName, a.langRun, a.notPlayed = in, name, run, not
	return nil
}

// lastLanguage is the language last used, for a new set. Where that is not here
// any more it is the main one, which is nil, or where that is not here the first
// there is.
func (a *App) lastLanguage() *chosen.Language {
	if a.cfg.Language != "" {
		if l, err := chosen.Called(a.cfg.Language); err == nil {
			return l
		}
	}
	return chosen.Else()
}

// whenLoaded has the language l loaded, where it is not, and then does what
// waits for it, saying whether something was typed in between. It reports
// whether that is so: the caller leaves off, and the keys go on meanwhile.
// Where another set is opened, or asked for, in between, that one stays.
func (a *App) whenLoaded(l *chosen.Language, then func(typed bool)) bool {
	if l == nil || l.Loaded() || a.uiDo == nil {
		return false
	}
	a.opening++
	this, was := a.opening, a.ed.Text()
	go func() {
		_, _ = l.Reader() // what is wrong with it is said as the set is opened
		a.uiDo <- func() {
			if a.opening == this {
				then(a.ed.Text() != was)
			}
		}
	}()
	return true
}

// toLoad is whenLoaded for the set in file, to be opened by again. What was
// typed in between is not opened over.
func (a *App) toLoad(file string, again func()) bool {
	l, name := chosen.For(file), filepath.Base(file)
	if !a.whenLoaded(l, func(typed bool) {
		a.loading = ""
		if typed {
			a.say(l.Name+" is ready, and "+name+" was not opened over what you typed: ^O opens it", false)
			return
		}
		again()
	}) {
		return false
	}
	a.loading = name
	a.say("opening "+name+" when its language, "+l.Name+", is ready: the first time takes a moment", false)
	return true
}

// sameTongue says whether the code last run is in the language of the set
// that is open: what the editor has is not read into the other's.
func (a *App) sameTongue() bool { return a.lastRunIn == a.tongue().name }

// runAgain gives the code last run again, for what has changed beside it.
// It reports whether it did: not when nothing plays, or a set in another
// language than the one that is open.
func (a *App) runAgain() bool {
	if a.lastRunText == "" || !a.playing() || !a.sameTongue() {
		return false
	}
	open := a.which
	a.which = a.lastRunSet // which need not be the one that is open
	a.give(a.lastRunText, 0, false)
	a.which = open
	return true
}

// relearn looks whether the set that is open is in another language than it
// was taken for: its module was added since. It reports whether the run is to
// wait for that.
func (a *App) relearn() (wait bool) {
	file := cmp.Or(a.setFile, a.toMake)
	if file == "" {
		return false
	}
	l, is := chosen.For(file), chosen.Name
	if l != nil && !l.Main {
		is = l.Name
	}
	if is == a.tongue().name {
		return false
	}
	if a.whenLoaded(l, func(bool) { a.eval(true) }) {
		a.say(l.Name+" has been added: the set runs when it is ready", false)
		return true
	}
	if err := a.speak(file); err != nil {
		a.say(clean.Line(err.Error()), true)
		return true
	}
	return false
}

// unplayed says, and reports, that the set open is one the sequencer does
// not play.
func (a *App) unplayed() bool {
	if a.notPlayed == nil {
		return false
	}
	a.say(a.notPlayed.Error(), true)
	return true
}

// toRun says how a set just opened is run, or that it is not played.
func (a *App) toRun() string {
	if a.notPlayed != nil {
		return " — " + a.notPlayed.Error()
	}
	return " — Alt+Enter (or ^E) runs it"
}

// ending is the ending of a file the editor's set is saved in, when none
// is typed.
func (a *App) ending() string {
	if e := a.language().Describe().Extensions; len(e) > 0 {
		return e[0]
	}
	return chosen.Ending
}

// builtIn is the language the program has compiled in: the one a set is
// in when nothing says another, and the one its own presets are written
// in.
var builtIn lang.Reader = chosen.Reader()

// song is the set the editor has, as the song model knows it in any
// language: its lines, its parts and the song its comments make.
func (a *App) song() *songmodel.Set { return songmodel.For(a.language(), a.ed.Text()) }

// songOf is the set code makes in the editor's language: a set read from
// a file, or the one last run.
func (a *App) songOf(code string) *songmodel.Set { return songmodel.For(a.language(), code) }

// mark is what a comment starts with in the editor's language.
func (a *App) mark() string { return a.language().Describe().CommentMark }

// partWord is what the editor's language calls a part: a chain in Glicol,
// a live_loop in Sonic Pi. The panes that name no language say it in what
// they tell the person.
func (a *App) partWord() string { return a.language().Describe().PartWord }

// changesItself is whether the set's language gives its notes ahead of time, and so has
// itself when a change is heard: the next bar and Settings are for one with an engine.
func (a *App) changesItself() bool { return runner.GivesNotes(a.tongue().run) }

// w is a line of the program's in the words of the set's language: {part}
// {parts} {Part} {PART} its word for a part, {Lang} its name, {//} its
// comment mark, {.ext} its files' ending (helpWords).
//
// [[one||other]] is one for a language that has a word for where a part's
// notes are written ({notes}: seq), and other for a language that has not.
func (a *App) w(s string) string {
	d := a.language().Describe()
	pick := "$2"
	if d.NotesWord != "" {
		pick = "$1"
	}
	return helpWords(d).Replace(eitherWording.ReplaceAllString(s, pick))
}

var eitherWording = regexp.MustCompile(`\[\[(.*?)\|\|(.*?)\]\]`)

// What only some languages can do is asked of the set's language as an
// ability (songmodel's): each of these gives it, and whether the language
// has it. A pane or a key that needs one says so when it has not.

func (a *App) stepper() (songmodel.Stepper, bool) {
	s, ok := lang.As[songmodel.Stepper](a.language())
	return s, ok
}

func (a *App) noteWriter() (songmodel.NoteWriter, bool) {
	s, ok := lang.As[songmodel.NoteWriter](a.language())
	return s, ok
}

func (a *App) takeKeeper() (songmodel.TakeKeeper, bool) {
	s, ok := lang.As[songmodel.TakeKeeper](a.language())
	return s, ok
}

func (a *App) partMover() (songmodel.PartMover, bool) {
	s, ok := lang.As[songmodel.PartMover](a.language())
	return s, ok
}

// example is the language's own code for a kind of thing (lang.Exampler's
// kinds), about name; "" in a language that has none to show. No line of
// a language is written in the editor's panes: what one shows comes from
// here.
func (a *App) example(kind, name string) string {
	if e, ok := lang.As[lang.Exampler](a.language()); ok {
		return e.Example(kind, name)
	}
	return ""
}

// cannot says that the set's language has no way to do what was asked.
func (a *App) cannot(what string) {
	a.say(a.language().Describe().Titled()+" has no way to "+what, true)
}

// grid is the steps of a part, in a language that writes notes as steps;
// in one that does not, a grid that says why it has none.
func (a *App) grid(set *songmodel.Set, part string) songmodel.Grid {
	if s, ok := a.stepper(); ok {
		return s.Grid(set.Text(), part)
	}
	return songmodel.Grid{Part: part, Speed: 1, Why: a.language().Describe().Titled() + " does not write its notes as steps"}
}

// keptTakes are the takes kept for a part, and the one it plays now; none
// in a language that keeps no takes.
func (a *App) keptTakes(set *songmodel.Set, part string) ([]songmodel.KeptTake, int) {
	if k, ok := a.takeKeeper(); ok {
		return k.KeptTakes(set.Text(), part)
	}
	return nil, -1
}

// maxTakeBars is the most bars a take has in the set's language.
func (a *App) maxTakeBars() int {
	if k, ok := a.takeKeeper(); ok {
		_, bars, _ := k.TakeLimits()
		return bars
	}
	return 8
}

// gridDoubled and gridHalved are a grid's steps at twice and at half the
// count, as its language writes them.
func (a *App) gridDoubled(g songmodel.Grid) []string {
	if s, ok := a.stepper(); ok {
		return s.GridDoubled(g)
	}
	return nil
}

func (a *App) gridHalved(g songmodel.Grid) ([]string, bool) {
	if s, ok := a.stepper(); ok {
		return s.GridHalved(g)
	}
	return nil, false
}

// mistakesOf are what code says that cannot be done, as its language
// checks it; a language that checks no more than it reads has its
// reading's mistakes.
func (a *App) mistakesOf(code string) []lang.Mistake {
	var lacks []lang.Mistake
	if a.notPlayed == nil { // what it asks for that no added module brings: it is not played
		lacks = live.Missing(a.language(), code)
	}
	if c, ok := a.language().(lang.Checker); ok {
		return append(c.Mistakes(code), lacks...)
	}
	return append(a.language().Read(code).Mistakes, lacks...)
}

// isWord reports whether text is one of the language's own words, which
// the code is drawn with a colour for.
func (a *App) isWord(text string) bool {
	name := a.language().Describe().Name
	if a.words == nil || a.wordsOf != name {
		a.words, a.wordsOf = map[string]bool{}, name
		for _, w := range a.language().Describe().Words {
			a.words[w.Text] = true
		}
	}
	return a.words[text]
}

// plugExample is a part called name that plays plug-in plug, or goes
// through it: what i and Enter write. In a language that cannot write a
// part of its own, it is the line alone.
func (a *App) plugExample(name string, effect bool, plug, preset string) string {
	if m, ok := a.partMover(); ok {
		return m.PlugExample(name, effect, plug, preset)
	}
	return a.mark() + " " + songmodel.PlugSays(name, plug, effect, preset)
}

// sampleCalled is the sound a name in a set's code means; nil, nil when
// there is none. Samples are the program's to find, whatever the set's
// language: the ones a module brings, and the banks in the samples
// folder. A language only names them (its reading's Samples).
func (a *App) sampleCalled(name string) (*synth.Sample, error) { return synth.GlicolSample(name) }

// ownSamples are the names of the samples a module brings.
func (a *App) ownSamples() []string { return synth.BuiltinSamples() }

// builtinPresets are the presets the editor's language brings; a language
// that brings none has none.
func (a *App) builtinPresets() []songmodel.Sound {
	if sh, ok := lang.As[lang.Shelf](a.language()); ok {
		return sh.Presets()
	}
	return nil
}

// shelf reads and writes a person's own presets in the editor's language.
func (a *App) shelf() presets.Shelf { return presets.Of(a.language().Describe()) }

// noCatalog is the catalog of a language that has none to show: nothing
// to list, and no example to play.
type noCatalog struct{}

func (noCatalog) Sounds() []songmodel.Sound             { return nil }
func (noCatalog) SampleExample(string) string           { return "" }
func (noCatalog) AliasExample(string) string            { return "" }
func (noCatalog) InstrumentExample(string, bool) string { return "" }
func (noCatalog) BuiltinExample(string) string          { return "" }
func (noCatalog) FirstSet() string                      { return "" }

// firstSet is the set a new editor opens with, in its language.
func (a *App) firstSet() string {
	if cat, ok := lang.As[lang.Catalog](a.language()); ok {
		return cat.FirstSet()
	}
	return ""
}
