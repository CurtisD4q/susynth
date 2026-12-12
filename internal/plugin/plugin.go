// Package plugin is where third-party instruments and effects (CLAP and
// VST3 plug-ins) will come in. It holds the shapes and the rules, and no
// format yet: with nothing registered, nothing changes.
//
//   - Format is a family of plug-ins (CLAP, VST3): it finds them and loads
//     them, and everything it makes speaks the same Instance interface, so
//     the engine never cares which family a plug-in is from.
//   - Lifecycle is the states a loaded plug-in goes through, and which
//     moves between them are allowed, so a crash is handled in one place.
//   - Chain tries loaders in turn and, when none can load a plug-in, says
//     which built-in synth stands in, so the music never goes quiet.
//
// Plug-ins will run in a separate helper program (cmd/susynth-sonicpi-plughost), so
// one that crashes cannot take susynth-sonicpi down with it.
package plugin

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Kind is what a plug-in does.
type Kind string

const (
	Instrument Kind = "instrument"
	Effect     Kind = "effect"
)

// Info is one plug-in found on this machine.
type Info struct {
	Format string `json:"format"` // "clap", "vst3"
	// ID is the plug-in's own identifier ("com.u-he.diva").
	ID     string `json:"id"`
	Name   string `json:"name"`
	Vendor string `json:"vendor,omitempty"`
	Kind   Kind   `json:"kind"`
	// Path is the file or bundle it was found in.
	Path string `json:"path"`
	// Features are what the plug-in says it is: CLAP's features
	// ("synthesizer", "reverb"), VST3's sub-categories ("Fx", "EQ").
	Features []string `json:"features,omitempty"`
}

// Param is one of a plug-in's controls.
type Param struct {
	ID      uint32  `json:"id"`
	Name    string  `json:"name"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Default float64 `json:"default"`
	// Group is where the plug-in files it: CLAP's module path, VST3's
	// unit, parts joined by "/". Empty when it says nothing.
	Group string     `json:"group,omitempty"`
	Flags ParamFlags `json:"flags,omitempty"`
	// Steps is how many steps it moves in, when the plug-in says (VST3);
	// 0 otherwise.
	Steps int `json:"steps,omitempty"`
}

// Instance is a loaded plug-in. Every format's instances speak this.
type Instance interface {
	Info() Info
	Params() []Param
	// Activate prepares it for a sample rate and the most frames a
	// Process call will carry.
	Activate(rate float64, maxFrames int) error
	Deactivate()
	// Note starts (on) or ends a note, at frame offset at of the next
	// Process call.
	Note(on bool, key int, velocity float64, at int)
	SetParam(id uint32, value float64, at int)
	// Process fills (or, for an effect, changes) buf: interleaved stereo.
	Process(buf []float32, frames int) error
	// SaveState and LoadState are the plug-in's own settings, used to put
	// a restarted plug-in back as it was.
	SaveState() ([]byte, error)
	LoadState(state []byte) error
	Close() error
}

// Offliner is an Instance that can be told it is rendering to a file, not
// playing live: it may then take as long as it needs over each block (wait
// for samples to load from disk, say) rather than play what it has in
// time. Call it before Activate.
type Offliner interface {
	SetOffline(offline bool)
}

// Format is a family of plug-ins (the Abstract Factory): it finds its kind
// of plug-in and makes instances of them.
type Format interface {
	Name() string
	// Extensions are the file or bundle endings: ".clap", ".vst3".
	Extensions() []string
	// Dirs are where this system keeps this kind of plug-in.
	Dirs() []string
	Scan(dirs []string) ([]Info, error)
	Load(info Info) (Instance, error)
}

// Registry holds the formats susynth-sonicpi knows.
type Registry struct {
	mu      sync.RWMutex
	formats []Format
}

// Register adds formats. One whose name is already there is skipped,
// never replaced; skipped lists their names.
func (r *Registry) Register(fs ...Format) (skipped []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	have := map[string]bool{}
	for _, f := range r.formats {
		have[f.Name()] = true
	}
	for _, f := range fs {
		if have[f.Name()] {
			skipped = append(skipped, f.Name())
			continue
		}
		have[f.Name()] = true
		r.formats = append(r.formats, f)
	}
	return skipped
}

// Formats lists the registered formats in the order they were added.
func (r *Registry) Formats() []Format {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Format(nil), r.formats...)
}

// For finds the format for a plug-in file by its ending.
func (r *Registry) For(path string) (Format, bool) {
	ext := strings.ToLower(filepath.Ext(strings.TrimRight(path, `/\`)))
	for _, f := range r.Formats() {
		for _, x := range f.Extensions() {
			if x == ext {
				return f, true
			}
		}
	}
	return nil, false
}

// Scan asks every format for its plug-ins in its usual places, and lists
// them by name. A format that fails is reported and the rest still are.
func (r *Registry) Scan() ([]Info, error) {
	var out []Info
	var errs []error
	for _, f := range r.Formats() {
		got, err := f.Scan(f.Dirs())
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.Name(), err))
		}
		out = append(out, got...)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, errors.Join(errs...)
}

// ErrNoFormat means no registered format reads a plug-in.
var ErrNoFormat = errors.New("no plug-in format can load this")

// Latent is an Instance that says how many frames late its sound comes
// out (a look-ahead limiter, a linear-phase filter). It is asked once the
// instance is active.
type Latent interface {
	Latency() int
}

// Asker is an Instance whose plug-in can ask things of its host between
// blocks. Idle does what it has asked to do on its main thread; Restart
// stops and starts it again if it has asked for that (its delay may have
// changed: ask Latency again), and reports whether it did. The host
// calls both often, from the thread it drives the plug-in on.
type Asker interface {
	Idle()
	Restart() (restarted bool, err error)
}

// Keyed is an Instance with a sidechain input: SetKey gives it the sound
// to listen to (interleaved stereo) for the next block it processes.
type Keyed interface {
	SetKey(key []float32)
}

// Preset is one sound a plug-in can be given: a file, or one it carries
// inside itself.
type Preset struct {
	Name string `json:"name"`
	// Location is the preset's file; for one inside the plug-in (Internal),
	// whatever the plug-in calls the place it is kept.
	Location string `json:"location,omitempty"`
	// Key picks one preset out of a place that holds several.
	Key      string `json:"key,omitempty"`
	Internal bool   `json:"internal,omitempty"`
}

// Presetter is an Instance that lists the presets it can find and loads
// them. LoadPreset also takes a Preset with only its Location set: a file
// the user named.
type Presetter interface {
	Presets() []Preset
	LoadPreset(p Preset) error
}

// FindPreset picks the preset a name means: the whole name whatever its
// case, or, failing that, the only one whose name contains it.
func FindPreset(all []Preset, name string) (Preset, error) {
	want := strings.ToLower(strings.TrimSpace(name))
	var part []Preset
	for _, p := range all {
		n := strings.ToLower(p.Name)
		if n == want {
			return p, nil
		}
		if strings.Contains(n, want) {
			part = append(part, p)
		}
	}
	switch {
	case len(part) == 1:
		return part[0], nil
	case len(part) == 0:
		return Preset{}, fmt.Errorf("no preset is called %q", name)
	}
	names := make([]string, 0, 4)
	for _, p := range part[:min(3, len(part))] {
		names = append(names, p.Name)
	}
	return Preset{}, fmt.Errorf("%q fits %d presets (%s…): give more of the name", name, len(part), strings.Join(names, ", "))
}
