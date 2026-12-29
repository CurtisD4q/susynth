package chosen

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/langhost"
	"github.com/CurtisD4q/susynth/internal/modengine"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/voicehost"
	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// The shelf: every language there is a module for, each found by its
// files' ending. Which there are is read from the modules' manifests; a
// module is loaded when it is first asked something, and kept.
//
// The main one is Glicol's (Name): it is what Reader and Runner give, and
// what a set is in whose ending no module says is its own.

// A Language is one on the shelf.
type Language struct {
	Name       string
	Extensions []string // its files' endings, each with its dot
	Main       bool     // it is what Reader and Runner give

	mod    modules.Module
	mu     sync.Mutex // held as it is loaded
	done   bool       // it has been
	reader lang.Reader
	run    runner.Runner
	loaded atomic.Bool     // load is done, well or not
	asked  atomic.Bool     // it was loaded, and can be asked
	why    error           // why it cannot be asked anything
	cannot error           // why it can be read and not played
	host   *langhost.Host  // its module's helper, where that is the language
	voices *voicehost.Host // and where it sounds the language's notes
}

var (
	shelfMu sync.Mutex
	kept    = map[string]*Language{} // by the module's folder
)

var shelved []*Language // Shelve's

// Shelve puts a language on the shelf that is in the program and no module,
// until the function it gives is called: for tests.
func Shelve(name string, endings []string, r runner.Runner) (off func()) {
	l := &Language{Name: name, Extensions: endings, reader: r.Reader(), run: r}
	l.done = true
	l.asked.Store(true)
	l.loaded.Store(true)
	shelfMu.Lock()
	defer shelfMu.Unlock()
	shelved = append(shelved, l)
	return func() {
		shelfMu.Lock()
		defer shelfMu.Unlock()
		shelved = slices.DeleteFunc(shelved, func(x *Language) bool { return x == l })
	}
}

// All are the languages there are: the main one, if its module is there,
// and the others by name. One whose module is taken away after it was asked
// something is there until susynth is closed, for a set in it may be open.
// It loads none.
func All() []*Language {
	shelfMu.Lock()
	defer shelfMu.Unlock()
	var all []*Language
	put := func(m modules.Module, main bool) {
		l := kept[m.Dir]
		if l == nil {
			l = &Language{Name: m.Name, Extensions: m.Extensions, Main: main, mod: m}
			kept[m.Dir] = l
		}
		all = append(all, l)
	}
	folder, in := strings.CutPrefix(os.Getenv(Env), "module:")
	own, named := manifests(folder, in)
	if own != nil {
		put(*own, true)
	}
	for _, f := range named {
		if f.Err == nil && f.IsLanguage() && !(in && f.Name == Name) {
			put(f.Module, f.Name == Name)
		}
	}
	all = append(all, shelved...)
	for _, l := range kept {
		if l.asked.Load() && !l.Main && !slices.Contains(all, l) && filepath.Dir(l.mod.Dir) == filepath.Clean(modules.Dir()) {
			all = append(all, l)
		}
	}
	slices.SortStableFunc(all, func(a, b *Language) int {
		switch {
		case a.Main && !b.Main:
			return -1
		case b.Main && !a.Main:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return all
}

// The manifests as they were last read, and what they were read from (seen):
// a file's language is asked for at every name in a folder, and reading every
// manifest for each took a tenth of a second for a folder of 3,000 files.
var (
	seen       string
	seenOwn    *modules.Module
	seenModule []modules.Found
)

// manifests are the manifest of the module in folder, if in says there is
// one, and those of the modules that are added. They are read again when a
// module has come or gone, or a manifest is another file than it was.
// shelfMu is held.
func manifests(folder string, in bool) (own *modules.Module, named []modules.Found) {
	dir := modules.Dir()
	var now strings.Builder
	stamp := func(module string) {
		now.WriteString(module)
		if st, err := os.Stat(filepath.Join(module, modules.ManifestFile)); err == nil {
			fmt.Fprintf(&now, "\x00%d\x00%d", st.ModTime().UnixNano(), st.Size())
		}
		now.WriteByte('\n')
	}
	if in {
		stamp(folder)
	}
	now.WriteString(dir + "\n")
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			stamp(filepath.Join(dir, e.Name()))
		}
	}
	if s := now.String(); s != seen || seen == "" {
		seen, seenOwn = s, nil
		if in {
			if m, err := modules.ReadManifest(folder); err == nil {
				seenOwn = &m
			}
		}
		seenModule = modules.Named(dir)
	}
	return seenOwn, seenModule
}

// For is the language of the set in file, by the file's ending; nil where
// no language says the ending is its own. Where two do, the main one has
// it, or the first by name.
func For(file string) *Language {
	ext := filepath.Ext(file)
	for _, l := range All() {
		if ext != "" && has(l.Extensions, ext) {
			return l
		}
	}
	return nil
}

// has says whether ext is one of a language's endings, in small letters or not:
// b.RB is a Sonic Pi set as b.rb is.
func has(endings []string, ext string) bool {
	return slices.ContainsFunc(endings, func(e string) bool { return strings.EqualFold(e, ext) })
}

// Called is the language called name, or an error that says which there
// are.
func Called(name string) (*Language, error) {
	var names []string
	for _, l := range All() {
		if l.Name == name {
			return l, nil
		}
		names = append(names, l.Name)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("there is no language called %s: none has been added", name)
	}
	return nil, fmt.Errorf("there is no language called %s: there is %s", name, strings.Join(names, ", "))
}

func (l *Language) load() {
	if l.Main {
		l.reader, l.run, l.why = Reader(), Runner(), Why()
		return
	}
	fail := func(err error) { l.why = fmt.Errorf("the %s module cannot be used: %w", l.Name, err) }
	m, err := modules.Read(l.mod.Dir) // every file of it is held to its sum
	if err != nil {
		fail(err)
		return
	}
	if m.Kind == modules.KindBoth {
		if err := l.beside(m); err != nil {
			fail(err)
		}
		return
	}
	if modengine.Has(m) {
		if l.run, err = from(m, paths.CacheDir(), nil); err != nil {
			fail(err)
			return
		}
		l.reader = l.run.Reader()
		return
	}
	open := func(o modhost.Options) (*modhost.Reader, error) {
		o.CacheDir, o.Start, o.Checked = paths.CacheDir(), Start, true
		return modhost.Open(context.Background(), m, o)
	}
	r, err := open(modhost.Options{})
	if err != nil {
		fail(err)
		return
	}
	l.reader = r.Lang()
	watching(m, "reader")
	l.play(r, nil, open)
}

// answers is how long a language that plays has to answer a question.
const answers = 2 * time.Second

// lasts is how long a copy of it that plays is let go on with a question. It is
// longer than answers, so that it is always the player that has waited in vain, and
// says so: with the two alike either could come first, each with its own words.
const lasts = answers + time.Second

// beside has the language be the one m runs in its helper: one copy of it reads
// for the editor, and one more is opened for each set that plays. Its notes are
// played by the module's voices, where it says it has them, and the program's
// where it does not.
func (l *Language) beside(m modules.Module) error {
	h := langhost.Of(m, note)
	r, err := modhost.OpenBeside(m, h, modhost.Options{CacheDir: paths.CacheDir(), Start: Start})
	if err != nil {
		h.Close()
		return err
	}
	l.host, l.reader = h, r.Lang()
	watching(m, modules.HelperRole(runtime.GOOS, runtime.GOARCH))
	var sound func(lang.Options) (ahead.Source, error)
	if m.Voices { // in one more helper, which is started when a set first plays
		l.voices = voicehost.Of(m, note)
		sound = l.voices.Open
	}
	l.play(r, sound, func(o modhost.Options) (*modhost.Reader, error) {
		o.CacheDir, o.Start = paths.CacheDir(), Start
		return modhost.OpenBeside(m, h, o)
	})
	return nil
}

// play has the language's sets be played by the notes it gives, if r, which reads for the
// editor, says that it gives any: open opens one more copy of it for each set that plays, in the
// sandbox or the module's helper. sound opens the module's voices; nil: susynth's own play them.
func (l *Language) play(r *modhost.Reader, sound func(lang.Options) (ahead.Source, error), open func(modhost.Options) (*modhost.Reader, error)) {
	if _, err := modhost.Notes(r); err != nil {
		l.cannot = fmt.Errorf("%w: its sets can be read, and not played", err)
		return
	}
	l.run = ahead.Runner(l.reader, func() (lang.NotePlayer, io.Closer, error) {
		r, err := open(modhost.Options{Answer: lasts, Once: true})
		if err != nil {
			return nil, nil, err
		}
		np, err := modhost.Notes(r)
		if err != nil {
			r.Close()
			return nil, nil, err
		}
		return np, r, nil
	}, ahead.Options{Limit: answers, Samples: samplesNow, SamplesAre: synth.SamplesRead, Lengths: synth.SampleLengths, Sound: sound})
}

// samplesNow are the names of the samples there are as a set is run: with those that were put in the samples
// folder since, and without those that were taken out of it.
func samplesNow() []string {
	synth.LookAtFolder()
	return synth.SampleNames()
}

// Loaded says whether Reader answers at once. The first time it may take
// seconds, for a large language's reader is compiled then.
func (l *Language) Loaded() bool { return l.Main || l.loaded.Load() }

// Compile has the files of the language module m compiled for this computer
// and kept, so that the first set in it waits for nothing: its reader, and
// its engine where it has one. m may have been added this moment. Nothing
// of it is left loaded.
func Compile(m modules.Module) error {
	l := &Language{Name: m.Name, mod: m}
	r, err := l.Reader()
	if err != nil {
		return err
	}
	if c, ok := r.(interface{ Close() error }); ok {
		defer c.Close()
	}
	if l.host != nil {
		defer l.host.Close()
	}
	if l.voices != nil {
		defer l.voices.Close()
	}
	run, err := l.Runner()
	if err != nil {
		return wasmcache.Lost() // it has no engine: it is read, and not played
	}
	vm, err := run.Engine().Start(lang.Options{Version: run.VersionOf(""), SampleRate: engine.SampleRate, CacheDir: paths.CacheDir()})
	if err != nil {
		return err
	}
	vm.Close()
	return wasmcache.Lost()
}

// Reader is the language's reader, with every ability it answers.
func (l *Language) Reader() (lang.Reader, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.once()
	l.asked.Store(l.why == nil)
	l.loaded.Store(l.done)
	return l.reader, l.why
}

// once loads it, if it has not been. One that was only too slow, on a computer with much
// else to do, is loaded again the next time it is asked for. mu is held.
func (l *Language) once() {
	if l.done {
		return
	}
	l.why, l.cannot = nil, nil
	l.load()
	l.done = !errors.Is(l.why, modhost.ErrSlow)
}

// Runner is the language as the sequencer runs it; an error for one that
// can only be read.
func (l *Language) Runner() (runner.Runner, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.once()
	if l.why != nil {
		return nil, l.why
	}
	return l.run, l.cannot
}
