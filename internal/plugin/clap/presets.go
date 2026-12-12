//go:build (linux && (amd64 || arm64)) || darwin

package clap

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// Presets come two ways in CLAP. A plug-in file may have a preset-discovery
// factory, which says where its presets are kept (folders of files, or
// inside the plug-in itself); and a plug-in may have the preset-load
// extension, which loads one from such a place.

type cDiscoveryFactory struct{ count, getDescriptor, create uintptr }

type cProviderDesc struct {
	_  clapVersion
	id uintptr
	_  uintptr // name
	_  uintptr // vendor
}

type cProvider struct {
	_           uintptr // desc
	_           uintptr // provider_data
	init        uintptr
	destroy     uintptr
	getMetadata uintptr
	_           uintptr // get_extension
}

type cIndexer struct {
	ver                        clapVersion
	name, vendor, url, version *byte
	data                       uintptr
	declareFiletype            uintptr
	declareLocation            uintptr
	declareSoundpack           uintptr
	getExtension               uintptr
}

type cFiletype struct {
	_   uintptr // name
	_   uintptr // description
	ext uintptr
}

type cLocation struct {
	_        uint32  // flags
	_        uintptr // name
	kind     uint32
	location uintptr
}

type cUniversalID struct{ abi, id uintptr }

type cReceiver struct {
	data                                                           uintptr
	onError, beginPreset, addPluginID, setSoundpack, setFlags      uintptr
	addCreator, setDescription, setTimestamps, addFeature, addInfo uintptr
}

type cPresetLoad struct{ fromLocation uintptr }

const (
	locFile   = 0
	locPlugin = 1
)

// found is what a look for presets gathers. Only one runs at a time, so
// the callbacks write to the one in hand.
type found struct {
	exts []string
	locs []struct {
		kind uint32
		loc  string
	}
	// from get_metadata: the presets of the place being read, and the
	// plug-ins each says it is for
	names, keys []string
	ids         [][]string
}

var (
	discMu   sync.Mutex
	disc     *found
	discOnce sync.Once

	cbFiletype, cbLocation, cbTrue2, cbNil2, cbNop3, cbBegin, cbPluginID uintptr
)

func makeDiscoveryCallbacks() {
	discOnce.Do(func() {
		cbFiletype = purego.NewCallback(func(indexer, ft uintptr) uintptr {
			if disc != nil && ft != 0 {
				if e := cstr((*cFiletype)(cptr(ft)).ext); e != "" {
					disc.exts = append(disc.exts, "."+strings.ToLower(strings.TrimPrefix(e, ".")))
				} else {
					disc.exts = append(disc.exts, "") // files of any ending
				}
			}
			return 1
		})
		cbLocation = purego.NewCallback(func(indexer, loc uintptr) uintptr {
			if disc != nil && loc != 0 {
				l := (*cLocation)(cptr(loc))
				disc.locs = append(disc.locs, struct {
					kind uint32
					loc  string
				}{l.kind, cstr(l.location)})
			}
			return 1
		})
		cbTrue2 = purego.NewCallback(func(a, b uintptr) uintptr { return 1 })
		cbNil2 = purego.NewCallback(func(a, b uintptr) uintptr { return 0 })
		cbNop3 = purego.NewCallback(func(a, b, c uintptr) uintptr { return 0 })
		cbBegin = purego.NewCallback(func(recv, name, key uintptr) uintptr {
			if disc != nil {
				disc.names = append(disc.names, cstr(name))
				disc.keys = append(disc.keys, cstr(key))
				disc.ids = append(disc.ids, nil)
			}
			return 1
		})
		cbPluginID = purego.NewCallback(func(recv, id uintptr) uintptr {
			if disc != nil && id != 0 && len(disc.ids) > 0 {
				u := (*cUniversalID)(cptr(id))
				if cstr(u.abi) == "clap" {
					disc.ids[len(disc.ids)-1] = append(disc.ids[len(disc.ids)-1], cstr(u.id))
				}
			}
			return 0
		})
	})
}

// maxPresets is the most presets listed for one plug-in file.
const maxPresets = 20000

type libPreset struct {
	plugin.Preset
	ids []string // the plug-ins it says it is for; none means any
}

// presets lists what the file's preset-discovery factory leads to, once.
func (l *Lib) presets() []libPreset {
	l.presetOnce.Do(func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		discMu.Lock()
		defer discMu.Unlock()
		makeDiscoveryCallbacks()
		getFactory := bind[func(*byte) uintptr](l.entry.getFactory)
		var f uintptr
		for _, id := range []string{"clap.preset-discovery-factory/2", "clap.preset-discovery-factory/draft-2"} {
			if f = getFactory(cbytes(&l.pin, id)); f != 0 {
				break
			}
		}
		if f == 0 {
			return
		}
		fac := (*cDiscoveryFactory)(cptr(f))
		var pin runtime.Pinner
		defer pin.Unpin()
		ix := &cIndexer{ver: hostVersion, name: cbytes(&pin, "susynth-sonicpi"), vendor: cbytes(&pin, "susynth-sonicpi"),
			url: cbytes(&pin, "https://github.com/CurtisD4q/susynth-sonicpi"), version: cbytes(&pin, "1"),
			declareFiletype: cbFiletype, declareLocation: cbLocation, declareSoundpack: cbTrue2, getExtension: cbNil2}
		pin.Pin(ix)
		recv := &cReceiver{onError: cbNop3, beginPreset: cbBegin, addPluginID: cbPluginID, setSoundpack: cbNil2,
			setFlags: cbNil2, addCreator: cbNil2, setDescription: cbNil2, setTimestamps: cbNop3, addFeature: cbNil2, addInfo: cbNop3}
		pin.Pin(recv)
		count := bind[func(uintptr) uint32](fac.count)(f)
		getDesc := bind[func(uintptr, uint32) uintptr](fac.getDescriptor)
		create := bind[func(uintptr, uintptr, uintptr) uintptr](fac.create)
		seen := map[string]bool{}
		for i := uint32(0); i < count && i < 64; i++ {
			d := getDesc(f, i)
			if d == 0 {
				continue
			}
			pv := create(f, uintptr(unsafe.Pointer(ix)), (*cProviderDesc)(cptr(d)).id)
			if pv == 0 {
				continue
			}
			prov := (*cProvider)(cptr(pv))
			disc = &found{}
			if bind[func(uintptr) bool](prov.init)(pv) {
				meta := bind[func(uintptr, uint32, *byte, uintptr) bool](prov.getMetadata)
				read := func(kind uint32, loc string) { // the presets one place holds
					disc.names, disc.keys, disc.ids = nil, nil, nil
					var lp *byte
					if kind == locFile || loc != "" {
						lp = cbytes(&pin, loc)
					}
					meta(pv, kind, lp, uintptr(unsafe.Pointer(recv)))
					for j, n := range disc.names {
						if len(l.presetList) < maxPresets && n != "" {
							l.presetList = append(l.presetList, libPreset{plugin.Preset{Name: n, Location: loc, Key: disc.keys[j], Internal: kind == locPlugin}, disc.ids[j]})
						}
					}
				}
				for _, loc := range disc.locs {
					if loc.kind == locPlugin {
						read(locPlugin, loc.loc)
						continue
					}
					if seen[loc.loc] || loc.loc == "" {
						continue
					}
					seen[loc.loc] = true
					st, err := os.Stat(loc.loc)
					if err != nil {
						continue
					}
					if !st.IsDir() { // one file that may hold many
						read(locFile, loc.loc)
						continue
					}
					// a folder of files: each is a preset named as its file is.
					// The plug-in is not asked about each one: there may be
					// thousands, and reading them all takes a while.
					filepath.WalkDir(loc.loc, func(p string, e fs.DirEntry, err error) error {
						if err != nil || e.IsDir() || len(l.presetList) >= maxPresets {
							return nil
						}
						ext := strings.ToLower(filepath.Ext(p))
						for _, want := range disc.exts {
							if want == "" || want == ext {
								l.presetList = append(l.presetList, libPreset{Preset: plugin.Preset{Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Location: p}})
								break
							}
						}
						return nil
					})
				}
			}
			disc = nil
			bind[func(uintptr)](prov.destroy)(pv)
		}
		sort.SliceStable(l.presetList, func(i, j int) bool {
			return strings.ToLower(l.presetList[i].Name) < strings.ToLower(l.presetList[j].Name)
		})
	})
	return l.presetList
}

// Presets lists the presets the plug-in's file says it has. A plug-in that
// cannot load presets has none.
func (in *Instance) Presets() []plugin.Preset {
	if in.presetLoad == nil || in.lib == nil {
		return nil
	}
	var out []plugin.Preset
	for _, p := range in.lib.presets() {
		mine := len(p.ids) == 0
		for _, id := range p.ids {
			mine = mine || id == in.info.ID
		}
		if mine {
			out = append(out, p.Preset)
		}
	}
	return out
}

// LoadPreset has the plug-in load a preset: one Presets listed, or a file.
func (in *Instance) LoadPreset(p plugin.Preset) error {
	if in.presetLoad == nil {
		return fmt.Errorf("%s does not load presets (it has no CLAP preset-load): its sound is kept with the set instead, when the set is saved", in.info.Name)
	}
	if !p.Internal {
		if _, err := os.Stat(p.Location); err != nil {
			return err
		}
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	kind := uint32(locFile)
	if p.Internal {
		kind = locPlugin
	}
	var loc, key *byte
	if !p.Internal || p.Location != "" {
		loc = cbytes(&pin, p.Location)
	}
	if p.Key != "" {
		key = cbytes(&pin, p.Key)
	}
	if !bind[func(uintptr, uint32, *byte, *byte) bool](in.presetLoad.fromLocation)(in.pp, kind, loc, key) {
		what := p.Name
		if what == "" {
			what = filepath.Base(p.Location)
		}
		return errors.New(in.info.Name + " would not load the preset " + what)
	}
	return nil
}

var _ plugin.Presetter = (*Instance)(nil)

// LoadsPresetsBeside reports whether a preset can load on a thread of its
// own while the plug-in plays: CLAP's preset-load is a main-thread call,
// and process an audio-thread one, which a plug-in must allow to happen
// at once; where threads cannot be told apart (ThreadID is 0) it cannot.
func (in *Instance) LoadsPresetsBeside() bool {
	return in.presetLoad != nil && ThreadID() != 0
}
