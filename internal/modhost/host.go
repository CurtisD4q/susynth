// Package modhost runs a language that is a module: it loads the module's
// reader, a WebAssembly file, into a sandbox inside susynth, and asks it
// what kit/lang asks of a language, in the form kit/modwire
// gives.
//
// A reader is not trusted. It is given no files, no network, no
// arguments and no environment; it has a bound on its memory and on how
// long it may take to answer; and what it answers is checked before the
// program sees it: a line it names that the text does not have is left
// out, and what it says in words is kept to plain characters. A reader
// that fails, stops or takes too long is closed, and every question after
// that is answered with a mistake that says so.
package modhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Options are what a reader is opened with.
type Options struct {
	CacheDir string        // a folder for the reader compiled to machine code; "": none
	Start    time.Duration // how long it may take to load; 0: a minute
	Answer   time.Duration // how long it may take to answer; 0: ten seconds
}

// The bounds on a reader.
const (
	maxPages  = 8192     // its memory: 512 MB
	maxAnswer = 32 << 20 // one answer
	maxText   = 400      // what it says of one thing, in characters
)

// Reader is a module's reader, open. It is a lang.Reader; Lang gives it
// with what else it answers, and lang.As asks it for an ability
// (lang.Checker, lang.PartWriter, lang.Catalog and the rest).
type Reader struct {
	name string
	wait time.Duration

	mu                sync.Mutex
	rt                wazero.Runtime
	mod               api.Module
	alloc, call, free api.Function
	dead              error

	desc lang.Description
	can  []string
	told told

	// the readings last given, newest first: the editor asks for the
	// reading of the same text many times between two keys
	kept struct {
		sync.Mutex
		codes    []string
		readings []lang.Reading
	}
}

// keptReadings is how many readings a Reader keeps.
const keptReadings = 8

// copyOf is a reading whose lists are its own: what is kept is not what
// is given out, which its taker may change.
func copyOf(r lang.Reading) lang.Reading {
	r.Parts, r.Comments, r.Samples, r.Mistakes = slices.Clone(r.Parts), slices.Clone(r.Comments), slices.Clone(r.Samples), slices.Clone(r.Mistakes)
	return r
}

// recall is the reading kept for code, if there is one.
func (r *Reader) recall(code string) (lang.Reading, bool) {
	r.kept.Lock()
	defer r.kept.Unlock()
	i := slices.Index(r.kept.codes, code)
	if i < 0 {
		return lang.Reading{}, false
	}
	got := r.kept.readings[i]
	r.kept.codes = slices.Insert(slices.Delete(r.kept.codes, i, i+1), 0, code)
	r.kept.readings = slices.Insert(slices.Delete(r.kept.readings, i, i+1), 0, got)
	return copyOf(got), true
}

// keep keeps the reading of code, and lets the oldest go.
func (r *Reader) keep(code string, got lang.Reading) {
	r.kept.Lock()
	defer r.kept.Unlock()
	if slices.Contains(r.kept.codes, code) {
		return
	}
	r.kept.codes = slices.Insert(r.kept.codes, 0, code)
	r.kept.readings = slices.Insert(r.kept.readings, 0, copyOf(got))
	if len(r.kept.codes) > keptReadings {
		r.kept.codes, r.kept.readings = r.kept.codes[:keptReadings], r.kept.readings[:keptReadings]
	}
}

// Open loads the reader of the language module m and asks it to describe
// itself. The module is read again first, so that a file changed since it
// was added is found where its manifest gives a sha256.
func Open(ctx context.Context, m modules.Module, o Options) (*Reader, error) {
	return OpenRole(ctx, m, "reader", o)
}

// OpenRole opens another file of a language module that answers as its
// reader does (the role "expander": what runs a set's own programs, kept
// apart so that it is loaded only for a set that has any). It is shut in
// and bounded as the reader is. Only the reader says what the language
// is: what another file says of itself is not asked.
func OpenRole(ctx context.Context, m modules.Module, role string, o Options) (*Reader, error) {
	m, err := modules.Read(m.Dir)
	if err != nil {
		return nil, err
	}
	if m.Kind != modules.KindLanguage {
		return nil, fmt.Errorf("%s is not a language", m.Name)
	}
	file, ok := m.Files[role]
	if !ok {
		return nil, fmt.Errorf("the %s module has no %q file", m.Name, role)
	}
	wasm, err := os.ReadFile(filepath.Join(m.Dir, file.Name))
	if err != nil {
		return nil, err
	}
	what := "reader"
	if role != "reader" {
		what = role
	}
	if o.Start <= 0 {
		o.Start = time.Minute
	}
	if o.Answer <= 0 {
		o.Answer = 10 * time.Second
	}
	cfg := wasmcache.With(wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(maxPages), o.CacheDir)
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	r := &Reader{name: m.Name, wait: o.Answer, rt: rt}
	start, cancel := context.WithTimeout(ctx, o.Start)
	defer cancel()
	fail := func(err error) (*Reader, error) {
		rt.Close(context.Background())
		if start.Err() != nil && ctx.Err() == nil {
			err = fmt.Errorf("it did not start in %v", o.Start)
		}
		// a fault inside a reader comes with where in it: the first line
		// says what, and the rest is for whoever built it
		if line, _, more := strings.Cut(err.Error(), "\n"); more {
			err = errors.New(strings.TrimSpace(line))
		}
		return nil, fmt.Errorf("the %s module's %s is not loaded: %w", m.Name, what, err)
	}
	if _, err := wasi_snapshot_preview1.Instantiate(start, rt); err != nil {
		return fail(err)
	}
	// no file system, no arguments, no environment, nowhere to write: only
	// a clock, which a language's runtime needs to run at all
	mc := wazero.NewModuleConfig().WithName(m.Name).WithStartFunctions("_initialize").WithSysNanotime().WithSysWalltime()
	r.mod, err = rt.InstantiateWithConfig(start, wasm, mc)
	if err != nil {
		if o.CacheDir != "" && start.Err() == nil && wasmcache.Failed(err) {
			rt.Close(context.Background())
			o.CacheDir = "" // no room to keep it, say: it is read with all the same
			return OpenRole(ctx, m, role, o)
		}
		return fail(err)
	}
	if r.mod.ExportedFunction("_initialize") == nil {
		return fail(errors.New("it is built as a program and not as a library susynth can ask: build it with -buildmode=c-shared"))
	}
	r.alloc, r.call, r.free = r.mod.ExportedFunction("susynth_alloc"), r.mod.ExportedFunction("susynth_call"), r.mod.ExportedFunction("susynth_free")
	if r.alloc == nil || r.call == nil || r.free == nil || r.mod.Memory() == nil {
		return fail(errors.New("it does not export susynth_alloc, susynth_call and susynth_free"))
	}
	a, err := r.ask(modwire.Question{Ask: modwire.AskDescribe})
	switch {
	case err != nil:
		return fail(err)
	case a.Wire != modwire.Wire:
		return fail(fmt.Errorf("it answers in form %d, and this susynth asks in form %d", a.Wire, modwire.Wire))
	case a.Description == nil && role == "reader":
		return fail(errors.New("it does not describe itself"))
	}
	if role == "reader" {
		if r.desc, err = describe(*a.Description, m.Manifest); err != nil {
			return fail(err)
		}
	}
	for _, c := range a.Can {
		if slices.Contains(abilities, c) && !slices.Contains(r.can, c) {
			r.can = append(r.can, c)
		}
	}
	return r, nil
}

// Stopped is why the reader is not asked any more (it failed, or took too
// long to answer); nil while it is.
func (r *Reader) Stopped() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dead
}

// Close stops the reader. Every question after is answered as of a reader
// that has stopped.
func (r *Reader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dead == nil {
		r.dead = errors.New("it has been closed")
	}
	return r.rt.Close(context.Background())
}

// ask asks one question. A reader that cannot be asked, or that answers
// what is not an answer, is closed: what state it is in is not known.
func (r *Reader) ask(q modwire.Question) (modwire.Answer, error) {
	var a modwire.Answer
	if songmodel.EffectNames != nil { // the reader reads with the effects the program has
		q.Effects = songmodel.EffectNames()
		if q.Effects == nil {
			q.Effects = []string{}
		}
	}
	b, err := json.Marshal(q)
	if err != nil {
		return a, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dead != nil {
		return a, r.dead
	}
	stop := func(err error) (modwire.Answer, error) {
		r.dead = fmt.Errorf("it stopped (%v), and is not asked again until susynth is started again", err)
		r.rt.Close(context.Background())
		return a, r.dead
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.wait)
	defer cancel()
	got, err := r.alloc.Call(ctx, uint64(len(b)))
	if err != nil {
		return stop(err)
	}
	if !r.mod.Memory().Write(uint32(got[0]), b) {
		return stop(errors.New("it gave no room for the question"))
	}
	got, err = r.call.Call(ctx, got[0], uint64(len(b)))
	if err != nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("no answer in %v", r.wait)
		}
		return stop(err)
	}
	at, size := uint32(got[0]>>32), uint32(got[0])
	if size > maxAnswer {
		return stop(errors.New("its answer is too large"))
	}
	out, ok := r.mod.Memory().Read(at, size)
	if !ok {
		return stop(errors.New("its answer is not in its memory"))
	}
	out = slices.Clone(out) // the memory is the reader's, and changes
	if _, err := r.free.Call(ctx, uint64(at)); err != nil {
		return stop(err)
	}
	if err := json.Unmarshal(out, &a); err != nil {
		return stop(fmt.Errorf("its answer is not read: %v", err))
	}
	if a.Error != "" {
		return a, errors.New(plainText(a.Error))
	}
	return a, nil
}

// plainText is what a reader says, kept to one line of plain characters
// of a bounded length: it is shown in a terminal.
func plainText(s string) string {
	var b strings.Builder
	n := 0
	for _, c := range s {
		if n == maxText {
			b.WriteRune('…')
			break
		}
		switch {
		case c == '\n' || c == '\t':
			c = ' '
		case !unicode.IsPrint(c):
			continue
		}
		b.WriteRune(c)
		n++
	}
	return b.String()
}

// describe checks what a reader says of itself against its module's
// manifest, and gives it with its words kept plain.
func describe(d lang.Description, m modules.Manifest) (lang.Description, error) {
	switch {
	case d.Name != m.Name:
		return d, fmt.Errorf("it calls itself %q, and its module %s", plainText(d.Name), m.Name)
	case d.Kind != lang.Sound && d.Kind != lang.Notes:
		return d, fmt.Errorf("it is neither a language of sound nor of notes (%q)", plainText(string(d.Kind)))
	case len(d.Extensions) == 0:
		return d, errors.New("it names no file ending")
	case d.CommentMark == "" || len(d.CommentMark) > 4 || plainText(d.CommentMark) != d.CommentMark || strings.ContainsAny(d.CommentMark, " \t"):
		return d, errors.New("it has no mark for a comment, or one that is not a few plain characters")
	case d.PartWord == "" || len(d.PartWord) > 24 || plainText(d.PartWord) != d.PartWord || strings.ContainsAny(d.PartWord, " \t"):
		return d, errors.New("it has no word for a part, or one that is not a plain word")
	case len(d.Title) > 40 || plainText(d.Title) != d.Title || strings.ContainsAny(d.Title, "\t\n"):
		return d, errors.New("its name for a person is not a few plain words")
	case len(d.NotesWord) > 24 || plainText(d.NotesWord) != d.NotesWord || strings.ContainsAny(d.NotesWord, " \t"):
		return d, errors.New("its word for where notes are written is not a plain word")
	case !(d.MinTempo > 0 && d.MaxTempo >= d.MinTempo && d.MaxTempo <= 100000):
		return d, errors.New("the tempos it plays are not a range")
	case len(d.Words) > 5000 || len(d.Cannot) > 200 || len(d.Versions) > 200 || len(d.Groups) > 200:
		return d, errors.New("it says more of itself than is read")
	}
	for _, e := range d.Extensions {
		if !slices.Contains(m.Extensions, e) {
			return d, fmt.Errorf("it reads %s files, which its module does not say", plainText(e))
		}
	}
	d.Version = plainText(d.Version)
	d.Extensions, d.Versions, d.Cannot = slices.Clone(d.Extensions), slices.Clone(d.Versions), slices.Clone(d.Cannot)
	d.Words = slices.Clone(d.Words)
	for i := range d.Versions {
		d.Versions[i] = plainText(d.Versions[i])
	}
	for i := range d.Cannot {
		d.Cannot[i] = plainText(d.Cannot[i])
	}
	for i, g := range d.Groups {
		d.Groups[i] = lang.Group{Name: plainText(g.Name), About: plainText(g.About)}
	}
	for i, w := range d.Words {
		d.Words[i] = lang.Word{Text: plainText(w.Text), Group: plainText(w.Group), About: plainText(w.About)}
	}
	return d, nil
}

// Describe is what the reader said of itself when it was opened.
func (r *Reader) Describe() lang.Description {
	d := r.desc
	d.Extensions, d.Versions, d.Cannot, d.Words = slices.Clone(d.Extensions), slices.Clone(d.Versions), slices.Clone(d.Cannot), slices.Clone(d.Words)
	return d
}

// stopped is what is said of a set whose reader gives no answer.
func (r *Reader) stopped(err error) lang.Mistake {
	return lang.Mistake{Text: "the " + r.name + " module's reader gave no answer: " + err.Error()}
}

// lines is how many lines code has.
func lines(code string) int { return strings.Count(code, "\n") + 1 }

// mistakes are a reader's mistakes that are in the text: each on a line
// it has (or on none: the whole set), its words kept plain.
func mistakes(ms []lang.Mistake, n int) []lang.Mistake { return mistakesIn(ms, n, nil) }

// mistakesIn is mistakes, with the characters each is at held to its
// line where the text's lines are given: a mistake that points past the
// end of its line, or backwards, or at characters of no line, is kept as
// one on the whole line.
func mistakesIn(ms []lang.Mistake, n int, text []string) []lang.Mistake {
	var out []lang.Mistake
	for _, m := range ms {
		if m.Line < 0 || m.Line > n || m.From < 0 || m.To < 0 {
			continue
		}
		if text != nil && (m.From != 0 || m.To != 0) {
			width := 0
			if m.Line >= 1 && m.Line <= len(text) {
				width = utf8.RuneCountInString(text[m.Line-1])
			}
			if m.Line == 0 || m.From > width || m.To > width || (m.To != 0 && m.To < m.From) {
				m.From, m.To = 0, 0
			}
		}
		m.Text = plainText(m.Text)
		out = append(out, m)
	}
	return out
}

// reading is what is kept of what a reader said of code: only what can be
// so. A tempo is one the language plays (d's MinTempo to MaxTempo), or
// none; a part, a comment and a mistake are on lines the text has; a
// sample is named once, in plain characters.
func reading(got lang.Reading, code string, d lang.Description) lang.Reading {
	text := strings.Split(code, "\n")
	n := len(text)
	out := lang.Reading{Input: got.Input, Mistakes: mistakesIn(got.Mistakes, n, text)}
	if got.Tempo >= d.MinTempo && got.Tempo <= d.MaxTempo && got.Tempo > 0 && got.Tempo <= 100000 {
		out.Tempo = got.Tempo
	}
	for _, p := range got.Parts {
		if p.First < 1 || p.Last < p.First || p.Last > n || p.Name == "" || plainText(p.Name) != p.Name {
			continue
		}
		out.Parts = append(out.Parts, p)
	}
	for _, c := range got.Comments {
		if c.Line < 1 || c.Line > n {
			continue
		}
		out.Comments = append(out.Comments, c)
	}
	for _, s := range got.Samples {
		if s != "" && plainText(s) == s && !slices.Contains(out.Samples, s) {
			out.Samples = append(out.Samples, s)
		}
	}
	return out
}

// Read is the reader's reading of code. It never fails: a reader that
// gives no answer gives a reading with that one mistake in it. The last
// few readings are kept, since a reader gives the same answer for the same
// text: one asked for again is not asked of the module.
func (r *Reader) Read(code string) lang.Reading {
	if got, ok := r.recall(code); ok {
		return got
	}
	a, err := r.ask(modwire.Question{Ask: modwire.AskRead, Code: code})
	if err != nil || a.Reading == nil {
		if err == nil {
			err = errors.New("it gave no reading")
		}
		return lang.Reading{Mistakes: []lang.Mistake{r.stopped(err)}}
	}
	out := reading(*a.Reading, code, r.desc)
	// only an answer is kept: a reader that gave none is asked again
	r.keep(code, out)
	return out
}

// checked is one of the three lists a Checker gives.
func (r *Reader) checked(ask, code string) []lang.Mistake {
	a, err := r.ask(modwire.Question{Ask: ask, Code: code})
	if err != nil {
		return []lang.Mistake{r.stopped(err)}
	}
	return mistakes(a.Mistakes, lines(code))
}

// checker is a Reader that answers lang.Checker.
type checker struct{ *Reader }

func (c checker) Mistakes(code string) []lang.Mistake { return c.checked(modwire.AskMistakes, code) }
func (c checker) Hints(code string) []lang.Mistake    { return c.checked(modwire.AskHints, code) }
func (c checker) Aimless(code string) []lang.Mistake  { return c.checked(modwire.AskAimless, code) }

// writer is a Reader that answers lang.PartWriter.
type writer struct{ *Reader }

func (w writer) PartNotes(code, part string) (score.Part, error) {
	a, err := w.ask(modwire.Question{Ask: modwire.AskPartNotes, Code: code, Part: part})
	if err != nil {
		return score.Part{}, err
	}
	if a.Notes == nil {
		return score.Part{}, errors.New("the reader gave no notes")
	}
	return *a.Notes, nil
}

func (w writer) WritePart(code, part string, notes score.Part) ([]lang.Edit, error) {
	a, err := w.ask(modwire.Question{Ask: modwire.AskWritePart, Code: code, Part: part, Notes: &notes})
	if err != nil {
		return nil, err
	}
	// edits that do not fit the text are the reader's error, found here
	// and not where they are applied
	if _, err := lang.Apply(code, a.Edits); err != nil {
		return nil, fmt.Errorf("the %s module's reader gave a change that does not fit the set: %v", w.name, err)
	}
	return a.Edits, nil
}

type (
	checkerWriter struct {
		checker
		writer
	}
)

func (cw checkerWriter) Describe() lang.Description { return cw.checker.Describe() }
func (cw checkerWriter) Read(c string) lang.Reading { return cw.checker.Read(c) }
func (cw checkerWriter) Abilities() []any           { return cw.checker.Abilities() }

// Lang is the reader as the program asks a language: a lang.Reader that
// is also a lang.Checker or a lang.PartWriter where the module's reader
// answers those. Every ability the reader answers, those two and the
// rest, is among its Abilities, where lang.As finds it.
func (r *Reader) Lang() lang.Reader {
	check, write := slices.Contains(r.can, modwire.CanCheck), slices.Contains(r.can, modwire.CanWrite)
	switch {
	case check && write:
		return checkerWriter{checker{r}, writer{r}}
	case check:
		return checker{r}
	case write:
		return writer{r}
	}
	return r
}
