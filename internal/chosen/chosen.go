// Package chosen is the language of the sets susynth reads and plays.
//
// susynth has no language of its own: a language is a module that is
// added (susynth modules add). The one chosen is Glicol's: it reads the
// sets, answers every ability, makes a set ready for its engine, runs a
// set's JavaScript, and its engine file plays. If the module is not
// added, or is not the files it says it is, there is no language (Why):
// susynth says so, and what to add, and plays nothing.
//
// The environment variable SUSYNTH_GLICOL says which Glicol module:
// unset or "module", the one that was added.
// "module:FOLDER" is the same with the module in FOLDER (the folder that
// holds its module.json), not the one that was added: for a test, which
// has a modules folder of its own.
//
// The editor, the commands and the sequencer each ask here once, as they
// start (their lang.go).
//
// Other languages may have been added beside it. They are on the shelf
// (For, All), by their files' endings.
package chosen

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/glicolrun"
	"github.com/CurtisD4q/susynth/internal/modengine"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Env says which Glicol module: unset or "module", the one that was
// added; "module:FOLDER", the one in that folder.
const Env = "SUSYNTH_GLICOL"

// Seed, where a test sets it, is where the random numbers of a set's
// JavaScript begin when the module runs it; nil: a new one each run.
var Seed func() int64

// Start, where a test sets it, is how long the module's reader may take
// to load (0: a minute, as any module's reader). The tests are run with
// the race detector, on machines that do much else at once, where
// compiling the reader the first time can take longer than a person
// would wait.
var Start time.Duration

// Name is the module that is the language.
const Name = "glicol"

var (
	once   sync.Once
	run    runner.Runner
	reader lang.Reader
	module bool
	why    error // why there is no language (Why)

	watchMu sync.Mutex
	watches = map[string]*modules.Watch{} // of each language that was loaded, by its module's name
	noted   []string                      // what was said of the languages' helpers, and not yet asked for
)

// watching has Notes tell of what becomes of m, whose file role reads its sets
// and is loaded.
func watching(m modules.Module, role string) {
	watchMu.Lock()
	defer watchMu.Unlock()
	watches[m.Name] = modules.NewWatch(m, role)
}

// note keeps something said of a language's helper for Notes: the last few.
func note(text string) {
	watchMu.Lock()
	defer watchMu.Unlock()
	if noted = append(noted, text); len(noted) > 8 {
		noted = noted[1:]
	}
}

// Notes is what to say of the languages' modules since it was last asked:
// that another has been put in the place of one, or it was removed, while
// it is in use; and that the helper of one stopped.
func Notes() (said []string) {
	watchMu.Lock()
	defer watchMu.Unlock()
	said, noted = noted, nil
	for _, name := range slices.Sorted(maps.Keys(watches)) {
		if s := watches[name].Changed(); s != "" {
			said = append(said, s)
		}
	}
	return said
}

func choose() {
	from := os.Getenv(Env)
	folder, in := strings.CutPrefix(from, "module:")
	switch {
	case from == "" || from == "module" || in && folder != "":
		var r runner.Runner
		var err error
		if in {
			if Start == 0 { // for tests: see Start
				Start = 10 * time.Minute
			}
			r, err = FromFolder(folder, paths.CacheDir())
		} else {
			r, err = FromModule(modules.Dir(), paths.CacheDir())
		}
		if err != nil && !in {
			why = err
			reader, run = none{err}, noRunner(err)
			return
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "susynth: %s is module, and the %s module cannot be used: %v\n", Env, Name, err)
			os.Exit(2)
		}
		reader, run, module = r.Reader(), r, true
	default:
		fmt.Fprintf(os.Stderr, "susynth: %s is %q: it can be module, or module:FOLDER\n", Env, from)
		os.Exit(2)
	}
}

// Reader is the language of the sets: its reader, with every ability it
// answers (lang.As).
func Reader() lang.Reader {
	once.Do(choose)
	return reader
}

// Runner is that language as the sequencer runs it.
func Runner() runner.Runner {
	once.Do(choose)
	return run
}

// Asked reports whether the language is to be an added module's: then
// adding the module is what gives susynth its language.
func Asked() bool { from := os.Getenv(Env); return from == "" || from == "module" }

// Module reports whether the language is the added module's, and nothing
// of it the program's own.
func Module() bool {
	once.Do(choose)
	return module
}

// FromModule is the Glicol module among those added to dir, as the
// sequencer runs a language: its reader, the road from a set to the code
// its engine is given, what runs a set's JavaScript, and its engine file.
// cache is a folder for the module's files compiled to machine code ("":
// none).
func FromModule(dir, cache string) (runner.Runner, error) {
	// every file of the module is read to check it, which takes a while:
	// its reader is got ready beside that, and run when it has passed
	coming := soon(filepath.Join(dir, Name), cache)
	defer coming.Drop()
	m, err := modengine.Find(dir, Name)
	if err != nil {
		return nil, err
	}
	return from(m, cache, coming)
}

// FromFolder is FromModule of the module in a folder of its own.
func FromFolder(folder, cache string) (runner.Runner, error) {
	coming := soon(folder, cache)
	defer coming.Drop()
	m, err := modules.Read(folder)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: %w", folder, err)
	case m.Name != Name:
		return nil, fmt.Errorf("%s holds the %s module", folder, m.Name)
	case !modengine.Has(m):
		return nil, fmt.Errorf("the %s module names no engine file", m.Name)
	}
	return from(m, cache, coming)
}

func soon(folder, cache string) *modhost.Coming {
	return modhost.Soon(folder, modhost.Options{CacheDir: cache, Start: Start})
}

// from is the language of m, which has been checked this moment.
func from(m modules.Module, cache string, coming *modhost.Coming) (runner.Runner, error) {
	r, err := modhost.Open(context.Background(), m, modhost.Options{CacheDir: cache, Start: Start, Checked: true, Coming: coming})
	if err != nil {
		return nil, err
	}
	l := r.Lang()
	conductor, ok := lang.As[lang.Conductor](l)
	if !ok {
		r.Close()
		return nil, fmt.Errorf("the %s module's reader does not say how its sets are made ready for its engine: it is a reader only", m.Name)
	}
	d := l.Describe()
	watching(m, "reader")
	plays := glicolrun.EngineFrom(l, func(version string) ([]byte, error) {
		return modengine.Load(m, modengine.Role(version, d.Version))
	}, func(version, cache string) string {
		return wasmcache.For(cache, m.Dir, m.Files[modengine.Role(version, d.Version)].SHA256)
	})
	x := &expander{m: m, cache: cache}
	x.load = x.loaded
	return runner.Conducted(runner.Conduct{
		Reader: l, Conductor: conductor, Expander: x.get, Engine: plays, Refused: glicolrun.Refused,
		Seed: func() int64 {
			if Seed != nil {
				return Seed()
			}
			return int64(rand.Uint64()) // by chance, anew each time a set's JavaScript is run
		},
	}), nil
}

// expanderStart is how long the expander may take to load.
const expanderStart = 10 * time.Minute

// expander is the module's file that runs a set's own programs. It is opened when a set first
// has any, and kept for the next. While it runs one, another is opened for who asks meanwhile: no
// program waits for one that does not end. That is stopped with the file that ran it, and is not
// run again for a while: a set is looked at more than once.
type expander struct {
	m     modules.Module
	cache string
	mu    sync.Mutex
	idle  *opened
	ready bool // it has been opened before: it is compiled
	// coming is the opening that is under way, if one is, and load opens the file (loaded; a test has its own).
	coming *opening
	load   func() (*opened, error)
	ended  []endless
}

// opened is the file as it is open.
type opened struct {
	r interface { // a modhost.Reader
		Stopped() error
		Close() error
	}
	x lang.Expander
}

// opening is an opening of the file: done is closed when it is over, and err is why it could not be.
type opening struct {
	done chan struct{}
	err  error
}

// endless is a set whose programs had to be stopped, and what was said of it.
type endless struct {
	set  [sha256.Size]byte
	at   time.Time
	said lang.Expanded
}

const (
	mostEndless = 8
	sameEndless = time.Minute // the computer may have been busy, and not the set at fault
)

func (x *expander) get() (lang.Expander, error) {
	if _, has := x.m.Files["expander"]; !has {
		return nil, fmt.Errorf("the %s module has nothing to run it with", x.m.Name)
	}
	return x, nil
}

// open gives the file as it is open: the one that is idle, or a new one. It is opened once at a time, and whoever
// asks meanwhile waits for that: the first time it is compiled, which takes half a minute and some 150 MB. Where ctx ends
// first there is none.
func (x *expander) open(ctx context.Context) (*opened, error) {
	for {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		x.mu.Lock()
		if o := x.idle; o != nil {
			x.idle = nil
			x.mu.Unlock()
			return o, nil
		}
		c := x.coming
		if c == nil {
			c = &opening{done: make(chan struct{})}
			x.coming = c
			go x.bring(c)
		}
		x.mu.Unlock()
		select {
		case <-c.done:
			if c.err != nil {
				return nil, c.err
			}
		case <-ctx.Done():
		}
	}
}

// bring opens the file, and leaves it for the first who asks.
func (x *expander) bring(c *opening) {
	o, err := x.load()
	x.mu.Lock()
	defer x.mu.Unlock()
	c.err, x.coming = err, nil
	if err == nil {
		x.ready = true
		if x.idle == nil {
			x.idle = o
		} else { // one that ran a program meanwhile is back
			go o.r.Close()
		}
	}
	close(c.done)
}

// loaded opens the file.
func (x *expander) loaded() (*opened, error) {
	// it is large (a JavaScript engine): the first time, before it is
	// kept compiled, it may take a while on a slow machine
	r, err := modhost.OpenRole(context.Background(), x.m, "expander", modhost.Options{CacheDir: x.cache, Start: expanderStart})
	if err != nil {
		return nil, err
	}
	got, ok := lang.As[lang.Expander](r)
	if !ok {
		r.Close()
		return nil, fmt.Errorf("the %s module's expander does not run a set's programs", x.m.Name)
	}
	return &opened{r, got}, nil
}

// Ready reports whether it has been open: the first time after the module was added it is compiled, which
// can take half a minute (runner.ProgramsReady).
func (x *expander) Ready() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.ready
}

// Expand is lang.Expander.
func (x *expander) Expand(code string, samples []string, seed int64) lang.Expanded {
	return x.ExpandUntil(context.Background(), code, samples, seed)
}

// ExpandUntil is Expand, stopped where ctx ends first (runner.StoppedExpander).
func (x *expander) ExpandUntil(ctx context.Context, code string, samples []string, seed int64) lang.Expanded {
	set := sha256.Sum256([]byte(code))
	x.mu.Lock()
	x.ended = slices.DeleteFunc(x.ended, func(e endless) bool { return time.Since(e.at) > sameEndless })
	i := slices.IndexFunc(x.ended, func(e endless) bool { return e.set == set })
	if i >= 0 {
		defer x.mu.Unlock()
		return x.ended[i].said
	}
	x.mu.Unlock()
	fail := func(why error) lang.Expanded {
		return lang.Expanded{Code: code, Said: []lang.ExpandSaid{{Warn: true, Text: "the set's own program is not run: " + why.Error()}}}
	}
	o, err := x.open(ctx)
	if err != nil {
		return fail(err)
	}
	stop := context.AfterFunc(ctx, func() { o.r.Close() }) // which ends what it is at
	got := o.x.Expand(code, samples, seed)
	if !stop() { // ctx ended, and it with it
		return fail(context.Cause(ctx))
	}
	x.mu.Lock()
	keep := o.r.Stopped() == nil && x.idle == nil
	if keep {
		x.idle = o
	} else if o.r.Stopped() != nil {
		if x.ended = append(x.ended, endless{set, time.Now(), got}); len(x.ended) > mostEndless {
			x.ended = x.ended[1:]
		}
	}
	x.mu.Unlock()
	if !keep {
		o.r.Close()
	}
	return got
}
