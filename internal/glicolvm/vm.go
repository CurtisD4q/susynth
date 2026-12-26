// Package glicolvm runs Glicol's engine (Rust, compiled to WebAssembly)
// inside a wazero sandbox: the engine file it is given, whoever carries
// it. It knows how that engine is asked, and nothing of the language's
// reader. Glicol makes the sound
// itself: Go hands it code and takes back blocks of stereo audio.
//
// The sandbox has no network, no file system and no clock of its own, so
// the same code, tempo and seed always give the same sound.
package glicolvm

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// Error is code Glicol refused. What was playing carries on.
type Error struct {
	Line, Col int // from 1; 0 when the error has no place in the code
	Text      string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Col, e.Text)
	}
	return e.Text
}

// VM is one Glicol engine. It is not safe for use from several goroutines
// at once.
type VM struct {
	ctx context.Context
	rt  wazero.Runtime
	mod api.Module

	alloc, free, update, errPtr, process, setBPM, addSample    api.Function
	clear, waitBar, generation, chainCount, namesPtr, namesLen api.Function
	fixedFilters                                               api.Function
	fixed                                                      bool                   // hpf and lpf as fixed (Update)
	fixedIn                                                    func(code string) bool // Options.Fixed
	tapsPtr, noteCount, notesPtr, voicesPtr, voicesLen         api.Function
	inputPtr, send                                             api.Function
	// notes played by hand: where they are written (nil in an engine
	// built before it had the buses), how many buses, those waiting for
	// the next block, and the bus the next note takes
	livePtr  api.Function
	liveN    int
	liveWait []liveNote
	liveNext int

	// input, when set, gives each block's input (interleaved stereo, one
	// block of frames) for ~input; planar is the block as Glicol takes it
	input  func(dst []float32)
	inBuf  []float32
	planar []byte

	block   int    // frames in one of Glicol's blocks
	version string // the Glicol it is

	// The last block made, and how much of it has been taken: mix is the
	// whole sound, taps each heard chain's own, in the order of names.
	mix   []float32
	taps  [][]float32
	names []string
	pos   int // frames of the block already taken
	have  bool
	gen   uint32
	taken uint32 // how many times new code has been taken in

	// panMoved: where a message for a rewritten pan's number goes now
	// (portable), for the code Glicol last took
	panMoved map[panAt]string

	out    [][]float32 // Chains' buffers, kept between calls
	outFor []string

	// renameBefore names chains differently until the code waiting is
	// taken in (RenameUntilTaken), as of generation renameGen
	renameBefore map[string]string
	renameGen    uint32

	// The notes of the last block (frame in it, chain, note, seq), what
	// plays each seq, and the notes the last Chains call took.
	blockNotes []blockNote
	notesRaw   []float32 // the engine's notes of a block, as it gives them
	mixAt      uint32    // where the last block's whole sound is, in the engine
	mixRead    bool      // mix has it
	voices     []voice
	notesOut   []Note

	notNumbers int64
}

// Note is one note a seq played: which heard chain it is heard in, the
// frame it starts on (counted from the start of the last Chains call), the
// MIDI note (it may have a fraction) and what plays it: the node after the
// seq (sawsynth, squsynth, trisynth, bd, sn, hh, psampler), or sp:NAME for a
// sample.
type Note struct {
	Chain string
	Frame int
	Note  float64
	Voice string
	// Length is how long a synth's note sounds, in seconds (its attack and
	// decay); 0 when it is not known.
	Length float64
}

// voice is what plays a seq's notes.
type voice struct {
	name   string
	length float64
}

type blockNote struct {
	frame, chain, seq int
	note              float64
}

// Options are what an engine starts with.
type Options struct {
	SampleRate int     // frames a second
	BPM        float64 // beats a minute; Glicol's seq plays one bar of four beats
	Seed       uint32  // for noise and choose
	// CacheDir, when set, keeps the compiled engine so later starts are
	// quick.
	CacheDir string
	// Engine is the engine to run: a WebAssembly file's bytes, as they are
	// or gzipped. Version is the Glicol it is to be: it must say it is.
	Engine  []byte
	Version string
	// Fixed reports whether code asks for hpf and lpf as Glicol has fixed
	// them ("// glicol: fixed"); nil: none does. It is asked as code is
	// given, which may be on the thread that renders: it asks no module.
	Fixed func(code string) bool
}

// unzipped is an engine's bytes as WebAssembly: gz as it is, or what it
// holds if it is gzipped.
func unzipped(gz []byte) ([]byte, error) {
	if len(gz) < 2 || gz[0] != 0x1f || gz[1] != 0x8b {
		return gz, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// maxPages is the most memory an engine may take: 512 MB, as a module's
// reader may. One that asks for more fails, and that is said (a variable so
// a test can make it small).
var maxPages uint32 = 8192

// New starts an engine with no code and no samples.
func New(ctx context.Context, o Options) (*VM, error) { return startVM(ctx, o, false) }

// startVM is New; mended says that a damaged file of the cache has been
// deleted for it.
func startVM(ctx context.Context, o Options, mended bool) (*VM, error) {
	if len(o.Engine) == 0 {
		return nil, errors.New("no engine file was given to play with")
	}
	wasm, err := unzipped(o.Engine)
	if err != nil {
		return nil, err
	}
	// The engine is on the audio path: the runtime is not asked to stop a
	// call when its context is done (WithCloseOnContextDone), which costs
	// about four times the engine's speed. An engine that never comes back
	// from a call is therefore not stopped: see internal/modengine.
	rt := wazero.NewRuntimeWithConfig(ctx, wasmcache.With(wazero.NewRuntimeConfig().WithMemoryLimitPages(maxPages), o.CacheDir))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		rt.Close(ctx)
		return nil, err
	}
	// No arguments, environment, files, or real clock or randomness: wazero's
	// defaults for those are fixed, which is what keeps renders the same.
	mod, err := rt.InstantiateWithConfig(ctx, wasm, wazero.NewModuleConfig().WithName("glicol"))
	if err != nil {
		rt.Close(ctx)
		if !mended && wasmcache.Mended(err, o.CacheDir) {
			return startVM(ctx, o, true)
		}
		if o.CacheDir != "" && wasmcache.Failed(err) {
			o.CacheDir = "" // no room to keep it, say: it plays all the same
			return startVM(ctx, o, mended)
		}
		return nil, err
	}
	v := &VM{ctx: ctx, rt: rt, mod: mod, version: o.Version, fixedIn: o.Fixed}
	for name, f := range map[string]*api.Function{
		"gl_alloc": &v.alloc, "gl_free": &v.free, "gl_update": &v.update, "gl_error": &v.errPtr,
		"gl_process": &v.process, "gl_set_bpm": &v.setBPM, "gl_add_sample": &v.addSample,
		"gl_clear": &v.clear, "gl_wait_for_bar": &v.waitBar, "gl_generation": &v.generation,
		"gl_chain_count": &v.chainCount, "gl_chain_names": &v.namesPtr, "gl_chain_names_len": &v.namesLen,
		"gl_taps": &v.tapsPtr, "gl_note_count": &v.noteCount, "gl_notes": &v.notesPtr,
		"gl_voices": &v.voicesPtr, "gl_voices_len": &v.voicesLen,
		"gl_input": &v.inputPtr, "gl_send": &v.send, "gl_fixed_filters": &v.fixedFilters,
	} {
		if *f = mod.ExportedFunction(name); *f == nil {
			rt.Close(ctx)
			return nil, fmt.Errorf("glicol engine has no %s", name)
		}
	}
	if v.livePtr = mod.ExportedFunction("gl_live"); v.livePtr != nil {
		if n := mod.ExportedFunction("gl_live_count"); n != nil {
			if r, err := n.Call(ctx); err == nil {
				v.liveN = int(r[0])
			}
		}
	}
	if _, err := mod.ExportedFunction("gl_init").Call(ctx, uint64(o.SampleRate), api.EncodeF32(float32(o.BPM)), uint64(o.Seed)); err != nil {
		rt.Close(ctx)
		return nil, err
	}
	r, err := mod.ExportedFunction("gl_block").Call(ctx)
	if err != nil || r[0] == 0 {
		rt.Close(ctx)
		return nil, errors.Join(errors.New("glicol engine gave no block size"), err)
	}
	v.block = int(r[0])
	// the engine says which Glicol it was built on: the one asked for
	if is, err := v.engineVersion(); err != nil || is != o.Version {
		rt.Close(ctx)
		return nil, errors.Join(fmt.Errorf("the engine for Glicol %s says it is %q", o.Version, is), err)
	}
	return v, nil
}

// engineVersion is the Glicol the engine says it was built on.
func (v *VM) engineVersion() (string, error) {
	ptr, size := v.mod.ExportedFunction("gl_version"), v.mod.ExportedFunction("gl_version_len")
	if ptr == nil || size == nil {
		return "", errors.New("glicol engine has no gl_version")
	}
	p, err := ptr.Call(v.ctx)
	if err != nil {
		return "", err
	}
	n, err := size.Call(v.ctx)
	if err != nil {
		return "", err
	}
	b, ok := v.mod.Memory().Read(uint32(p[0]), uint32(n[0]))
	if !ok {
		return "", errors.New("glicol engine's version is not in its memory")
	}
	return string(b), nil
}

// Version is the Glicol this engine is.
func (v *VM) Version() string { return v.version }

// Memory is how many bytes of memory the engine has.
func (v *VM) Memory() uint64 { return uint64(v.mod.Memory().Size()) }

// Close ends the engine.
func (v *VM) Close() error { return v.rt.Close(v.ctx) }

// Block is how many frames Glicol renders at a time. A change of code or
// tempo is heard from the start of the next block.
func (v *VM) Block() int { return v.block }

// put copies b into the engine's memory. The caller frees it.
func (v *VM) put(b []byte) (ptr uint32, err error) {
	r, err := v.alloc.Call(v.ctx, uint64(len(b)))
	if err != nil {
		return 0, err
	}
	ptr = uint32(r[0])
	if !v.mod.Memory().Write(ptr, b) {
		return 0, errors.New("glicol engine is out of memory")
	}
	return ptr, nil
}

// Update gives Glicol new code. Code it cannot play is refused with an
// *Error, and what was playing carries on.
func (v *VM) Update(code string) error {
	fixed := v.fixedIn != nil && v.fixedIn(code)
	code, moved := portable(code)
	if err := v.updateRaw(code); err != nil {
		return err
	}
	v.panMoved = moved
	// "// glicol: fixed": hpf and lpf as Glicol has fixed them
	if fixed != v.fixed {
		var on uint64
		if fixed {
			on = 1
		}
		if _, err := v.fixedFilters.Call(v.ctx, on); err != nil {
			return err
		}
		v.fixed = fixed
	}
	return nil
}

// updateRaw gives Glicol the code exactly as it is.
func (v *VM) updateRaw(code string) error {
	ptr, err := v.put([]byte(code))
	if err != nil {
		return err
	}
	defer v.free.Call(v.ctx, uint64(ptr), uint64(len(code)))
	r, err := v.update.Call(v.ctx, uint64(ptr), uint64(len(code)))
	if err != nil {
		return err
	}
	n := uint32(r[0])
	if n == 0 {
		return nil
	}
	p, err := v.errPtr.Call(v.ctx)
	if err != nil {
		return err
	}
	msg, ok := v.mod.Memory().Read(uint32(p[0]), n)
	if !ok {
		return errors.New("glicol refused the code and gave no reason")
	}
	parts := strings.SplitN(string(msg), "\t", 3)
	if len(parts) != 3 {
		return &Error{Text: string(msg)}
	}
	line, _ := strconv.Atoi(parts[0])
	col, _ := strconv.Atoi(parts[1])
	return &Error{Line: line, Col: col, Text: parts[2]}
}

// SetBPM changes the tempo from the next block.
func (v *VM) SetBPM(bpm float64) error {
	_, err := v.setBPM.Call(v.ctx, api.EncodeF32(float32(bpm)))
	return err
}

// AddSample makes a sample playable by name (sp \name). right is nil for
// a mono sample. Glicol keeps its own copy for as long as the engine runs.
func (v *VM) AddSample(name string, left, right []float32, sampleRate int) error {
	if len(left) < 4 || (right != nil && len(right) != len(left)) {
		return fmt.Errorf("sample %s: too short, or its channels differ in length", name)
	}
	// Glicol holds a stereo sample as the left channel, then the right.
	data, channels := left, 1
	if right != nil {
		data, channels = make([]float32, 0, 2*len(left)), 2
		data = append(append(data, left...), right...)
	}
	np, err := v.put([]byte(name))
	if err != nil {
		return err
	}
	defer v.free.Call(v.ctx, uint64(np), uint64(len(name)))
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&data[0])), 4*len(data)) // wasm is little-endian, as every target of ours is
	dp, err := v.put(raw)
	if err != nil {
		return noRoom(name)
	}
	defer v.free.Call(v.ctx, uint64(dp), uint64(len(raw)))
	r, err := v.addSample.Call(v.ctx, uint64(np), uint64(len(name)), uint64(dp), uint64(len(data)), uint64(channels), uint64(sampleRate))
	if err != nil {
		return noRoom(name)
	}
	if r[0] != 0 {
		return fmt.Errorf("glicol would not take the sample %s", name)
	}
	return nil
}

// noRoom is what an engine that cannot take a sample has met: it keeps
// every one it was given, for as long as it runs.
func noRoom(name string) error {
	return fmt.Errorf("there is no room for the sound \\%s beside those played before it (the engine holds %d MB): use fewer or shorter ones, or start susynth again", name, maxPages>>4)
}

// floats reads n 32-bit floats from the engine's memory into dst, playing
// as silence any that is not a number: Glicol can give those (a note far out
// of range does it), and they must never reach a mixer or a loudspeaker.
func (v *VM) floats(dst []float32, ptr uint32) error {
	raw, ok := v.mod.Memory().Read(ptr, uint32(4*len(dst)))
	if !ok {
		return errors.New("glicol engine gave no sound")
	}
	if len(dst) == 0 {
		return nil
	}
	if littleEndian && uintptr(unsafe.Pointer(&raw[0]))%4 == 0 {
		// the engine's memory holds them as this computer does: one copy
		copy(dst, unsafe.Slice((*float32)(unsafe.Pointer(&raw[0])), len(dst)))
	} else {
		for i := range dst {
			dst[i] = math.Float32frombits(uint32(raw[4*i]) | uint32(raw[4*i+1])<<8 | uint32(raw[4*i+2])<<16 | uint32(raw[4*i+3])<<24)
		}
	}
	for i, x := range dst {
		if x-x != 0 { // not a number, or without end
			dst[i] = 0
			v.notNumbers++
		}
	}
	return nil
}

// littleEndian reports that this computer keeps a number's low byte first,
// as WebAssembly's memory does.
var littleEndian = func() bool {
	x := uint16(1)
	return *(*byte)(unsafe.Pointer(&x)) == 1
}()

// next renders one block: the mix, and each heard chain's own sound.
func (v *VM) next() error {
	if v.input != nil {
		if err := v.writeInput(); err != nil {
			return err
		}
	}
	if len(v.liveWait) > 0 {
		if err := v.writeLive(); err != nil {
			return err
		}
	}
	r, err := v.process.Call(v.ctx)
	if err != nil {
		return err
	}
	// the whole sound is read when Read wants it: Chains has each chain's
	v.mixAt, v.mixRead = uint32(r[0]), false
	g, err := v.generation.Call(v.ctx)
	if err != nil {
		return err
	}
	if uint32(g[0]) != v.gen || !v.have {
		if v.have && uint32(g[0])-v.gen < 0x10000 {
			v.taken++
		}
		v.gen = uint32(g[0])
		if err := v.readNames(); err != nil {
			return err
		}
	}
	if err := v.readNotes(); err != nil {
		return err
	}
	if len(v.names) > 0 {
		p, err := v.tapsPtr.Call(v.ctx)
		if err != nil {
			return err
		}
		for c := range v.names {
			if err := v.floats(v.taps[c], uint32(p[0])+uint32(c*8*v.block)); err != nil {
				return err
			}
		}
	}
	v.pos, v.have = 0, true
	return nil
}

// SetInput gives the engine what ~input plays: before each block, in
// takes one block of interleaved stereo frames. nil: silence.
func (v *VM) SetInput(in func(dst []float32)) {
	v.input = in
	if in == nil && v.inBuf != nil {
		clear(v.inBuf)
		v.writeInput() // silence from the next block
	}
}

// writeInput puts the next block's input where Glicol reads it.
func (v *VM) writeInput() error {
	if v.inBuf == nil {
		v.inBuf, v.planar = make([]float32, 2*v.block), make([]byte, 8*v.block)
	}
	if v.input != nil {
		v.input(v.inBuf)
	}
	for i := range v.block {
		for c := range 2 {
			x := v.inBuf[2*i+c]
			if x != x || x > 1e6 || x < -1e6 {
				x = 0
			}
			b := math.Float32bits(x)
			o := 4 * (c*v.block + i)
			v.planar[o], v.planar[o+1], v.planar[o+2], v.planar[o+3] = byte(b), byte(b>>8), byte(b>>16), byte(b>>24)
		}
	}
	p, err := v.inputPtr.Call(v.ctx)
	if err != nil {
		return err
	}
	if !v.mod.Memory().Write(uint32(p[0]), v.planar) {
		return errors.New("glicol engine took no input")
	}
	return nil
}

// liveNote is a note played by hand, waiting for the next block.
type liveNote struct {
	note, level float64
}

// LiveBuses is how many notes played by hand can sound at once: 0 in an
// engine that takes none. Code plays bus k (from 1) as ~midi_noteK, at the
// level ~midi_levelK.
func (v *VM) LiveBuses() int { return v.liveN }

// LiveNote plays a MIDI note by hand, from the next block Glicol makes, as
// loud as level (0 to 1): on the next of the buses in turn, so that as
// many notes as there are buses sound together. It reports whether the
// engine takes such notes.
func (v *VM) LiveNote(note, level float64) bool {
	if v.liveN == 0 {
		return false
	}
	if len(v.liveWait) < 4*v.liveN {
		v.liveWait = append(v.liveWait, liveNote{note, level})
	}
	return true
}

// writeLive puts the notes waiting where Glicol reads them: each on its
// bus's first frame, the bus's level written through the block.
func (v *VM) writeLive() error {
	p, err := v.livePtr.Call(v.ctx)
	if err != nil {
		return err
	}
	base := uint32(p[0])
	mem := v.mod.Memory()
	level := make([]byte, 4*v.block)
	for _, n := range v.liveWait {
		bus := v.liveNext
		v.liveNext = (v.liveNext + 1) % v.liveN
		lv := math.Float32bits(float32(max(0, min(n.level, 1))))
		for i := 0; i < v.block; i++ {
			level[4*i], level[4*i+1], level[4*i+2], level[4*i+3] = byte(lv), byte(lv>>8), byte(lv>>16), byte(lv>>24)
		}
		mark := float32(math.Pow(2, (n.note-60)/12))
		if !mem.WriteFloat32Le(base+uint32(4*bus*v.block), mark) || !mem.Write(base+uint32(4*(v.liveN+bus)*v.block), level) {
			return errors.New("glicol engine took no note")
		}
	}
	v.liveWait = v.liveWait[:0]
	return nil
}

// Send sets number param (0 is the first) of node (0 is the first) of a
// chain while it plays, as Glicol's own messages do. The code is not
// changed: the number lasts until the code sets that node again.
func (v *VM) Send(chain string, node, param int, value float64) error {
	// pan 0.5 is played as pan ~zpanN: its number is that chain's now
	if to, ok := v.panMoved[panAt{chain, node}]; ok && param == 0 {
		chain, node = to, 0
	}
	msg := fmt.Sprintf("%s,%d,%d,%g", chain, node, param, value)
	ptr, err := v.put([]byte(msg))
	if err != nil {
		return err
	}
	defer v.free.Call(v.ctx, uint64(ptr), uint64(len(msg)))
	r, err := v.send.Call(v.ctx, uint64(ptr), uint64(len(msg)))
	if err != nil {
		return err
	}
	if n := uint32(r[0]); n > 0 {
		e, _ := v.errPtr.Call(v.ctx)
		b, ok := v.mod.Memory().Read(uint32(e[0]), n)
		if !ok {
			return errors.New("glicol refused the message")
		}
		return errors.New(string(b))
	}
	return nil
}

// readNotes reads the notes the last block started.
func (v *VM) readNotes() error {
	v.blockNotes = v.blockNotes[:0]
	r, err := v.noteCount.Call(v.ctx)
	if err != nil || r[0] == 0 {
		return err
	}
	n := int(r[0])
	p, err := v.notesPtr.Call(v.ctx)
	if err != nil {
		return err
	}
	if cap(v.notesRaw) < 4*n {
		v.notesRaw = make([]float32, 4*n)
	}
	raw := v.notesRaw[:4*n]
	if err := v.floats(raw, uint32(p[0])); err != nil {
		return err
	}
	for i := range n {
		q := raw[4*i : 4*i+4]
		v.blockNotes = append(v.blockNotes, blockNote{chain: int(q[0]), frame: int(q[1]), note: float64(q[2]), seq: int(q[3])})
	}
	return nil
}

// readNames reads which chains are heard, and what plays each seq.
func (v *VM) readNames() error {
	n, err := v.namesLen.Call(v.ctx)
	if err != nil {
		return err
	}
	v.names = v.names[:0]
	if n[0] > 0 {
		p, err := v.namesPtr.Call(v.ctx)
		if err != nil {
			return err
		}
		b, ok := v.mod.Memory().Read(uint32(p[0]), uint32(n[0]))
		if !ok {
			return errors.New("glicol engine gave no chain names")
		}
		v.names = strings.Split(string(b), "\n")
	}
	v.voices = v.voices[:0]
	if n, err := v.voicesLen.Call(v.ctx); err != nil {
		return err
	} else if n[0] > 0 {
		p, err := v.voicesPtr.Call(v.ctx)
		if err != nil {
			return err
		}
		b, ok := v.mod.Memory().Read(uint32(p[0]), uint32(n[0]))
		if !ok {
			return errors.New("glicol engine gave no voices")
		}
		for _, line := range strings.Split(string(b), "\n") {
			name, length, _ := strings.Cut(line, "\t")
			l, _ := strconv.ParseFloat(length, 64)
			v.voices = append(v.voices, voice{name, l})
		}
	}
	for len(v.taps) < len(v.names) {
		v.taps = append(v.taps, make([]float32, 2*v.block))
	}
	return nil
}

// Read fills dst with the whole sound, interleaved stereo, as many frames
// as it holds. Glicol renders whole blocks; what dst does not take is kept
// for the next call.
func (v *VM) Read(dst []float32) error {
	for len(dst) > 0 {
		if !v.have || v.pos == v.block {
			if err := v.next(); err != nil {
				return err
			}
		}
		if !v.mixRead {
			if v.mix == nil {
				v.mix = make([]float32, 2*v.block)
			}
			if err := v.floats(v.mix, v.mixAt); err != nil {
				return err
			}
			v.mixRead = true
		}
		n := copy(dst, v.mix[2*v.pos:])
		dst, v.pos = dst[n:], v.pos+n/2
	}
	return nil
}

// Chains renders the next n frames and gives each heard chain's own sound:
// a name and 2n interleaved samples each. The chains add up to what Read
// would have given. A chain that begins or ends inside these frames is
// silent for the rest of them. The slices are written again by the next
// call.
func (v *VM) Chains(n int) (names []string, bufs [][]float32, err error) {
	v.outFor = v.outFor[:0]
	slot := func(name string) []float32 {
		for i, o := range v.outFor {
			if o == name {
				return v.out[i]
			}
		}
		v.outFor = append(v.outFor, name)
		k := len(v.outFor) - 1
		if len(v.out) <= k {
			v.out = append(v.out, nil)
		}
		if cap(v.out[k]) < 2*n {
			v.out[k] = make([]float32, 2*n)
		}
		v.out[k] = v.out[k][:2*n]
		clear(v.out[k])
		return v.out[k]
	}
	v.notesOut = v.notesOut[:0]
	for at := 0; at < n; {
		if !v.have || v.pos == v.block {
			if err := v.next(); err != nil {
				return nil, nil, err
			}
		}
		take := min(n-at, v.block-v.pos)
		if v.renameBefore != nil && v.gen != v.renameGen {
			v.renameBefore = nil // the new code is in
		}
		for c, name := range v.names {
			if to, ok := v.renameBefore[name]; ok {
				name = to
			}
			copy(slot(name)[2*at:2*(at+take)], v.taps[c][2*v.pos:])
		}
		for _, b := range v.blockNotes {
			if b.frame >= v.pos && b.frame < v.pos+take && b.chain < len(v.names) {
				nt := Note{Chain: v.names[b.chain], Frame: at + b.frame - v.pos, Note: b.note}
				if to, ok := v.renameBefore[nt.Chain]; ok {
					nt.Chain = to
				}
				if b.seq < len(v.voices) {
					nt.Voice, nt.Length = v.voices[b.seq].name, v.voices[b.seq].length
				}
				v.notesOut = append(v.notesOut, nt)
			}
		}
		at, v.pos = at+take, v.pos+take
	}
	slices.SortStableFunc(v.notesOut, func(a, b Note) int { return a.Frame - b.Frame })
	return v.outFor, v.out[:len(v.outFor)], nil
}

// RenameUntilTaken has Chains give chain from's sound as to's, from now
// until the code Update was last given is taken in: a set being mixed out,
// whose chains are renamed in the new code, keeps its tracks to the sample.
func (v *VM) RenameUntilTaken(m map[string]string) {
	v.renameBefore, v.renameGen = m, v.gen
}

// Notes are the notes that start in the frames the last Chains call gave,
// in the order they start. The slice is written again by the next call.
func (v *VM) Notes() []Note { return v.notesOut }

// Pending is how many frames of the last block have not been taken yet: a
// change made now is heard no sooner than that many frames from now.
func (v *VM) Pending() int {
	if !v.have {
		return 0
	}
	return v.block - v.pos
}

// Taken is how many times new code has been taken in and is now what
// plays. With WaitForBar that is later than Update.
func (v *VM) Taken() uint32 { return v.taken }

// NotNumbers is how many samples so far Glicol gave that were not numbers
// (infinite, or NaN) and were played as silence.
func (v *VM) NotNumbers() int64 { return v.notNumbers }

// WaitForBar says when new code is taken in while other code plays: at the
// next bar line of Glicol's clock, so a new seq starts in step with those
// playing (Glicol's own way), or with the next block.
func (v *VM) WaitForBar(wait bool) error {
	var w uint64
	if wait {
		w = 1
	}
	_, err := v.waitBar.Call(v.ctx, w)
	return err
}

// Clear forgets the code and starts Glicol's clock again, keeping the
// tempo and the samples.
func (v *VM) Clear() error {
	_, err := v.clear.Call(v.ctx)
	v.have, v.names = false, v.names[:0]
	return err
}
