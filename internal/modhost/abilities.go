package modhost

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// The abilities a module's reader may answer beyond reading (those of
// kit/lang's abilities.go), each asked as the reader's own questions are,
// and each answer checked as a reading is: a line the set has not, a
// change that does not fit it and words that are not plain do not reach
// the program. Most of an ability's calls give no error: a reader that
// gives no answer gives nothing (no sounds, no example, no steps), or,
// where the call has a way to say why, the reason. (steps.go has the
// abilities that are asked about a set's parts and notes.)

// The bounds on what an ability answers.
const (
	maxEntries  = 5000     // sounds, presets, effect names
	maxExample  = 64 << 10 // an example or a first set, in bytes
	maxHelp     = 400      // a help page's lines
	maxHelpText = 1200     // one of them, in bytes
	maxTold     = 4096     // answers kept to questions of no set
	maxCount    = 1 << 20  // a number a reader gives: of notes, of bars, of a take
)

// abilities are what a reader may say it can do, and is then asked.
var abilities = []string{
	modwire.CanCheck, modwire.CanWrite, modwire.CanCatalog, modwire.CanShelf, modwire.CanFXNames, modwire.CanSite, modwire.CanVary,
	modwire.CanSteps, modwire.CanNotes, modwire.CanTakes, modwire.CanParts, modwire.CanSolo, modwire.CanExample, modwire.CanStart, modwire.CanDrums, modwire.CanHelp, modwire.CanPlanDrums,
	modwire.CanConduct, modwire.CanExpand, modwire.CanTell, modwire.CanSets, modwire.CanTakesFX,
}

// told are the answers kept. A reader gives the same answer to the same
// question, so one asked again is not asked of the module: what a language
// has to show is asked at every draw of a page, and so are a part's steps.
type told struct {
	sync.Mutex
	always map[string]modwire.Answer // to questions of no set: kept while the reader is open
	asked  []string                  // the questions of a set last asked, newest first
	recent []modwire.Answer          // and their answers
}

// keptAnswers is how many answers to questions of a set are kept, and
// keptQuestion the longest question whose answer is.
const (
	keptAnswers  = 32
	keptQuestion = 1 << 20
)

// once asks a question of no set, whose answer does not change while the
// reader is open, and keeps the answer. again asks one of a set, and
// keeps the last few. An answer that failed is not kept, and is asked for
// again. What is kept is not to be changed: each ability gives its taker
// a copy.
func (r *Reader) once(q modwire.Question) (modwire.Answer, error)  { return r.answer(q, true) }
func (r *Reader) again(q modwire.Question) (modwire.Answer, error) { return r.answer(q, false) }

func (r *Reader) answer(q modwire.Question, always bool) (modwire.Answer, error) {
	b, err := json.Marshal(q)
	if err != nil {
		return modwire.Answer{}, err
	}
	key := string(b)
	t := &r.told
	t.Lock()
	a, ok := t.always[key]
	if i := slices.Index(t.asked, key); !ok && i >= 0 {
		a, ok = t.recent[i], true
		t.asked = slices.Insert(slices.Delete(t.asked, i, i+1), 0, key)
		t.recent = slices.Insert(slices.Delete(t.recent, i, i+1), 0, a)
	}
	t.Unlock()
	if ok {
		return a, nil
	}
	a, err = r.ask(q)
	if err != nil {
		return a, err
	}
	t.Lock()
	defer t.Unlock()
	switch {
	case always && len(t.always) < maxTold:
		if t.always == nil {
			t.always = map[string]modwire.Answer{}
		}
		t.always[key] = a
	case !always && len(key) <= keptQuestion && !slices.Contains(t.asked, key):
		t.asked, t.recent = slices.Insert(t.asked, 0, key), slices.Insert(t.recent, 0, a)
		if len(t.asked) > keptAnswers {
			t.asked, t.recent = t.asked[:keptAnswers], t.recent[:keptAnswers]
		}
	}
	return a, nil
}

// codeText is code a reader gives to be put into a set, kept to what a
// set is written in: lines of characters that print, of a bounded length.
func codeText(s string) string {
	if len(s) > maxExample {
		return ""
	}
	return strings.Map(func(c rune) rune {
		if c == '\n' || c == '\t' || unicode.IsPrint(c) {
			return c
		}
		return -1
	}, s)
}

// entries are what a reader has to show, each with a name, its words
// kept plain and its example kept to code.
func entries(es []lang.Entry) []lang.Entry {
	var out []lang.Entry
	for _, e := range es {
		if len(out) == maxEntries {
			break
		}
		if e.Name == "" || plainText(e.Name) != e.Name {
			continue
		}
		out = append(out, lang.Entry{Name: e.Name, Group: plainText(e.Group), Desc: plainText(e.Desc), Example: codeText(e.Example)})
	}
	return out
}

// catalog is a Reader that answers lang.Catalog.
type catalog struct{ *Reader }

func (c catalog) Sounds() []lang.Entry {
	a, err := c.once(modwire.Question{Ask: modwire.AskSounds})
	if err != nil {
		return nil
	}
	return entries(a.Entries)
}

// example is one of a catalog's examples: code, or none.
func (c catalog) example(q modwire.Question) string {
	if len(q.Name) > maxText {
		return ""
	}
	a, err := c.once(q)
	if err != nil {
		return ""
	}
	return codeText(a.Text)
}

func (c catalog) SampleExample(name string) string {
	return c.example(modwire.Question{Ask: modwire.AskSampleExample, Name: name})
}

func (c catalog) AliasExample(name string) string {
	return c.example(modwire.Question{Ask: modwire.AskAliasExample, Name: name})
}

func (c catalog) InstrumentExample(name string, drums bool) string {
	return c.example(modwire.Question{Ask: modwire.AskInstrumentExample, Name: name, Drums: drums})
}

func (c catalog) BuiltinExample(name string) string {
	return c.example(modwire.Question{Ask: modwire.AskBuiltinExample, Name: name})
}

func (c catalog) FirstSet() string { return c.example(modwire.Question{Ask: modwire.AskFirstSet}) }

// helper is a Reader that answers lang.Helper.
type helper struct{ *Reader }

func (h helper) Help() []lang.Entry {
	a, err := h.once(modwire.Question{Ask: modwire.AskHelp})
	if err != nil {
		return nil
	}
	// a help page's lines: a heading, a line of code beside what it does,
	// or a line of words, each kept to one line of plain characters. A
	// line longer than a line of help is passed over, not cut: half a
	// line would say something else.
	var out []lang.Entry
	for _, e := range a.Entries {
		if len(out) == maxHelp {
			break
		}
		if len(e.Name) > maxText || len(e.Group) > maxText || len(e.Desc) > maxHelpText {
			continue
		}
		out = append(out, lang.Entry{Name: oneLine(e.Name), Group: oneLine(e.Group), Desc: oneLine(e.Desc)})
	}
	return out
}

// oneLine is s as one line of characters that can be shown.
func oneLine(s string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c == '\n' || c == '\t':
			return ' '
		case !unicode.IsPrint(c):
			return -1
		}
		return c
	}, s)
}

// effectTaker is a Reader that answers lang.EffectTaker.
type effectTaker struct{ *Reader }

// TakesEffects gives an answer for each name, in order: of one the module says
// nothing of, that it is taken, as it is of an effect that nobody was asked about.
func (t effectTaker) TakesEffects(names []string) []lang.Taken {
	out := make([]lang.Taken, len(names))
	for i, n := range names {
		out[i] = lang.Taken{Name: n, Taken: true}
	}
	a, err := t.once(modwire.Question{Ask: modwire.AskTakesFX, Names: names})
	if err != nil {
		return out
	}
	for _, x := range a.Taken {
		if i := slices.Index(names, x.Name); i >= 0 {
			if out[i].Taken = x.Taken; !x.Taken {
				out[i].Instead = oneLine(plainText(x.Instead))
			}
		}
	}
	return out
}

// starter is a Reader that answers lang.Starter. A starter set is a
// whole song, and may be larger than an example: it is kept to code of
// up to maxStarter bytes, and its name to a plain one (where it is
// written, internal/templates holds it to a file's name).
type starter struct{ *Reader }

const maxStarter = 1 << 20

func (s starter) Starters() (int, []lang.Entry) {
	a, err := s.once(modwire.Question{Ask: modwire.AskStarters})
	if err != nil {
		return 0, nil
	}
	var out []lang.Entry
	for _, e := range a.Entries {
		if len(out) == maxEntries || e.Name == "" || plainText(e.Name) != e.Name || len(e.Example) > maxStarter {
			continue
		}
		code := strings.Map(func(c rune) rune {
			if c == '\n' || c == '\t' || unicode.IsPrint(c) {
				return c
			}
			return -1
		}, e.Example)
		out = append(out, lang.Entry{Name: e.Name, Group: plainText(e.Group), Desc: plainText(e.Desc), Example: code})
	}
	return count(a, 0, 0), out
}

// drumNamer is a Reader that answers lang.DrumNamer. What it gives is
// used for every note on the thread that renders, so it is kept small:
// a few plain names and prefixes.
type drumNamer struct{ *Reader }

const maxDrumNames = 256

func (d drumNamer) DrumNames() lang.DrumNames {
	a, err := d.once(modwire.Question{Ask: modwire.AskDrumNames})
	if err != nil || a.Drums == nil {
		return lang.DrumNames{}
	}
	var out lang.DrumNames
	for _, n := range a.Drums.Names {
		if n != "" && plainText(n) == n && len(out.Names) < maxDrumNames {
			out.Names = append(out.Names, n)
		}
	}
	for _, p := range a.Drums.Prefixes {
		if p.Prefix != "" && plainText(p.Prefix) == p.Prefix && plainText(p.Shown) == p.Shown && len(out.Prefixes) < maxDrumNames {
			out.Prefixes = append(out.Prefixes, p)
		}
	}
	return out
}

// exampler is a Reader that answers lang.Exampler.
type exampler struct{ *Reader }

func (e exampler) Example(kind, name string) string {
	if len(kind) > maxText || len(name) > maxText {
		return ""
	}
	a, err := e.once(modwire.Question{Ask: modwire.AskExample, Label: kind, Name: name})
	if err != nil {
		return ""
	}
	return codeText(a.Text)
}

// shelf is a Reader that answers lang.Shelf.
type shelf struct{ *Reader }

func (s shelf) Presets() []lang.Entry {
	a, err := s.once(modwire.Question{Ask: modwire.AskPresets})
	if err != nil {
		return nil
	}
	return entries(a.Entries)
}

// fxNamer is a Reader that answers lang.FXNamer.
type fxNamer struct{ *Reader }

func (f fxNamer) FXNames() []string {
	a, err := f.once(modwire.Question{Ask: modwire.AskFXNames})
	if err != nil {
		return nil
	}
	var out []string
	for _, n := range a.Names {
		if n != "" && plainText(n) == n && !strings.ContainsAny(n, " \t") && len(out) < maxEntries && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// planDrummer is a Reader that answers lang.PlanDrummer.
type planDrummer struct{ *Reader }

func (p planDrummer) PlanDrums() ([]lang.Entry, string) {
	a, err := p.once(modwire.Question{Ask: modwire.AskPlanDrums})
	if err != nil {
		return nil, ""
	}
	return entries(a.Entries), plainText(a.Text)
}

// siteWriter is a Reader that answers lang.SiteWriter.
type siteWriter struct{ *Reader }

func (s siteWriter) Site() string {
	a, err := s.once(modwire.Question{Ask: modwire.AskSite})
	if err != nil {
		return ""
	}
	return plainText(a.Text)
}

// ForSite's notes are of the set as it was given: each is on a line that
// set has.
func (s siteWriter) ForSite(code string) (string, []lang.Mistake) {
	a, err := s.ask(modwire.Question{Ask: modwire.AskForSite, Code: code})
	if err != nil {
		return "", []lang.Mistake{s.stopped(err)}
	}
	return a.Text, mistakes(a.Mistakes, lines(code))
}

// varier is a Reader that answers lang.Varier.
type varier struct{ *Reader }

func (v varier) Varies(code string) bool {
	a, err := v.ask(modwire.Question{Ask: modwire.AskVaries, Code: code})
	return err == nil && a.Yes
}

// Vary with no answer is the set as it was, and the mistake that says so.
func (v varier) Vary(code string) (string, []lang.Mistake) {
	a, err := v.ask(modwire.Question{Ask: modwire.AskVary, Code: code})
	if err != nil {
		return code, []lang.Mistake{v.stopped(err)}
	}
	return a.Text, mistakes(a.Mistakes, lines(code))
}

// Abilities are what the module's reader answers beyond reading, each a
// value of its own (lang.Abler): lang.As finds the one that is asked for.
func (r *Reader) Abilities() []any {
	var out []any
	for _, c := range r.can {
		switch c {
		case modwire.CanCheck:
			out = append(out, checker{r})
		case modwire.CanWrite:
			out = append(out, writer{r})
		case modwire.CanCatalog:
			out = append(out, catalog{r})
		case modwire.CanShelf:
			out = append(out, shelf{r})
		case modwire.CanFXNames:
			out = append(out, fxNamer{r})
		case modwire.CanTakesFX:
			out = append(out, effectTaker{r})
		case modwire.CanPlanDrums:
			out = append(out, planDrummer{r})
		case modwire.CanSite:
			out = append(out, siteWriter{r})
		case modwire.CanVary:
			out = append(out, varier{r})
		case modwire.CanSteps:
			out = append(out, stepper{r})
		case modwire.CanNotes:
			out = append(out, noteWriter{r})
		case modwire.CanTakes:
			out = append(out, takeKeeper{r})
		case modwire.CanParts:
			out = append(out, partMover{r})
		case modwire.CanSolo:
			out = append(out, soloist{r})
		case modwire.CanExample:
			out = append(out, exampler{r})
		case modwire.CanStart:
			out = append(out, starter{r})
		case modwire.CanDrums:
			out = append(out, drumNamer{r})
		case modwire.CanHelp:
			out = append(out, helper{r})
		case modwire.CanConduct:
			out = append(out, conductor{r})
		case modwire.CanExpand:
			out = append(out, expander{r})
		case modwire.CanTell:
			out = append(out, teller{r})
		case modwire.CanSets:
			out = append(out, setWriter{r})
		}
	}
	return out
}

// Can are the abilities the reader said it answers beyond reading,
// checking and writing notes, by the names they cross under.
func (r *Reader) Can() []string {
	var out []string
	for _, c := range r.can {
		if c != modwire.CanCheck && c != modwire.CanWrite {
			out = append(out, c)
		}
	}
	return out
}
