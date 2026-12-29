package fxhost

import (
	"runtime"
	"strings"
	"sync"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/fx"
)

// Modules is the effects of the modules a person has added: a source
// (fx.Source) that starts each effects module's helper for this system
// the first time an effect is asked for, and not before, so that a
// command that plays nothing starts no program.
type Modules struct {
	dir func() string

	once   sync.Once
	src    fx.Source
	hosts  []*Host
	mu     sync.Mutex
	uses   []*use
	notes  []string
	broken []string
}

// use is a helper that was started, and its program as it was then.
type use struct {
	*modules.Watch
	h   *Host
	gen uint32 // the host's, when the program was last known
}

// changed is what to say of a helper whose program has been replaced: it
// goes on, since the sound must not stop. One that stopped by itself was
// started again with the program that is there now.
func (u *use) changed() string {
	if gen := u.h.gen.Load(); gen != u.gen {
		u.gen = gen
		u.Again()
	}
	return u.Changed()
}

// FromModules is the effects of the modules in the folder dir gives.
func FromModules(dir func() string) *Modules { return &Modules{dir: dir} }

func (m *Modules) note(_ bool, text string) {
	m.mu.Lock()
	m.notes = append(m.notes, text)
	m.mu.Unlock()
}

// fail notes that an added module's effects are not here, and keeps it:
// a set that asks for an effect is told so for as long as that is so.
func (m *Modules) fail(text string) {
	m.note(true, text)
	m.mu.Lock()
	m.broken = append(m.broken, text)
	m.mu.Unlock()
}

// Broken is why each added effects module whose effects are not here has
// none: its program is not the one it names, is not for this kind of
// computer, or would not start. Asking starts the helpers, once.
func (m *Modules) Broken() []string {
	m.open()
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.broken...)
}

// Notes are what has been said of the modules' helpers since Notes was
// last asked: one that has no program for this system, one that would
// not start, one that stopped, and one that goes on though its module has
// been replaced or removed.
func (m *Modules) Notes() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.notes
	m.notes = nil
	for _, u := range m.uses {
		if said := u.changed(); said != "" {
			out = append(out, said)
		}
	}
	return out
}

// open starts the helpers, once.
func (m *Modules) open() fx.Source {
	m.once.Do(func() {
		var sources []fx.Source
		// by their manifests first: a language's files are large, and
		// need not be read to see that it brings no effects
		for _, f := range modules.Named(m.dir()) {
			if !f.HasEffects() {
				continue
			}
			if f.Err != nil { // its program is not run: it may not be the one its module names
				m.fail("the " + f.Name + " module: " + f.Err.Error())
				continue
			}
			path, ok := f.Helper(runtime.GOOS, runtime.GOARCH)
			if !ok {
				m.fail("the " + f.Name + " module has no effects program for this kind of computer (" + runtime.GOOS + " " + runtime.GOARCH + ")")
				continue
			}
			// the module's files are read and held to their sha256 as its
			// helper is started: the program run is the one its manifest names
			read, err := modules.Read(f.Dir)
			if err != nil {
				m.fail("the " + f.Name + " module: " + err.Error())
				continue
			}
			name := "the " + f.Name + " module's effects"
			h, err := Open(Config{Path: path, Name: name, Log: m.note})
			if err != nil {
				m.fail(strings.Replace(err.Error(), name+": "+name, name, 1)) // said once
				continue
			}
			m.hosts = append(m.hosts, h)
			m.mu.Lock()
			m.uses = append(m.uses, &use{Watch: modules.NewWatch(read, modules.HelperRole(runtime.GOOS, runtime.GOARCH)), h: h})
			m.mu.Unlock()
			sources = append(sources, h)
		}
		m.src = fx.Join(sources...)
	})
	return m.src
}

func (m *Modules) Names() []string                       { return m.open().Names() }
func (m *Modules) DefaultMix(name string) float64        { return m.open().DefaultMix(name) }
func (m *Modules) Times(name string) ([]string, bool)    { return fx.TimesOf(m.open(), name), true }
func (m *Modules) FromHz(n string, o map[string]float64) { m.open().FromHz(n, o) }
func (m *Modules) New(name string, sr float64, o map[string]float64) fx.Unit {
	return m.open().New(name, sr, o)
}

// Close stops the helpers that were started.
func (m *Modules) Close() {
	m.open()
	for _, h := range m.hosts {
		h.Close()
	}
}
