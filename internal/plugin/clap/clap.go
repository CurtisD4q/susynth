//go:build (linux && (amd64 || arm64)) || darwin

// Package clap hosts CLAP plug-ins (instruments and effects) in pure Go,
// through purego: no C compiler, no cgo. It loads a .clap file, lists the
// plug-ins in it, makes one, and runs it a block at a time with notes and
// parameter changes, reading its audio back. It is a plugin.Format, so
// susynth-glicol's plug-in host can offer CLAP next to other formats.
//
// CLAP is plain C: the structs here mirror clap/clap.h (CLAP 1.x) byte for
// byte on 64-bit systems. Memory a plug-in keeps a pointer to (the host,
// strings) is pinned with runtime.Pinner for as long as the plug-in lives.
// The plug-in calls back into Go for its event lists and streams, through
// a fixed set of callbacks made once.
//
// A plug-in should be driven from one goroutine with its OS thread locked
// (runtime.LockOSThread), as CLAP wants its main and audio thread calls to
// come from known threads; the plug-in host program does this.
package clap

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/susynth/susynth-glicol/internal/plugin"
)

type clapVersion struct{ major, minor, revision uint32 }

// Supported says whether CLAP plug-ins can be hosted on this system.
const Supported = true

// hostVersion is the CLAP version susynth-glicol speaks.
var hostVersion = clapVersion{1, 2, 0}

type cEntry struct {
	ver        clapVersion
	_          uint32
	init       uintptr // bool (*)(const char *path)
	deinit     uintptr
	getFactory uintptr // const void *(*)(const char *id)
}

type cFactory struct {
	getPluginCount      uintptr
	getPluginDescriptor uintptr
	createPlugin        uintptr
}

type cDescriptor struct {
	ver                                    clapVersion
	_                                      uint32
	id, name, vendor, url, manual, support uintptr
	version, description, features         uintptr
}

type cHost struct {
	ver                                       clapVersion
	_                                         uint32
	hostData                                  uintptr
	name, vendor, url, version                *byte
	getExtension                              uintptr
	requestRestart, requestProcess, requestCB uintptr
}

type cPlugin struct {
	desc, data                                      uintptr
	init, destroy, activate, deactivate             uintptr
	startProcessing, stopProcessing, reset, process uintptr
	getExtension, onMainThread                      uintptr
}

type cEventHeader struct {
	size, time    uint32
	spaceID, kind uint16
	flags         uint32
}

type cEventNote struct {
	h                  cEventHeader
	noteID             int32
	port, channel, key int16
	velocity           float64
}

type cEventParam struct {
	h                  cEventHeader
	paramID            uint32
	cookie             uintptr
	noteID             int32
	port, channel, key int16
	value              float64
}

type cEventExpr struct { // clap_event_note_expression_t
	h                  cEventHeader
	id, noteID         int32
	port, channel, key int16
	value              float64
}

type cEventMIDI struct { // clap_event_midi_t
	h    cEventHeader
	port uint16
	data [3]byte
}

type cNotePorts struct{ count, get uintptr }

type cNotePortInfo struct { // clap_note_port_info_t
	_                    uint32
	supported, preferred uint32
	_                    [256]byte
}

type cInputEvents struct{ ctx, size, get uintptr }
type cOutputEvents struct{ ctx, tryPush uintptr }

type cAudioBuffer struct {
	data32, data64    uintptr
	channels, latency uint32
	constantMask      uint64
}

type cProcess struct {
	steadyTime              int64
	frames                  uint32
	transport               uintptr
	inputs, outputs         uintptr
	inputCount, outputCount uint32
	inEvents, outEvents     uintptr
}

type cParamInfo struct { // clap_param_info's layout
	id     uint32
	flags  uint32
	cookie uintptr
	name   [256]byte
	module [1024]byte
	min    float64
	max    float64
	deflt  float64
}

type cParams struct{ count, getInfo, getValue, valueToText, textToValue, flush uintptr }
type cState struct{ save, load uintptr }
type cStream struct{ ctx, fn uintptr }

// maxEvents is the most notes, and the most parameter changes, one block
// carries.
const maxEvents = 1024

const (
	eventNoteOn  = 0
	eventNoteOff = 1
	eventExpr    = 4 // a note expression
	eventParam   = 5
	eventMIDI    = 10

	exprTuning = 2 // semitones off the note's pitch

	dialectCLAP = 1 // what a note port takes: CLAP's own events
)

// bind makes a Go function that calls the C function at fn. It is not
// cheap (purego builds it with reflection), so each instance binds what it
// calls when it is made, not on every block.
func bind[T any](fn uintptr) T {
	var f T
	purego.RegisterFunc(&f, fn)
	return f
}

// cptr turns an address that C gave us (a plug-in's struct, a string, a
// buffer) into a pointer. The memory is the plug-in's, not Go's, so the
// garbage collector neither moves nor frees it; the round trip through a
// variable keeps go vet's unsafeptr check, meant for Go memory, quiet.
func cptr(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

func cstr(p uintptr) string {
	if p == 0 {
		return ""
	}
	var b []byte
	for i := uintptr(0); i < 4096; i++ {
		c := *(*byte)(cptr(p + i))
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	return string(b)
}

// cbytes is a NUL-terminated copy of s, kept by the pinner.
func cbytes(p *runtime.Pinner, s string) *byte {
	b := append([]byte(s), 0)
	p.Pin(&b[0])
	return &b[0]
}

// Lib is a loaded .clap file.
type Lib struct {
	Path    string
	handle  uintptr
	entry   *cEntry
	factory *cFactory
	pin     runtime.Pinner

	presetOnce sync.Once
	presetList []libPreset
}

var (
	libsMu sync.Mutex
	libs   = map[string]*Lib{} // a file is loaded once; CLAP's init/deinit pair with dlopen
)

// Open loads a .clap file (on macOS, the bundle). It is loaded once per
// process.
func Open(path string) (*Lib, error) {
	libsMu.Lock()
	defer libsMu.Unlock()
	if l := libs[path]; l != nil {
		return l, nil
	}
	file := path
	if st, err := os.Stat(path); err == nil && st.IsDir() { // a macOS bundle
		file = filepath.Join(path, "Contents", "MacOS", strings.TrimSuffix(filepath.Base(path), ".clap"))
	}
	h, err := purego.Dlopen(file, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("clap: %s: %w", filepath.Base(path), err)
	}
	sym, err := purego.Dlsym(h, "clap_entry")
	if err != nil {
		purego.Dlclose(h)
		return nil, fmt.Errorf("clap: %s has no clap_entry", filepath.Base(path))
	}
	l := &Lib{Path: path, handle: h, entry: (*cEntry)(cptr(sym))}
	if l.entry.ver.major < 1 {
		return nil, fmt.Errorf("clap: %s is CLAP %d, before 1.0", filepath.Base(path), l.entry.ver.major)
	}
	initFn := bind[func(*byte) bool](l.entry.init)
	if !initFn(cbytes(&l.pin, path)) {
		return nil, fmt.Errorf("clap: %s would not start", filepath.Base(path))
	}
	getFactory := bind[func(*byte) uintptr](l.entry.getFactory)
	f := getFactory(cbytes(&l.pin, "clap.plugin-factory"))
	if f == 0 {
		return nil, fmt.Errorf("clap: %s has no plug-in factory", filepath.Base(path))
	}
	l.factory = (*cFactory)(cptr(f))
	libs[path] = l
	return l, nil
}

// Plugins lists the plug-ins in the file.
func (l *Lib) Plugins() []plugin.Info {
	count := bind[func(uintptr) uint32](l.factory.getPluginCount)(uintptr(unsafe.Pointer(l.factory)))
	get := bind[func(uintptr, uint32) uintptr](l.factory.getPluginDescriptor)
	var out []plugin.Info
	for i := uint32(0); i < count && i < 1024; i++ {
		d := get(uintptr(unsafe.Pointer(l.factory)), i)
		if d == 0 {
			continue
		}
		desc := (*cDescriptor)(cptr(d))
		info := plugin.Info{Format: "clap", ID: cstr(desc.id), Name: cstr(desc.name), Vendor: cstr(desc.vendor),
			Kind: plugin.Effect, Path: l.Path, Features: features(desc.features)}
		for _, f := range info.Features {
			if f == "instrument" {
				info.Kind = plugin.Instrument
			}
		}
		if info.Name == "" {
			info.Name = info.ID
		}
		out = append(out, info)
	}
	return out
}

func features(p uintptr) []string {
	var out []string
	for i := uintptr(0); p != 0 && i < 64; i++ {
		s := *(*uintptr)(cptr(p + i*unsafe.Sizeof(p)))
		if s == 0 {
			break
		}
		out = append(out, cstr(s))
	}
	return out
}

// callbacks the plug-ins call; made once (purego keeps them for good).
var (
	cbOnce                                                sync.Once
	cbHostExt, cbRequest, cbSize, cbGet, cbTryPush        uintptr
	cbWrite, cbRead                                       uintptr
	cbRestart, cbCallback, cbLatency, cbIsMain, cbIsAudio uintptr

	// what the host offers plug-ins: made once, never moved
	hostLatency     *cHostLatency
	hostThreadCheck *cHostThreadCheck
	hostPin         runtime.Pinner
	byHost          sync.Map // the address of an instance's clap_host -> *Instance

	liveMu sync.Mutex
	live   = map[uintptr]*Instance{} // by the id in the event lists' and streams' ctx
	nextID uintptr
)

func makeCallbacks() {
	cbOnce.Do(func() {
		// A plug-in may call these from any of its threads, so they only
		// leave a note for the host's own thread (Idle, Restart).
		cbRestart = purego.NewCallback(func(host uintptr) {
			if in, ok := byHost.Load(host); ok {
				in.(*Instance).wantRestart.Store(true)
			}
		})
		cbCallback = purego.NewCallback(func(host uintptr) {
			if in, ok := byHost.Load(host); ok {
				in.(*Instance).wantCallback.Store(true)
			}
		})
		// clap_host_latency.changed: the plug-in's delay has changed. It
		// may only say so while it is being activated, and the delay is
		// read after every activation, so there is nothing more to do; a
		// plug-in that says it at another time is asking for a restart.
		cbLatency = purego.NewCallback(func(host uintptr) {
			if in, ok := byHost.Load(host); ok && !in.(*Instance).activating.Load() {
				in.(*Instance).wantRestart.Store(true)
			}
		})
		// clap_host_thread_check: the helper drives a plug-in from one
		// thread, its main and its audio thread both, but for a preset
		// loading on a thread of its own while the plug-in plays on
		// (SetThreads): then each is only the one it is
		cbIsMain = purego.NewCallback(func(host uintptr) uintptr { return is(&mainThread) })
		cbIsAudio = purego.NewCallback(func(host uintptr) uintptr { return is(&audioThread) })
		hostLatency = &cHostLatency{changed: cbLatency}
		hostThreadCheck = &cHostThreadCheck{isMain: cbIsMain, isAudio: cbIsAudio}
		hostPin.Pin(hostLatency)
		hostPin.Pin(hostThreadCheck)
		cbHostExt = purego.NewCallback(func(host, id uintptr) uintptr {
			switch cstr(id) {
			case "clap.latency":
				return uintptr(unsafe.Pointer(hostLatency))
			case "clap.thread-check":
				return uintptr(unsafe.Pointer(hostThreadCheck))
			}
			return 0
		})
		cbRequest = purego.NewCallback(func(host uintptr) {}) // request_process: it is always processed
		cbSize = purego.NewCallback(func(list uintptr) uintptr {
			in := instanceFor((*cInputEvents)(cptr(list)).ctx)
			if in == nil {
				return 0
			}
			return uintptr(len(in.events))
		})
		cbGet = purego.NewCallback(func(list, index uintptr) uintptr {
			in := instanceFor((*cInputEvents)(cptr(list)).ctx)
			if in == nil || index >= uintptr(len(in.events)) {
				return 0
			}
			return in.events[index]
		})
		cbTryPush = purego.NewCallback(func(list, event uintptr) uintptr { return 1 }) // output events are dropped
		cbWrite = purego.NewCallback(func(stream, buf, size uintptr) uintptr {
			in := instanceFor((*cStream)(cptr(stream)).ctx)
			if in == nil || size > 64<<20 {
				return ^uintptr(0) // -1
			}
			in.stream = append(in.stream, unsafe.Slice((*byte)(cptr(buf)), size)...)
			return size
		})
		cbRead = purego.NewCallback(func(stream, buf, size uintptr) uintptr {
			in := instanceFor((*cStream)(cptr(stream)).ctx)
			if in == nil {
				return ^uintptr(0)
			}
			n := copy(unsafe.Slice((*byte)(cptr(buf)), size), in.stream)
			in.stream = in.stream[n:]
			return uintptr(n)
		})
	})
}

func instanceFor(id uintptr) *Instance {
	liveMu.Lock()
	defer liveMu.Unlock()
	return live[id]
}

// Instance is one plug-in made from a Lib.
type Instance struct {
	info   plugin.Info
	id     uintptr
	p      *cPlugin
	pp     uintptr
	host   *cHost
	pin    runtime.Pinner
	params *cParams
	state  *cState
	render *cRender
	latent *cLatency

	rate      float64
	maxFrames int
	active    bool

	// what the plug-in has asked of its host, from whichever thread
	wantRestart, wantCallback, activating atomic.Bool

	// the next block's events: slots in pinned pools, used in turn
	notes   *[maxEvents]cEventNote
	pvals   *[maxEvents]cEventParam
	exprs   *[maxEvents]cEventExpr
	midi    *[maxEvents]cEventMIDI
	nExprs  int
	nMIDI   int
	wheel   bool // its notes would rather be MIDI (bendsByWheel)
	nNotes  int
	nParams int
	events  []uintptr
	order   []uint32 // each event's time, to keep them sorted

	// the plug-in's functions, bound once
	fProcess   func(uintptr, uintptr) int32
	fParamVal  func(uintptr, uint32, *float64) bool
	fValueText func(uintptr, uint32, float64, *byte, uint32) bool
	cookies    map[uint32]uintptr // each control's cookie, by its id
	inEv       *cInputEvents
	outEv      *cOutputEvents
	proc       *cProcess
	// its audio ports, as it declares them: buffers for every one, though
	// only the first of each direction (the main one) carries sound
	key        []float32 // the sidechain for the next block (SetKey)
	lib        *Lib
	presetLoad *cPresetLoad
	ports      *cAudioPorts
	inPorts    []audioPort
	outPorts   []audioPort
	inC        []cAudioBuffer
	outC       []cAudioBuffer
	stream     []byte
	steady     int64
}

// New makes the plug-in with this id.
func (l *Lib) New(id string) (*Instance, error) {
	makeCallbacks()
	var info plugin.Info
	for _, i := range l.Plugins() {
		if i.ID == id {
			info = i
		}
	}
	if info.ID == "" {
		return nil, fmt.Errorf("clap: no plug-in %q in %s", id, filepath.Base(l.Path))
	}
	in := &Instance{info: info, lib: l}
	in.host = &cHost{ver: hostVersion, name: cbytes(&in.pin, "susynth-glicol"), vendor: cbytes(&in.pin, "susynth-glicol"),
		url: cbytes(&in.pin, "https://github.com/CurtisD4q/susynth"), version: cbytes(&in.pin, "1"),
		getExtension: cbHostExt, requestRestart: cbRestart, requestProcess: cbRequest, requestCB: cbCallback}
	in.pin.Pin(in.host)
	hostAddr := uintptr(unsafe.Pointer(in.host))
	byHost.Store(hostAddr, in) // before it is made: a plug-in may call its host as it starts
	made := false
	defer func() {
		if !made {
			byHost.Delete(hostAddr)
		}
	}()
	create := bind[func(uintptr, uintptr, *byte) uintptr](l.factory.createPlugin)
	pp := create(uintptr(unsafe.Pointer(l.factory)), uintptr(unsafe.Pointer(in.host)), cbytes(&in.pin, id))
	if pp == 0 {
		in.pin.Unpin()
		return nil, fmt.Errorf("clap: %s would not make %q", filepath.Base(l.Path), id)
	}
	in.pp, in.p = pp, (*cPlugin)(cptr(pp))
	if !bind[func(uintptr) bool](in.p.init)(pp) {
		bind[func(uintptr)](in.p.destroy)(pp)
		in.pin.Unpin()
		return nil, fmt.Errorf("clap: %q would not start", info.Name)
	}
	ext := bind[func(uintptr, *byte) uintptr](in.p.getExtension)
	if e := ext(pp, cbytes(&in.pin, "clap.params")); e != 0 {
		in.params = (*cParams)(cptr(e))
	}
	if e := ext(pp, cbytes(&in.pin, "clap.audio-ports")); e != 0 {
		in.ports = (*cAudioPorts)(cptr(e))
	}
	if e := ext(pp, cbytes(&in.pin, "clap.note-ports")); e != 0 {
		np := (*cNotePorts)(cptr(e))
		if np.count != 0 && np.get != 0 && bind[func(uintptr, bool) uint32](np.count)(pp, true) > 0 {
			var info cNotePortInfo
			if bind[func(uintptr, uint32, bool, *cNotePortInfo) bool](np.get)(pp, 0, true, &info) {
				in.wheel = info.supported&dialectCLAP == 0 || info.preferred > dialectCLAP
			}
		}
	}
	if e := ext(pp, cbytes(&in.pin, "clap.render")); e != 0 {
		in.render = (*cRender)(cptr(e))
	}
	if e := ext(pp, cbytes(&in.pin, "clap.latency")); e != 0 {
		in.latent = (*cLatency)(cptr(e))
	}
	for _, id := range []string{"clap.preset-load/2", "clap.preset-load.draft/2"} {
		if e := ext(pp, cbytes(&in.pin, id)); e != 0 {
			in.presetLoad = (*cPresetLoad)(cptr(e))
			break
		}
	}
	if e := ext(pp, cbytes(&in.pin, "clap.state")); e != 0 {
		in.state = (*cState)(cptr(e))
	}
	made = true
	liveMu.Lock()
	nextID++
	in.id = nextID
	live[in.id] = in
	liveMu.Unlock()
	in.notes, in.pvals = new([maxEvents]cEventNote), new([maxEvents]cEventParam)
	in.exprs, in.midi = new([maxEvents]cEventExpr), new([maxEvents]cEventMIDI)
	in.pin.Pin(in.notes)
	in.pin.Pin(in.pvals)
	in.pin.Pin(in.exprs)
	in.pin.Pin(in.midi)
	in.fProcess = bind[func(uintptr, uintptr) int32](in.p.process)
	if in.params != nil {
		in.fParamVal = bind[func(uintptr, uint32, *float64) bool](in.params.getValue)
	}
	in.inEv = &cInputEvents{ctx: in.id, size: cbSize, get: cbGet}
	in.outEv = &cOutputEvents{ctx: in.id, tryPush: cbTryPush}
	in.pin.Pin(in.inEv)
	in.pin.Pin(in.outEv)
	return in, nil
}

func (in *Instance) Info() plugin.Info { return in.info }

// Params lists the plug-in's parameters.
func (in *Instance) Params() []plugin.Param {
	if in.params == nil {
		return nil
	}
	n := bind[func(uintptr) uint32](in.params.count)(in.pp)
	get := bind[func(uintptr, uint32, *cParamInfo) bool](in.params.getInfo)
	var out []plugin.Param
	for i := uint32(0); i < n && i < 4096; i++ {
		var pi cParamInfo
		if !get(in.pp, i, &pi) {
			continue
		}
		name := string(pi.name[:])
		if k := strings.IndexByte(name, 0); k >= 0 {
			name = name[:k]
		}
		pm := plugin.Param{ID: pi.id, Name: name, Min: pi.min, Max: pi.max, Default: pi.deflt}
		if in.cookies == nil {
			in.cookies = map[uint32]uintptr{}
		}
		in.cookies[pi.id] = pi.cookie
		pm.Group = strings.Trim(zstr(pi.module[:]), "/")
		// CLAP_PARAM_IS_STEPPED, _PERIODIC, _HIDDEN, _READONLY, _BYPASS
		for bit, f := range []plugin.ParamFlags{plugin.FlagStepped, plugin.FlagPeriodic, plugin.FlagHidden, plugin.FlagReadOnly, plugin.FlagBypass} {
			if pi.flags&(1<<bit) != 0 {
				pm.Flags |= f
			}
		}
		out = append(out, pm)
	}
	return out
}

func zstr(b []byte) string {
	if k := bytes.IndexByte(b, 0); k >= 0 {
		b = b[:k]
	}
	return string(b)
}

// ValueText is plugin.Texter's: the plug-in's words for a value.
func (in *Instance) ValueText(id uint32, v float64) (string, bool) {
	if in.params == nil || in.params.valueToText == 0 {
		return "", false
	}
	if in.fValueText == nil {
		in.fValueText = bind[func(uintptr, uint32, float64, *byte, uint32) bool](in.params.valueToText)
	}
	var buf [256]byte
	if !in.fValueText(in.pp, id, v, &buf[0], uint32(len(buf))) {
		return "", false
	}
	return zstr(buf[:]), true
}

// TextValue is plugin.Valuer's: the value the plug-in reads from words.
func (in *Instance) TextValue(id uint32, s string) (float64, bool) {
	if in.params == nil || in.params.textToValue == 0 {
		return 0, false
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	var v float64
	if !bind[func(uintptr, uint32, *byte, *float64) bool](in.params.textToValue)(in.pp, id, cbytes(&pin, s), &v) {
		return 0, false
	}
	return v, true
}

// cRemoteControls is clap_plugin_remote_controls, and cRemotePage its
// clap_remote_controls_page.
type cRemoteControls struct{ count, get uintptr }
type cRemotePage struct {
	section [256]byte
	_       uint32 // the page's id
	name    [256]byte
	params  [8]uint32
	_       bool // it is for the preset now loaded
}

// Pages is plugin.Pager's: the pages of controls the plug-in has chosen.
func (in *Instance) Pages() []plugin.Page {
	ext := bind[func(uintptr, *byte) uintptr](in.p.getExtension)
	for _, id := range []string{"clap.remote-controls/2", "clap.remote-controls.draft/2"} {
		e := ext(in.pp, cbytes(&in.pin, id))
		if e == 0 {
			continue
		}
		rc := (*cRemoteControls)(cptr(e))
		n := bind[func(uintptr) uint32](rc.count)(in.pp)
		get := bind[func(uintptr, uint32, *cRemotePage) bool](rc.get)
		var out []plugin.Page
		for i := uint32(0); i < n && i < 256; i++ {
			var pg cRemotePage
			if !get(in.pp, i, &pg) {
				continue
			}
			page := plugin.Page{Section: zstr(pg.section[:]), Name: zstr(pg.name[:])}
			for _, id := range pg.params {
				if id != math.MaxUint32 {
					page.Params = append(page.Params, id)
				}
			}
			if len(page.Params) > 0 {
				out = append(out, page)
			}
		}
		return out
	}
	return nil
}

// Value reads a parameter's value.
func (in *Instance) Value(id uint32) (float64, bool) {
	if in.params == nil {
		return 0, false
	}
	var v float64
	ok := in.fParamVal(in.pp, id, &v)
	return v, ok
}

// cRender is the clap.render extension: how a plug-in is told it renders
// to a file.
type cRender struct {
	hasHardRealtimeRequirement uintptr // bool (*)(const clap_plugin_t *)
	set                        uintptr // bool (*)(const clap_plugin_t *, clap_plugin_render_mode)
}

// SetKey gives the plug-in's second input (its sidechain, where it has
// one) the sound for the next block.
func (in *Instance) SetKey(key []float32) { in.key = key }

// cLatency is the clap.latency extension.
type cLatency struct {
	get uintptr // uint32_t (*)(const clap_plugin_t *)
}

// cHostLatency and cHostThreadCheck are the host's sides of clap.latency
// and clap.thread-check.
type cHostLatency struct{ changed uintptr }

type cHostThreadCheck struct{ isMain, isAudio uintptr }

// Idle does what the plug-in has asked to do on its main thread
// (clap_host.request_callback): plug-ins put off work this way, and wait
// for ever for a host that never calls.
func (in *Instance) Idle() {
	if in.wantCallback.Swap(false) && in.p.onMainThread != 0 {
		bind[func(uintptr)](in.p.onMainThread)(in.pp)
	}
}

// Restart stops and starts the plug-in again if it has asked for that
// (clap_host.request_restart), and reports whether it did. A plug-in may
// change its delay only as it is activated, so one that finds its delay
// out late asks for this, and Latency is right afterwards.
func (in *Instance) Restart() (bool, error) {
	if !in.wantRestart.Swap(false) || !in.active {
		return false, nil
	}
	rate, frames := in.rate, in.maxFrames
	in.Deactivate()
	return true, in.Activate(rate, frames)
}

// Latency is how many frames late the plug-in's sound comes out.
func (in *Instance) Latency() int {
	if in.latent == nil || in.latent.get == 0 || !in.active {
		return 0
	}
	return int(min(bind[func(uintptr) uint32](in.latent.get)(in.pp), 1<<20))
}

// SetOffline is plugin.Offliner's: a plug-in that can be told so is told
// it renders to a file (or, with false, plays live again).
func (in *Instance) SetOffline(offline bool) {
	if in.render == nil || in.render.set == 0 {
		return
	}
	mode := int32(0) // CLAP_RENDER_REALTIME
	if offline {
		mode = 1 // CLAP_RENDER_OFFLINE
	}
	bind[func(uintptr, int32) bool](in.render.set)(in.pp, mode)
}

// Activate prepares it for a sample rate and the most frames a Process
// call will carry.
func (in *Instance) Activate(rate float64, maxFrames int) error {
	if in.active {
		return nil
	}
	if maxFrames <= 0 || maxFrames > 1<<16 || rate <= 0 {
		return errors.New("clap: bad rate or block size")
	}
	in.activating.Store(true)
	ok := bind[func(uintptr, float64, uint32, uint32) bool](in.p.activate)(in.pp, rate, 1, uint32(maxFrames))
	in.activating.Store(false)
	if !ok {
		return fmt.Errorf("clap: %q would not start at %g Hz", in.info.Name, rate)
	}
	in.rate, in.maxFrames, in.active = rate, maxFrames, true
	in.inPorts, in.inC = in.makePorts(true, maxFrames)
	in.outPorts, in.outC = in.makePorts(false, maxFrames)
	if len(in.outPorts) == 0 || len(in.outPorts[0].chans) == 0 {
		bind[func(uintptr)](in.p.deactivate)(in.pp) // processing never started
		in.active = false
		return fmt.Errorf("clap: %q has no sound output", in.info.Name)
	}
	in.proc = &cProcess{transport: 0, inputCount: uint32(len(in.inC)), outputCount: uint32(len(in.outC)),
		outputs:  uintptr(unsafe.Pointer(&in.outC[0])),
		inEvents: uintptr(unsafe.Pointer(in.inEv)), outEvents: uintptr(unsafe.Pointer(in.outEv))}
	if len(in.inC) > 0 {
		in.proc.inputs = uintptr(unsafe.Pointer(&in.inC[0]))
	}
	in.pin.Pin(in.proc)
	bind[func(uintptr) bool](in.p.startProcessing)(in.pp)
	return nil
}

// Deactivate stops it; Activate starts it again.
func (in *Instance) Deactivate() {
	if !in.active {
		return
	}
	bind[func(uintptr)](in.p.stopProcessing)(in.pp)
	bind[func(uintptr)](in.p.deactivate)(in.pp)
	in.active = false
}

func (in *Instance) push(ptr uintptr, at int) {
	// keep them in time order, as CLAP asks; a stable insertion
	k := len(in.events)
	for k > 0 && in.order[k-1] > uint32(at) {
		k--
	}
	in.events = append(in.events, 0)
	in.order = append(in.order, 0)
	copy(in.events[k+1:], in.events[k:])
	copy(in.order[k+1:], in.order[k:])
	in.events[k], in.order[k] = ptr, uint32(at)
}

// Note starts (on) or ends a note at frame offset at of the next Process.
func (in *Instance) Note(on bool, key int, velocity float64, at int) {
	if in.nNotes >= maxEvents {
		return // more than a block can carry: dropped
	}
	kind := uint16(eventNoteOff)
	if on {
		kind = eventNoteOn
	}
	ev := &in.notes[in.nNotes]
	in.nNotes++
	*ev = cEventNote{h: cEventHeader{size: uint32(unsafe.Sizeof(cEventNote{})), time: uint32(max(at, 0)), kind: kind},
		noteID: -1, port: 0, channel: 0, key: int16(max(0, min(127, key))), velocity: math.Max(0, math.Min(1, velocity))}
	in.push(uintptr(unsafe.Pointer(ev)), at)
}

// Bend is plugin.NoteBender's: a note expression for a plug-in whose notes are
// CLAP's own, and MIDI's pitch wheel for one that would rather have MIDI
// (one wrapped from another format), which goes two semitones either way
// and bends every note that sounds.
func (in *Instance) Bend(key int, semitones float64, at int) {
	h := cEventHeader{time: uint32(max(at, 0))}
	if in.bendsByWheel() {
		if in.nMIDI >= maxEvents {
			return
		}
		ev := &in.midi[in.nMIDI]
		in.nMIDI++
		v := max(0, min(16383, int(math.Round(8192+semitones/wheelRange*8192))))
		h.size, h.kind = uint32(unsafe.Sizeof(cEventMIDI{})), eventMIDI
		*ev = cEventMIDI{h: h, data: [3]byte{0xE0, byte(v & 0x7F), byte(v >> 7)}}
		in.push(uintptr(unsafe.Pointer(ev)), at)
		return
	}
	if in.nExprs >= maxEvents {
		return
	}
	ev := &in.exprs[in.nExprs]
	in.nExprs++
	h.size, h.kind = uint32(unsafe.Sizeof(cEventExpr{})), eventExpr
	*ev = cEventExpr{h: h, id: exprTuning, noteID: -1, key: int16(max(0, min(127, key))), value: max(-120, min(120, semitones))}
	in.push(uintptr(unsafe.Pointer(ev)), at)
}

// bendsByWheel reports whether the plug-in is bent by MIDI's pitch wheel.
func (in *Instance) bendsByWheel() bool { return in.wheel }

// wheelRange is how many semitones a pitch wheel goes: what synths start
// with.
const wheelRange = 2

// SetParam changes a parameter at frame offset at of the next Process.
func (in *Instance) SetParam(id uint32, value float64, at int) {
	if in.nParams >= maxEvents {
		return
	}
	ev := &in.pvals[in.nParams]
	in.nParams++
	*ev = cEventParam{h: cEventHeader{size: uint32(unsafe.Sizeof(cEventParam{})), time: uint32(max(at, 0)), kind: eventParam},
		paramID: id, cookie: in.cookie(id), noteID: -1, port: -1, channel: -1, key: -1, value: value}
	in.push(uintptr(unsafe.Pointer(ev)), at)
}

// cookie is what the plug-in gave with a control, to be handed back with
// every change to it: some plug-ins find the control by it alone, and stop
// when it is missing.
func (in *Instance) cookie(id uint32) uintptr {
	if in.cookies == nil {
		in.Params() // reads them
	}
	return in.cookies[id]
}

// cAudioPorts is the clap.audio-ports extension: how many audio inputs and
// outputs a plug-in has, and how many channels each carries.
type cAudioPorts struct {
	count uintptr // uint32_t (*)(const clap_plugin_t *, bool is_input)
	get   uintptr // bool (*)(const clap_plugin_t *, uint32_t index, bool is_input, clap_audio_port_info_t *)
}

type cAudioPortInfo struct { // clap_audio_port_info_t; blank fields keep its layout
	_        uint32    // id
	_        [256]byte // name
	_        uint32    // flags
	channels uint32
	_        uintptr // port type
	_        uint32  // in-place pair
}

// audioPort is one port's channels: the samples, and the table of pointers
// to them the plug-in is given.
type audioPort struct {
	chans [][]float32
	ptrs  []uintptr
}

// makePorts makes buffers for every port a plug-in has in one direction.
// A plug-in is free to write to any output it declared and read any input,
// so each must be real memory: one given fewer than it asked for writes
// past the end and takes the helper down. A plug-in that does not say what
// it has gets one stereo port.
func (in *Instance) makePorts(input bool, frames int) ([]audioPort, []cAudioBuffer) {
	shape := []int{2}
	if in.ports != nil && in.ports.count != 0 && in.ports.get != 0 {
		shape = nil
		n := bind[func(uintptr, bool) uint32](in.ports.count)(in.pp, input)
		get := bind[func(uintptr, uint32, bool, *cAudioPortInfo) bool](in.ports.get)
		for i := uint32(0); i < n && i < 64; i++ {
			var info cAudioPortInfo
			ch := 2
			if get(in.pp, i, input, &info) && info.channels <= 64 {
				ch = int(info.channels)
			}
			shape = append(shape, ch)
		}
	}
	ports := make([]audioPort, len(shape))
	bufs := make([]cAudioBuffer, len(shape))
	for i, ch := range shape {
		ports[i].chans, ports[i].ptrs = make([][]float32, ch), make([]uintptr, ch)
		for c := range ports[i].chans {
			ports[i].chans[c] = make([]float32, frames)
			in.pin.Pin(&ports[i].chans[c][0])
			ports[i].ptrs[c] = uintptr(unsafe.Pointer(&ports[i].chans[c][0]))
		}
		bufs[i].channels = uint32(ch)
		if ch > 0 {
			in.pin.Pin(&ports[i].ptrs[0])
			bufs[i].data32 = uintptr(unsafe.Pointer(&ports[i].ptrs[0]))
		}
	}
	if len(bufs) > 0 {
		in.pin.Pin(&bufs[0])
	}
	return ports, bufs
}

// Process runs one block: buf is interleaved stereo, frames long. An
// instrument writes into it; an effect reads it and writes over it.
func (in *Instance) Process(buf []float32, frames int) error {
	if !in.active {
		return errors.New("clap: not active")
	}
	if frames > in.maxFrames || len(buf) < 2*frames {
		return errors.New("clap: block too long")
	}
	for pi, p := range in.inPorts {
		for c, ch := range p.chans {
			switch {
			case pi == 1 && c < 2 && len(in.key) >= 2*frames: // the sidechain
				for i := 0; i < frames; i++ {
					if len(p.chans) == 1 {
						ch[i] = (in.key[2*i] + in.key[2*i+1]) / 2
					} else {
						ch[i] = in.key[2*i+c]
					}
				}
			case pi > 0 || c > 1: // another side input, or beyond stereo: silence
				clear(ch[:frames])
			case len(p.chans) == 1: // a mono plug-in hears both sides
				for i := 0; i < frames; i++ {
					ch[i] = (buf[2*i] + buf[2*i+1]) / 2
				}
			default:
				for i := 0; i < frames; i++ {
					ch[i] = buf[2*i+c]
				}
			}
		}
	}
	in.key = nil // a sidechain is for one block
	for _, p := range in.outPorts {
		for _, ch := range p.chans {
			clear(ch[:frames])
		}
	}
	for i := range in.outC {
		in.outC[i].constantMask = 0
	}
	in.proc.steadyTime, in.proc.frames = in.steady, uint32(frames)
	status := in.fProcess(in.pp, uintptr(unsafe.Pointer(in.proc)))
	in.steady += int64(frames)
	in.clearEvents()
	out := in.outPorts[0].chans
	l, r := out[0], out[0]
	if len(out) > 1 {
		r = out[1]
	}
	for i := 0; i < frames; i++ {
		buf[2*i], buf[2*i+1] = l[i], r[i]
	}
	if status == 0 {
		return fmt.Errorf("clap: %q failed to process", in.info.Name)
	}
	return nil
}

// clearEvents empties the event list for the next block.
func (in *Instance) clearEvents() {
	in.events, in.order, in.nNotes, in.nParams, in.nExprs, in.nMIDI = in.events[:0], in.order[:0], 0, 0, 0, 0
}

// SaveState returns the plug-in's own settings.
func (in *Instance) SaveState() ([]byte, error) {
	if in.state == nil {
		return nil, errors.New("clap: this plug-in does not save its state")
	}
	in.stream = nil
	s := &cStream{ctx: in.id, fn: cbWrite}
	var p runtime.Pinner
	p.Pin(s)
	defer p.Unpin()
	if !bind[func(uintptr, uintptr) bool](in.state.save)(in.pp, uintptr(unsafe.Pointer(s))) {
		return nil, fmt.Errorf("clap: %q would not save", in.info.Name)
	}
	out := in.stream
	in.stream = nil
	return out, nil
}

// LoadState puts saved settings back.
func (in *Instance) LoadState(state []byte) error {
	if in.state == nil {
		return errors.New("clap: this plug-in does not load state")
	}
	in.stream = append([]byte(nil), state...)
	s := &cStream{ctx: in.id, fn: cbRead}
	var p runtime.Pinner
	p.Pin(s)
	defer p.Unpin()
	if !bind[func(uintptr, uintptr) bool](in.state.load)(in.pp, uintptr(unsafe.Pointer(s))) {
		return fmt.Errorf("clap: %q would not load its state", in.info.Name)
	}
	return nil
}

// Close destroys the plug-in.
func (in *Instance) Close() error {
	in.Deactivate()
	if in.pp != 0 {
		bind[func(uintptr)](in.p.destroy)(in.pp)
		in.pp = 0
	}
	liveMu.Lock()
	delete(live, in.id)
	byHost.Delete(uintptr(unsafe.Pointer(in.host)))
	liveMu.Unlock()
	in.pin.Unpin()
	return nil
}

var _ plugin.Instance = (*Instance)(nil)
