//go:build linux && (amd64 || arm64)

// Package vst3 hosts VST3 plug-ins in pure Go, through purego: no C
// compiler, no cgo, and no code from Steinberg's SDK. It is a plugin.Format,
// so susynth-glicol's plug-in host offers VST3 next to CLAP, and everything it
// makes is driven the same way.
//
// VST3 is made of interfaces in the manner of COM: a pointer to an object
// points to a table of functions, each taking the object first. This file
// calls a plug-in's tables by position, in the order the VST3 headers
// declare them, and mirrors the structs they pass byte for byte on 64-bit
// Linux. The plug-in also expects objects from its host (the application,
// a list of the block's events, the block's parameter changes, a stream to
// save into); those are in host.go.
//
// A plug-in should be driven from one goroutine with its OS thread locked,
// as the plug-in host program does.
package vst3

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/susynth/susynth-glicol/internal/plugin"
)

// Supported says whether VST3 plug-ins can be hosted on this system.
const Supported = true

// tuid is an interface's or a class's 16-byte name.
type tuid [16]byte

func iid(a, b, c, d uint32) (t tuid) {
	binary.BigEndian.PutUint32(t[0:], a)
	binary.BigEndian.PutUint32(t[4:], b)
	binary.BigEndian.PutUint32(t[8:], c)
	binary.BigEndian.PutUint32(t[12:], d)
	return t
}

var (
	iidFUnknown         = iid(0x00000000, 0x00000000, 0xC0000000, 0x00000046)
	iidPluginFactory2   = iid(0x0007B650, 0xF24B4C0B, 0xA464EDB9, 0xF00B2ABB)
	iidComponent        = iid(0xE831FF31, 0xF2D54301, 0x928EBBEE, 0x25697802)
	iidAudioProcessor   = iid(0x42043F99, 0xB7DA453C, 0xA569E79D, 0x9AAEC33D)
	iidEditController   = iid(0xDCD7BBE3, 0x7742448D, 0xA874AACC, 0x979C759E)
	iidConnectionPoint  = iid(0x70A4156F, 0x6E6E4026, 0x989148BF, 0xAA60D8D1)
	iidBStream          = iid(0xC3BF6EA2, 0x30994752, 0x9B6BF990, 0x1EE33E9B)
	iidHostApplication  = iid(0x58E595CC, 0xDB2D4969, 0x8B6AAF8C, 0x36A664E5)
	iidComponentHandler = iid(0x93A0BEA3, 0x0BD045DB, 0x8E890B0C, 0xC1E46AC6)
	iidEventList        = iid(0x3A2C4214, 0x346349FE, 0xB2C4F397, 0xB9695A44)
	iidParameterChanges = iid(0xA4779663, 0x0BB64A56, 0xB44384A8, 0x466FEB9D)
	iidParamValueQueue  = iid(0x01263A18, 0xED074F6F, 0x98C9D356, 0x4686F9BA)
	iidUnitInfo         = iid(0x3D4BD6B5, 0x913A4FD2, 0xA886E768, 0xA5EB92C1)
)

// Results a call gives back, and the constants the calls take.
const (
	resultOK    = 0
	resultFalse = 1
	noInterface = 0xFFFFFFFF // -1

	mediaAudio, mediaEvent = 0, 1
	dirInput, dirOutput    = 0, 1
	sample32               = 0
	modeRealtime           = 0
	modeOffline            = 2
	eventNoteOn            = 0
	eventNoteOff           = 1
	ctxPlaying             = 1 << 1
	ctxTempoValid          = 1 << 10
	stereo                 = 3 // left and right
)

// Positions in the function tables, as the headers declare them. Every
// interface starts with queryInterface, addRef, release.
const (
	fnQuery, fnAddRef, fnRelease = 0, 1, 2
	fnInitialize, fnTerminate    = 3, 4 // IPluginBase

	fnFactoryInfo, fnCountClasses, fnClassInfo, fnCreate, fnClassInfo2 = 3, 4, 5, 6, 7

	fnControllerClass, fnBusCount, fnBusInfo, fnActivateBus, fnSetActive, fnCompSetState, fnCompGetState = 5, 7, 8, 10, 11, 12, 13

	fnSetupProcessing, fnSetProcessing, fnProcess = 7, 8, 9

	fnCtrlSetComponentState, fnCtrlSetState, fnCtrlGetState, fnParamCount, fnParamInfo = 5, 6, 7, 8, 9
	fnGetParam, fnSetParam, fnSetHandler                                               = 14, 15, 16

	fnConnect, fnDisconnect = 3, 4
)

// The structs, as on 64-bit Linux (sizes and offsets checked against the
// VST 3 headers).

type cFactoryInfo struct { // 452 bytes
	vendor [64]byte
	url    [256]byte
	email  [128]byte
	flags  int32
}

type cClassInfo2 struct { // 440 bytes; its first 116 are PClassInfo
	cid           tuid
	cardinality   int32
	category      [32]byte
	name          [64]byte
	classFlags    uint32
	subCategories [128]byte
	vendor        [64]byte
	version       [64]byte
	sdkVersion    [64]byte
}

type cBusInfo struct { // 276 bytes
	mediaType, direction, channelCount int32
	name                               [128]uint16
	busType                            int32
	flags                              uint32
}

type cProcessSetup struct { // 24 bytes
	processMode, sampleSize, maxSamples int32
	_                                   int32
	sampleRate                          float64
}

type cAudioBus struct { // 24 bytes
	numChannels  int32
	_            int32
	silenceFlags uint64
	channels     uintptr // float **
}

type cProcessData struct { // 80 bytes
	processMode, sampleSize, numSamples, numInputs, numOutputs int32
	_                                                          int32
	inputs, outputs                                            uintptr
	inParams, outParams                                        uintptr
	inEvents, outEvents                                        uintptr
	context                                                    uintptr
}

type cEvent struct { // 48 bytes
	busIndex, sampleOffset int32
	ppq                    float64
	flags, kind            uint16
	_                      uint32
	// the note, laid out for a note-on: channel, pitch, tuning, velocity,
	// length, id. A note-off's is channel, pitch, velocity, id, tuning.
	channel, pitch int16
	f1             float32 // on: tuning; off: velocity
	f2             float32 // on: velocity; off: (the id, as bits)
	i1             int32   // on: length; off: tuning, as bits
	i2             int32   // on: id
	_              uint32
}

type cParamInfo struct { // 792 bytes
	id                       uint32
	title, shortTitle, units [128]uint16
	stepCount                int32
	defaultValue             float64
	unitID                   int32
	flags                    int32
}

type cProcessContext struct { // 112 bytes
	state              uint32
	_                  uint32
	sampleRate         float64
	projectTimeSamples int64
	systemTime         int64
	continuousSamples  int64
	projectTimeMusic   float64
	barPositionMusic   float64
	cycleStart         float64
	cycleEnd           float64
	tempo              float64
	sigNum, sigDenom   int32
	chord              [8]byte
	smpteSubframes     int32
	frameRate          [8]byte
	samplesToNextClock int32
}

func init() {
	// the layouts above are only right if they are these sizes
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		{"PFactoryInfo", unsafe.Sizeof(cFactoryInfo{}), 452}, {"PClassInfo2", unsafe.Sizeof(cClassInfo2{}), 440},
		{"BusInfo", unsafe.Sizeof(cBusInfo{}), 276}, {"ProcessSetup", unsafe.Sizeof(cProcessSetup{}), 24},
		{"AudioBusBuffers", unsafe.Sizeof(cAudioBus{}), 24}, {"ProcessData", unsafe.Sizeof(cProcessData{}), 80},
		{"Event", unsafe.Sizeof(cEvent{}), 48}, {"ParameterInfo", unsafe.Sizeof(cParamInfo{}), 792},
		{"ProcessContext", unsafe.Sizeof(cProcessContext{}), 112},
		{"ProcessData.inputs", unsafe.Offsetof(cProcessData{}.inputs), 24}, {"Event.note", unsafe.Offsetof(cEvent{}.channel), 24},
		{"ParameterInfo.defaultValue", unsafe.Offsetof(cParamInfo{}.defaultValue), 776}, {"ProcessContext.tempo", unsafe.Offsetof(cProcessContext{}.tempo), 72},
		{"PClassInfo2.subCategories", unsafe.Offsetof(cClassInfo2{}.subCategories), 120},
	} {
		if c.got != c.want {
			panic(fmt.Sprintf("vst3: %s is %d bytes here, the format says %d", c.name, c.got, c.want))
		}
	}
}

// cptr turns an address the plug-in gave us into a pointer, in a way go vet
// accepts: the memory is the plug-in's, not Go's.
func cptr(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

// method is entry i of an object's function table.
func method(obj uintptr, i int) uintptr {
	table := *(*uintptr)(cptr(obj))
	return *(*uintptr)(cptr(table + uintptr(i)*unsafe.Sizeof(uintptr(0))))
}

// call calls method i of obj with whole-number and pointer arguments and
// gives its result as the 32-bit number VST3 results are.
func call(obj uintptr, i int, args ...uintptr) int32 {
	all := make([]uintptr, 0, 6)
	all = append(append(all, obj), args...)
	r, _, _ := purego.SyscallN(method(obj, i), all...)
	return int32(uint32(r))
}

func bind[T any](fn uintptr) T {
	var f T
	purego.RegisterFunc(&f, fn)
	return f
}

// query asks an object for another of its interfaces (0: it has none).
func query(obj uintptr, id *tuid) uintptr {
	var out uintptr
	if call(obj, fnQuery, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&out))) != resultOK {
		return 0
	}
	return out
}

func release(obj uintptr) {
	if obj != 0 {
		call(obj, fnRelease)
	}
}

func cstring(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func str16(u []uint16) string {
	for i, c := range u {
		if c == 0 {
			return string(utf16.Decode(u[:i]))
		}
	}
	return string(utf16.Decode(u))
}

// Lib is one loaded .vst3: its code and its factory.
type Lib struct {
	path    string
	handle  uintptr
	factory uintptr
	exit    uintptr
	vendor  string
	classes []class
}

type class struct {
	info plugin.Info
	cid  tuid
}

// ErrNotVST3 means the file loaded but is not a VST3 plug-in.
var ErrNotVST3 = errors.New("vst3: not a VST3 plug-in")

// binary is the code inside a .vst3 bundle for this machine, or the path
// itself for the old single-file kind.
func binaryPath(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return path, nil
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	so := filepath.Join(path, "Contents", arch+"-linux", name+".so")
	if _, err := os.Stat(so); err != nil {
		return "", fmt.Errorf("vst3: %s has no code for this machine (%s-linux)", filepath.Base(path), arch)
	}
	return so, nil
}

// Open loads a .vst3 bundle (or single file) and reads what is in it.
func Open(path string) (*Lib, error) {
	so, err := binaryPath(path)
	if err != nil {
		return nil, err
	}
	h, err := purego.Dlopen(so, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("vst3: %w", err)
	}
	get, err := purego.Dlsym(h, "GetPluginFactory")
	if err != nil {
		purego.Dlclose(h)
		return nil, ErrNotVST3
	}
	l := &Lib{path: path, handle: h}
	if entry, err := purego.Dlsym(h, "ModuleEntry"); err == nil {
		if r, _, _ := purego.SyscallN(entry, h); r&0xff == 0 {
			purego.Dlclose(h)
			return nil, fmt.Errorf("vst3: %s would not start", filepath.Base(path))
		}
	}
	l.exit, _ = purego.Dlsym(h, "ModuleExit")
	l.factory, _, _ = purego.SyscallN(get)
	if l.factory == 0 {
		l.Close()
		return nil, ErrNotVST3
	}
	l.read()
	return l, nil
}

// read lists the factory's audio classes.
func (l *Lib) read() {
	var fi cFactoryInfo
	if call(l.factory, fnFactoryInfo, uintptr(unsafe.Pointer(&fi))) == resultOK {
		l.vendor = cstring(fi.vendor[:])
	}
	f2 := query(l.factory, &iidPluginFactory2)
	defer release(f2)
	n := int(call(l.factory, fnCountClasses))
	for i := 0; i < n && i < 4096; i++ {
		var ci cClassInfo2
		ok := false
		if f2 != 0 {
			ok = call(f2, fnClassInfo2, uintptr(i), uintptr(unsafe.Pointer(&ci))) == resultOK
		}
		if !ok { // the older, shorter description: the first 116 bytes
			ci = cClassInfo2{}
			if call(l.factory, fnClassInfo, uintptr(i), uintptr(unsafe.Pointer(&ci))) != resultOK {
				continue
			}
			ci.classFlags, ci.subCategories, ci.vendor = 0, [128]byte{}, [64]byte{}
		}
		if cstring(ci.category[:]) != "Audio Module Class" {
			continue
		}
		kind := plugin.Effect
		if strings.Contains(cstring(ci.subCategories[:]), "Instrument") {
			kind = plugin.Instrument
		}
		vendor := cstring(ci.vendor[:])
		if vendor == "" {
			vendor = l.vendor
		}
		l.classes = append(l.classes, class{cid: ci.cid, info: plugin.Info{Format: "vst3", ID: strings.ToUpper(hex.EncodeToString(ci.cid[:])),
			Name: cstring(ci.name[:]), Vendor: vendor, Kind: kind, Path: l.path,
			Features: strings.FieldsFunc(cstring(ci.subCategories[:]), func(r rune) bool { return r == '|' })}})
	}
}

// Plugins lists the instruments and effects in the file.
func (l *Lib) Plugins() []plugin.Info {
	out := make([]plugin.Info, len(l.classes))
	for i, c := range l.classes {
		out[i] = c.info
	}
	return out
}

// Close unloads the file. Its instances must be closed first.
func (l *Lib) Close() error {
	release(l.factory)
	l.factory = 0
	if l.exit != 0 {
		purego.SyscallN(l.exit)
		l.exit = 0
	}
	// the code is left loaded: plug-ins often leave threads and static data
	// behind, and unloading under them crashes the host
	return nil
}

// Instance is one running plug-in.
type Instance struct {
	wantRestart atomic.Bool // the plug-in has asked to be switched off and on (restartComponent)
	lib         *Lib
	info        plugin.Info
	id          uintptr

	comp, proc, ctrl uintptr // its three interfaces
	compCP, ctrlCP   uintptr // and how its two halves talk, when it has two
	ownCtrl          bool    // the controller is an object of its own

	host    *hostObjects
	pin     runtime.Pinner
	params  []plugin.Param
	isInst  bool
	offline bool
	active  bool
	maxN    int
	rate    float64
	pos     int64
	inBus   []busBuffers
	outBus  []busBuffers
	inC     []cAudioBus
	outC    []cAudioBus
	data    *cProcessData
	ctx     *cProcessContext
	process func(uintptr, uintptr) int32
	setPar  func(uintptr, uint32, float64) int32
	getPar  func(uintptr, uint32) float64
	parText func(uintptr, uint32, float64, *[128]uint16) int32
	// prog is the control that picks one of the plug-in's own programs
	// (kIsProgramChange), and progSteps its steps (programs less one);
	// hasProg is false for a plug-in with none
	prog      uint32
	progSteps int
	hasProg   bool
}

// busBuffers is one bus's channels: the samples and the table of pointers
// to them that the plug-in is given.
type busBuffers struct {
	chans [][]float32
	ptrs  []uintptr
}

// New makes the plug-in with this id (as Plugins lists it; "" for the
// first in the file).
func (l *Lib) New(id string) (*Instance, error) {
	var c *class
	for i := range l.classes {
		if id == "" || strings.EqualFold(l.classes[i].info.ID, id) {
			c = &l.classes[i]
			break
		}
	}
	if c == nil {
		return nil, fmt.Errorf("vst3: no plug-in %q in %s", id, filepath.Base(l.path))
	}
	in := &Instance{lib: l, info: c.info, isInst: c.info.Kind == plugin.Instrument}
	in.host = newHostObjects(in)
	in.id = in.host.id
	fail := func(err error) (*Instance, error) {
		in.Close()
		return nil, err
	}
	if call(l.factory, fnCreate, uintptr(unsafe.Pointer(&c.cid)), uintptr(unsafe.Pointer(&iidComponent)), uintptr(unsafe.Pointer(&in.comp))) != resultOK || in.comp == 0 {
		return fail(fmt.Errorf("vst3: %q could not be made", c.info.Name))
	}
	if call(in.comp, fnInitialize, in.host.app()) != resultOK {
		return fail(fmt.Errorf("vst3: %q would not start", c.info.Name))
	}
	if in.proc = query(in.comp, &iidAudioProcessor); in.proc == 0 {
		return fail(fmt.Errorf("vst3: %q makes no sound", c.info.Name))
	}
	// the controls are either on the same object or on a second one the
	// component names
	if in.ctrl = query(in.comp, &iidEditController); in.ctrl == 0 {
		var cc tuid
		if call(in.comp, fnControllerClass, uintptr(unsafe.Pointer(&cc))) == resultOK && cc != (tuid{}) {
			call(l.factory, fnCreate, uintptr(unsafe.Pointer(&cc)), uintptr(unsafe.Pointer(&iidEditController)), uintptr(unsafe.Pointer(&in.ctrl)))
			if in.ctrl != 0 {
				if call(in.ctrl, fnInitialize, in.host.app()) != resultOK {
					release(in.ctrl)
					in.ctrl = 0
				} else {
					in.ownCtrl = true
				}
			}
		}
	}
	if in.ctrl != 0 {
		call(in.ctrl, fnSetHandler, in.host.handler())
		if in.ownCtrl {
			in.compCP, in.ctrlCP = query(in.comp, &iidConnectionPoint), query(in.ctrl, &iidConnectionPoint)
			if in.compCP != 0 && in.ctrlCP != 0 {
				call(in.compCP, fnConnect, in.ctrlCP)
				call(in.ctrlCP, fnConnect, in.compCP)
			}
			// the controller starts from the component's settings
			if st := in.getState(in.comp, fnCompGetState); st != nil {
				in.setState(in.ctrl, fnCtrlSetComponentState, st)
			}
		}
		in.setPar = bind[func(uintptr, uint32, float64) int32](method(in.ctrl, fnSetParam))
		in.getPar = bind[func(uintptr, uint32) float64](method(in.ctrl, fnGetParam))
		in.readParams()
	}
	in.process = bind[func(uintptr, uintptr) int32](method(in.proc, fnProcess))
	return in, nil
}

func (in *Instance) readParams() {
	n := int(call(in.ctrl, fnParamCount))
	in.params = in.params[:0]
	units := in.unitPaths()
	for i := 0; i < n && i < 1<<16; i++ {
		var pi cParamInfo
		if call(in.ctrl, fnParamInfo, uintptr(i), uintptr(unsafe.Pointer(&pi))) != resultOK {
			continue
		}
		const hidden, readOnly, programChange = 1 << 4, 1 << 1, 1 << 15
		if pi.flags&programChange != 0 { // picked by name, as a preset (Presets)
			if !in.hasProg {
				in.prog, in.progSteps, in.hasProg = pi.id, int(pi.stepCount), true
			}
			continue
		}
		if pi.flags&(hidden|readOnly) != 0 {
			continue
		}
		pm := plugin.Param{ID: pi.id, Name: str16(pi.title[:]), Min: 0, Max: 1, Default: pi.defaultValue}
		pm.Group = units[pi.unitID]
		if pi.stepCount > 0 {
			pm.Steps = int(pi.stepCount)
			pm.Flags |= plugin.FlagStepped
		}
		const wrap, bypass = 1 << 2, 1 << 16
		if pi.flags&wrap != 0 {
			pm.Flags |= plugin.FlagPeriodic
		}
		if pi.flags&bypass != 0 {
			pm.Flags |= plugin.FlagBypass
		}
		in.params = append(in.params, pm)
	}
}

// cUnitInfo is Steinberg::Vst::UnitInfo.
type cUnitInfo struct {
	id, parent int32
	name       [128]uint16
	programs   int32
}

// unitPaths is each unit's path from the top ("Oscillators/Osc 1"), by its
// id: how a plug-in files its controls. The root unit has no name here.
func (in *Instance) unitPaths() map[int32]string {
	u := query(in.ctrl, &iidUnitInfo)
	if u == 0 {
		return nil
	}
	defer release(u)
	const fnUnitCount, fnUnitInfo = 3, 4
	n := int(call(u, fnUnitCount))
	type unit struct {
		parent int32
		name   string
	}
	us := map[int32]unit{}
	for i := 0; i < n && i < 4096; i++ {
		var ui cUnitInfo
		if call(u, fnUnitInfo, uintptr(i), uintptr(unsafe.Pointer(&ui))) == resultOK {
			us[ui.id] = unit{ui.parent, str16(ui.name[:])}
		}
	}
	out := map[int32]string{}
	for id := range us {
		var parts []string
		for at, hops := id, 0; at != 0 && hops < 16; hops++ { // 0 is the root unit
			x, ok := us[at]
			if !ok {
				break
			}
			if x.name != "" {
				parts = append([]string{x.name}, parts...)
			}
			at = x.parent
		}
		out[id] = strings.Join(parts, "/")
	}
	return out
}

// TextValue is plugin.Valuer's: the value (0 to 1) the plug-in reads from
// words.
func (in *Instance) TextValue(id uint32, s string) (float64, bool) {
	if in.ctrl == 0 {
		return 0, false
	}
	const fnParamValueByString = 11
	var buf [128]uint16
	copy(buf[:127], utf16.Encode([]rune(s)))
	var v float64
	if bind[func(uintptr, uint32, *[128]uint16, *float64) int32](method(in.ctrl, fnParamValueByString))(in.ctrl, id, &buf, &v) != resultOK {
		return 0, false
	}
	return v, true
}

// ValueText is plugin.Texter's: the plug-in's words for a value (0 to 1).
func (in *Instance) ValueText(id uint32, v float64) (string, bool) {
	if in.ctrl == 0 {
		return "", false
	}
	if in.parText == nil {
		const fnParamStringByValue = 10
		in.parText = bind[func(uintptr, uint32, float64, *[128]uint16) int32](method(in.ctrl, fnParamStringByValue))
	}
	var buf [128]uint16
	if in.parText(in.ctrl, id, v, &buf) != resultOK {
		return "", false
	}
	return str16(buf[:]), true
}

// Info is plugin.Instance's.
func (in *Instance) Info() plugin.Info { return in.info }

// Params lists the controls. A VST3 control always runs from 0 to 1.
func (in *Instance) Params() []plugin.Param { return append([]plugin.Param(nil), in.params...) }

// Value reads a control (0 to 1).
func (in *Instance) Value(id uint32) (float64, bool) {
	if in.ctrl == 0 {
		return 0, false
	}
	return in.getPar(in.ctrl, id), true
}

// buses makes buffers for every bus in one direction and turns on the
// first, the main one.
func (in *Instance) buses(dir int, frames int) ([]busBuffers, []cAudioBus) {
	n := int(call(in.comp, fnBusCount, mediaAudio, uintptr(dir)))
	if n < 0 || n > 64 {
		n = 0
	}
	bb := make([]busBuffers, n)
	cb := make([]cAudioBus, n)
	for i := range bb {
		var bi cBusInfo
		chans := 2
		if call(in.comp, fnBusInfo, mediaAudio, uintptr(dir), uintptr(i), uintptr(unsafe.Pointer(&bi))) == resultOK && bi.channelCount >= 0 && bi.channelCount <= 64 {
			chans = int(bi.channelCount)
		}
		on := uintptr(0)
		if i == 0 {
			on = 1
		}
		call(in.comp, fnActivateBus, mediaAudio, uintptr(dir), uintptr(i), on)
		bb[i].chans, bb[i].ptrs = make([][]float32, chans), make([]uintptr, chans)
		for c := range bb[i].chans {
			bb[i].chans[c] = make([]float32, frames)
			in.pin.Pin(&bb[i].chans[c][0])
			bb[i].ptrs[c] = uintptr(unsafe.Pointer(&bb[i].chans[c][0]))
		}
		cb[i].numChannels = int32(chans)
		if chans > 0 {
			in.pin.Pin(&bb[i].ptrs[0])
			cb[i].channels = uintptr(unsafe.Pointer(&bb[i].ptrs[0]))
		}
	}
	if n > 0 {
		in.pin.Pin(&cb[0])
	}
	return bb, cb
}

// Activate is plugin.Instance's.
func (in *Instance) Activate(rate float64, maxFrames int) error {
	if in.active {
		in.Deactivate()
	}
	if maxFrames <= 0 || maxFrames > 1<<16 {
		return errors.New("vst3: bad block length")
	}
	in.rate, in.maxN = rate, maxFrames
	in.inBus, in.inC = in.buses(dirInput, maxFrames)
	in.outBus, in.outC = in.buses(dirOutput, maxFrames)
	if len(in.outBus) == 0 || len(in.outBus[0].chans) == 0 {
		return fmt.Errorf("vst3: %q has no sound output", in.info.Name)
	}
	// its notes come in on the first event bus
	if int(call(in.comp, fnBusCount, mediaEvent, dirInput)) > 0 {
		call(in.comp, fnActivateBus, mediaEvent, dirInput, 0, 1)
	}
	mode := int32(modeRealtime)
	if in.offline {
		mode = modeOffline
	}
	setup := &cProcessSetup{processMode: mode, sampleSize: sample32, maxSamples: int32(maxFrames), sampleRate: rate}
	if call(in.proc, fnSetupProcessing, uintptr(unsafe.Pointer(setup))) != resultOK {
		return fmt.Errorf("vst3: %q would not take %g Hz in blocks of %d", in.info.Name, rate, maxFrames)
	}
	in.ctx = &cProcessContext{sampleRate: rate, tempo: 120, sigNum: 4, sigDenom: 4, state: ctxPlaying | ctxTempoValid}
	in.data = &cProcessData{processMode: mode, sampleSize: sample32,
		numInputs: int32(len(in.inC)), numOutputs: int32(len(in.outC)),
		inParams: in.host.changes(), inEvents: in.host.events()}
	in.pin.Pin(in.ctx)
	in.pin.Pin(in.data)
	in.data.context = uintptr(unsafe.Pointer(in.ctx))
	if len(in.inC) > 0 {
		in.data.inputs = uintptr(unsafe.Pointer(&in.inC[0]))
	}
	in.data.outputs = uintptr(unsafe.Pointer(&in.outC[0]))
	if call(in.comp, fnSetActive, 1) != resultOK {
		return fmt.Errorf("vst3: %q would not switch on", in.info.Name)
	}
	call(in.proc, fnSetProcessing, 1) // some answer "not implemented", which is fine
	in.active, in.pos = true, 0
	return nil
}

// SetOffline is plugin.Offliner's: from the next Activate, the plug-in is
// told it renders to a file.
func (in *Instance) SetOffline(offline bool) { in.offline = offline }

// fnGetLatency is IAudioProcessor::getLatencySamples.
const fnGetLatency = 6

// Latency is how many frames late the plug-in's sound comes out.
func (in *Instance) Latency() int {
	if in.proc == 0 {
		return 0
	}
	return int(min(uint32(call(in.proc, fnGetLatency)), 1<<20))
}

// Idle is plugin.Asker's: a VST3 plug-in has nothing to be called for.
func (in *Instance) Idle() {}

// Restart is plugin.Asker's: it switches the plug-in off and on again if
// it has asked for that (restartComponent: its delay has changed, say),
// and reports whether it did. Latency is right afterwards.
func (in *Instance) Restart() (bool, error) {
	if !in.wantRestart.Swap(false) || !in.active {
		return false, nil
	}
	rate, frames := in.rate, in.maxN
	in.Deactivate()
	return true, in.Activate(rate, frames)
}

// Deactivate is plugin.Instance's.
func (in *Instance) Deactivate() {
	if !in.active {
		return
	}
	call(in.proc, fnSetProcessing, 0)
	call(in.comp, fnSetActive, 0)
	in.active = false
}

// Note is plugin.Instance's.
func (in *Instance) Note(on bool, key int, velocity float64, at int) {
	e := cEvent{sampleOffset: int32(at), kind: eventNoteOff, pitch: int16(key), f1: float32(velocity), f2: fromBits(-1)}
	if on {
		e = cEvent{sampleOffset: int32(at), kind: eventNoteOn, pitch: int16(key), f2: float32(velocity), i2: -1}
	}
	in.host.addEvent(e)
}

func fromBits(i int32) float32 { return *(*float32)(unsafe.Pointer(&i)) }

// SetParam is plugin.Instance's: value is 0 to 1.
func (in *Instance) SetParam(id uint32, value float64, at int) {
	value = max(0, min(1, value))
	in.host.addPoint(id, int32(at), value)
	if in.ctrl != 0 {
		in.setPar(in.ctrl, id, value)
	}
}

// Process is plugin.Instance's.
func (in *Instance) Process(buf []float32, frames int) error {
	if !in.active {
		return errors.New("vst3: not active")
	}
	if frames > in.maxN || len(buf) < 2*frames {
		return errors.New("vst3: block too long")
	}
	for _, b := range in.inBus {
		for c, ch := range b.chans {
			for i := 0; i < frames; i++ {
				ch[i] = buf[2*i+min(c, 1)]
			}
		}
	}
	for _, b := range in.outBus {
		for _, ch := range b.chans {
			clear(ch[:frames])
		}
	}
	for i := range in.outC {
		in.outC[i].silenceFlags = 0
	}
	in.host.sortEvents()
	in.data.numSamples = int32(frames)
	in.ctx.projectTimeSamples, in.ctx.continuousSamples = in.pos, in.pos
	in.ctx.projectTimeMusic = float64(in.pos) / in.rate * in.ctx.tempo / 60
	status := in.process(in.proc, uintptr(unsafe.Pointer(in.data)))
	in.pos += int64(frames)
	in.host.clearBlock()
	out := in.outBus[0].chans
	l, r := out[0], out[0]
	if len(out) > 1 {
		r = out[1]
	}
	for i := 0; i < frames; i++ {
		buf[2*i], buf[2*i+1] = l[i], r[i]
	}
	if status != resultOK {
		return fmt.Errorf("vst3: %q failed to process", in.info.Name)
	}
	return nil
}

func (in *Instance) getState(obj uintptr, fn int) []byte {
	in.host.streamBuf, in.host.streamPos = nil, 0
	if call(obj, fn, in.host.stream()) != resultOK {
		return nil
	}
	out := in.host.streamBuf
	in.host.streamBuf = nil
	if out == nil {
		out = []byte{}
	}
	return out
}

func (in *Instance) setState(obj uintptr, fn int, st []byte) bool {
	in.host.streamBuf, in.host.streamPos = st, 0
	ok := call(obj, fn, in.host.stream()) == resultOK
	in.host.streamBuf = nil
	return ok
}

// SaveState is plugin.Instance's: the component's settings, then the
// controller's.
func (in *Instance) SaveState() ([]byte, error) {
	comp := in.getState(in.comp, fnCompGetState)
	if comp == nil {
		return nil, fmt.Errorf("vst3: %q would not save", in.info.Name)
	}
	var ctrl []byte
	if in.ctrl != 0 {
		ctrl = in.getState(in.ctrl, fnCtrlGetState)
	}
	return JoinState(comp, ctrl), nil
}

// LoadState is plugin.Instance's.
func (in *Instance) LoadState(state []byte) error {
	comp, ctrl, err := SplitState(state)
	if err != nil {
		return err
	}
	if !in.setState(in.comp, fnCompSetState, comp) {
		return fmt.Errorf("vst3: %q would not load its settings", in.info.Name)
	}
	if in.ctrl != 0 {
		in.setState(in.ctrl, fnCtrlSetComponentState, comp)
		if len(ctrl) > 0 {
			in.setState(in.ctrl, fnCtrlSetState, ctrl)
		}
	}
	return nil
}

// Close is plugin.Instance's.
func (in *Instance) Close() error {
	in.Deactivate()
	if in.compCP != 0 && in.ctrlCP != 0 {
		call(in.compCP, fnDisconnect, in.ctrlCP)
		call(in.ctrlCP, fnDisconnect, in.compCP)
	}
	release(in.compCP)
	release(in.ctrlCP)
	if in.ctrl != 0 {
		call(in.ctrl, fnSetHandler, 0)
		if in.ownCtrl {
			call(in.ctrl, fnTerminate)
		}
		release(in.ctrl)
	}
	release(in.proc)
	if in.comp != 0 {
		call(in.comp, fnTerminate)
		release(in.comp)
	}
	in.comp, in.proc, in.ctrl, in.compCP, in.ctrlCP = 0, 0, 0, 0, 0
	in.host.close()
	in.pin.Unpin()
	return nil
}
