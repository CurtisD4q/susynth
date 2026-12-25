// Package chosen is the language of the sets susynth reads and plays,
// and the one switch that says where it comes from.
//
// Glicol is compiled into the program, and that is what plays unless the
// switch says otherwise. With the environment variable SUSYNTH_GLICOL set
// to "module", nothing of the Glicol compiled in is asked: the added
// Glicol module (susynth modules add) reads the sets, answers every
// ability, makes a set ready for its engine, runs a set's JavaScript, and
// its engine file plays. (Its samples are the module's either way.) If
// the module is not added, or is not the files it says it is, there is no
// language (Why): susynth says so, and what to add, and plays nothing. It
// does not fall back.
//
// "module:FOLDER" is the same with the module in FOLDER (the folder that
// holds its module.json), not the one that was added: for a test, which
// has a modules folder of its own.
//
// The editor, the commands and the sequencer each ask here once, as they
// start (their lang.go).
package chosen

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/glicolrun"
	"github.com/CurtisD4q/susynth/internal/modengine"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Env is the switch: unset or "built-in", the Glicol compiled in;
// "module", the added Glicol module for everything; "module:FOLDER", the
// Glicol module in that folder.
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

// Name is the module the switch asks for.
const Name = "glicol"

var (
	once   sync.Once
	reader lang.Reader   = glicol.Lang
	run    runner.Runner = glicolrun.Runner
	module bool
	why    error // why there is no language (Why)
)

func choose() {
	from := os.Getenv(Env)
	folder, in := strings.CutPrefix(from, "module:")
	switch {
	case from == "" || from == "built-in":
	case from == "module" || in && folder != "":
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
			reader, run = none{err}, noRunner{none: none{err}}
			return
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "susynth: %s is module, and the %s module cannot be used: %v\n", Env, Name, err)
			os.Exit(2)
		}
		reader, run, module = r.Reader(), r, true
	default:
		fmt.Fprintf(os.Stderr, "susynth: %s is %q: built-in, module or module:FOLDER\n", Env, from)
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
func Asked() bool { return os.Getenv(Env) == "module" }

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
	m, err := modengine.Find(dir, Name)
	if err != nil {
		return nil, err
	}
	return from(m, cache)
}

// FromFolder is FromModule of the module in a folder of its own.
func FromFolder(folder, cache string) (runner.Runner, error) {
	m, err := modules.Read(folder)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: %w", folder, err)
	case m.Name != Name:
		return nil, fmt.Errorf("%s holds the %s module", folder, m.Name)
	case !modengine.Has(m):
		return nil, fmt.Errorf("the %s module names no engine file", m.Name)
	}
	return from(m, cache)
}

func from(m modules.Module, cache string) (runner.Runner, error) {
	r, err := modhost.Open(context.Background(), m, modhost.Options{CacheDir: cache, Start: Start})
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
	plays := glicolrun.EngineFrom(func(version string) ([]byte, error) {
		return modengine.Load(m, modengine.Role(version, d.Version))
	})
	if namer, ok := lang.As[lang.DrumNamer](l); ok {
		plays = glicolrun.WithDrums(plays, namer.DrumNames())
	}
	x := &expander{m: m, cache: cache}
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

// expander is the module's file that runs a set's own programs, opened
// when a set first has any, and again if it has stopped (a program that
// does not end is stopped with the file that ran it).
type expander struct {
	m     modules.Module
	cache string
	mu    sync.Mutex
	r     *modhost.Reader
}

func (x *expander) get() (lang.Expander, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.r != nil && x.r.Stopped() != nil {
		x.r.Close()
		x.r = nil
	}
	if x.r == nil {
		if _, has := x.m.Files["expander"]; !has {
			return nil, fmt.Errorf("the %s module has nothing to run it with", x.m.Name)
		}
		// it is large (a JavaScript engine): the first time, before it is
		// kept compiled, it may take a while on a slow machine
		r, err := modhost.OpenRole(context.Background(), x.m, "expander", modhost.Options{CacheDir: x.cache, Start: expanderStart})
		if err != nil {
			return nil, err
		}
		x.r = r
	}
	got, ok := lang.As[lang.Expander](x.r)
	if !ok {
		return nil, fmt.Errorf("the %s module's expander does not run a set's programs", x.m.Name)
	}
	return got, nil
}
