package modhost

import (
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// The abilities a module's reader may answer beyond reading (kit/lang's
// Catalog, Shelf, FXNamer, SiteWriter and Varier), each asked as the
// reader's own questions are, and each answer checked as a reading is. An
// ability's calls give no error: a reader that gives no answer gives
// nothing (no sounds, no example), or, where the call gives mistakes, the
// one mistake that says so.

// The bounds on what an ability answers.
const (
	maxEntries = 5000     // sounds, presets, effect names
	maxExample = 64 << 10 // an example or a first set, in bytes
	maxTold    = 4096     // answers kept
)

// abilities are what a reader may say it can do, and is then asked.
var abilities = []string{modwire.CanCheck, modwire.CanWrite, modwire.CanCatalog, modwire.CanShelf, modwire.CanFXNames, modwire.CanSite, modwire.CanVary}

// told are the answers kept: what a language has to show is the same
// each time it is asked, and a page asks for it at every draw.
type told struct {
	sync.Mutex
	answers map[modwire.Question]modwire.Answer
}

// once asks a question whose answer does not change while the reader is
// open (it is of no set), and keeps the answer. One that failed is not
// kept, and is asked again.
func (r *Reader) once(q modwire.Question) (modwire.Answer, error) {
	r.told.Lock()
	a, ok := r.told.answers[q]
	r.told.Unlock()
	if ok {
		return a, nil
	}
	a, err := r.ask(q)
	if err != nil {
		return a, err
	}
	r.told.Lock()
	defer r.told.Unlock()
	if r.told.answers == nil {
		r.told.answers = map[modwire.Question]modwire.Answer{}
	}
	if len(r.told.answers) < maxTold {
		r.told.answers[q] = a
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
		case modwire.CanSite:
			out = append(out, siteWriter{r})
		case modwire.CanVary:
			out = append(out, varier{r})
		}
	}
	return out
}
