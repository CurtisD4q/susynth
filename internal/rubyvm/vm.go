// Package rubyvm runs real Ruby (CRuby 4.0 compiled to WebAssembly) inside a
// wazero sandbox, with susynth's Sonic Pi runtime loaded. Go talks to it over
// stdin/stdout with one tab-separated line per message (see runtime.rb).
//
// The sandbox has no network and no file system: live code can make sound and
// nothing else. Ruby is compiled once and cached on disk, so later starts are
// quick; Start returns at once and compiles in the background.
package rubyvm

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"errors"
	"fmt"
	"github.com/susynth/susynth/internal/synth"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed ruby.wasm.gz
var rubyGz []byte

//go:embed stdlib.rb
var stdlibRB string

//go:embed runtime.rb
var runtimeRB string

// randStreams are Sonic Pi's fixed random streams (etc/buffers/rand-stream*.wav,
// as 16-bit samples): every rand, choose and shuffle in Sonic Pi reads them,
// so the same seed gives the same notes here.
//
//go:embed randstream/*.s16
var randStreams embed.FS

// Msg is one line from Ruby, split on tabs.
type Msg []string

// Kind is the message type: "ev", "err", "log", "bpm", "thr+", "thr-", "ran"…
func (m Msg) Kind() string {
	if len(m) == 0 {
		return ""
	}
	return m[0]
}

// Arg returns field i (after the kind), or "".
func (m Msg) Arg(i int) string {
	if i+1 < len(m) {
		return m[i+1]
	}
	return ""
}

// ErrStuck means Ruby did not answer in time, so the VM was restarted and
// every running loop was lost. A live_loop that never sleeps is stopped on
// its own inside Ruby and does not take this path; this is only a real hang.
var ErrStuck = errors.New("Ruby stopped responding and was restarted")

// The watchdog is wazero's way to stop a Ruby that is stuck: with it, the
// compiled Ruby checks, at every call and every turn of a loop, whether it
// has been told to stop. Those checks were about half of what a run (^E) and
// a step cost. Without them a Ruby stuck where susynth's own guards cannot
// see (in C: a number with millions of digits) cannot be stopped: it is
// left to finish while a new Ruby takes over at once (from the snapshot),
// and it keeps a processor busy until it does, or until susynth quits.
// Stray reports one that has gone on for a while, and the status bar shows
// it. SUSYNTH_WATCHDOG=on compiles Ruby with the checks, as before.
func watchdogOn() bool { return os.Getenv("SUSYNTH_WATCHDOG") == "on" }

// An instance is one Ruby start made, while it runs.
type instance struct {
	running bool
	left    time.Time // when it was given up on (a restart, Close), if it was
}

// VM is one Ruby sandbox. Calls are serialised.
type VM struct {
	cacheDir string

	call sync.Mutex // one command at a time

	mu      sync.Mutex
	ready   chan struct{}
	err     error
	status  string
	stdin   *io.PipeWriter
	lines   chan string
	cancel  context.CancelFunc
	runtime wazero.Runtime
	modName string    // the name Ruby runs under in runtime, for Memory
	inst    *instance // the Ruby start made
	strays  []*instance
	gen     int
	synths  []string
	samples []string
	caps    []string
}

// Start begins compiling and booting Ruby in the background. cacheDir keeps
// the compiled code between runs ("" = no disk cache).
func Start(cacheDir string) *VM {
	v := &VM{cacheDir: cacheDir}
	v.boot()
	return v
}

// Ready is closed when Ruby can take commands (check Err afterwards).
func (v *VM) Ready() <-chan struct{} {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.ready
}

// IsReady reports whether Ruby is up.
func (v *VM) IsReady() bool {
	select {
	case <-v.Ready():
		return v.Err() == nil
	default:
		return false
	}
}

// Err is the startup error, if Ruby could not start.
func (v *VM) Err() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.err
}

// Status is a short description for the screen.
func (v *VM) Status() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.status
}

var (
	compiled     wazero.CompiledModule
	compiledRT   wazero.Runtime
	compileOnce  sync.Mutex
	compileError error
)

func (v *VM) setStatus(s string) {
	v.mu.Lock()
	v.status = s
	v.mu.Unlock()
}

func (v *VM) boot() {
	v.mu.Lock()
	v.gen++
	gen := v.gen
	v.ready = make(chan struct{})
	v.err = nil
	v.status = "starting Ruby…"
	ready := v.ready
	v.mu.Unlock()

	go func() {
		err := v.instantiate()
		v.mu.Lock()
		if gen != v.gen { // superseded by a restart
			v.mu.Unlock()
			return
		}
		v.mu.Unlock()
		if err == nil {
			// a Ruby that will not take its tables would play every synth
			// and sample name without checking it: it has not started
			if terr := v.sendTables(); terr != nil {
				err = fmt.Errorf("Ruby started but did not take its tables: %w", terr)
			}
		}
		v.mu.Lock()
		if gen == v.gen {
			v.err = err
			if err != nil {
				v.status = "Ruby failed to start"
			} else {
				v.status = "Ruby " + rubyVersion
			}
		}
		v.mu.Unlock()
		close(ready)
	}()
}

// memoryLimit is the most memory Ruby may have. Ruby starts at about 310 MB,
// nearly all of it zeros that cost nothing; a set uses a few MB more. Code
// that keeps more and more gets NoMemoryError, and only its loop stops: with
// WebAssembly's own limit of 4 GB, it took the machine's memory first.
const memoryLimit = 1 << 30

var (
	rubyVersion = "4.0"
	instances   atomic.Int64 // module names must be unique within the runtime
)

// compile turns the embedded Ruby into machine code once per process (and
// once per machine, thanks to the disk cache).
func compile(cacheDir string, status func(string)) (wazero.Runtime, wazero.CompiledModule, error) {
	compileOnce.Lock()
	defer compileOnce.Unlock()
	if compiled != nil || compileError != nil {
		return compiledRT, compiled, compileError
	}
	ctx := context.Background()
	cfg := wazero.NewRuntimeConfig().WithCloseOnContextDone(watchdogOn()).WithMemoryLimitPages(memoryLimit / 65536)
	if dir := compiledDir(cacheDir); dir != "" {
		if c, err := wazero.NewCompilationCacheWithDir(dir); err == nil {
			cfg = cfg.WithCompilationCache(c)
		}
	}
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		compileError = err
		return nil, nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(rubyGz))
	if err != nil {
		compileError = err
		return nil, nil, err
	}
	wasm, err := io.ReadAll(zr)
	if err != nil {
		compileError = err
		return nil, nil, err
	}
	wasm = fastMemset(wasm)
	status("compiling Ruby (first run only)…")
	mod, err := rt.CompileModule(ctx, wasm)
	if err != nil {
		compileError = fmt.Errorf("compile Ruby: %w", err)
		return nil, nil, compileError
	}
	if err := hostStubs(ctx, rt, mod); err != nil {
		compileError = err
		return nil, nil, err
	}
	compiled, compiledRT = mod, rt
	dropOtherCompiled(cacheDir)
	return rt, mod, nil
}

// compiledDir is where Ruby compiled with or without the watchdog's checks
// is kept. They must not share a folder: wazero's cache does not tell them
// apart, and would load one for the other.
func compiledDir(cacheDir string) string {
	if cacheDir == "" || watchdogOn() {
		return cacheDir
	}
	return filepath.Join(cacheDir, "unguarded")
}

// dropOtherCompiled deletes Ruby compiled the other way (about 75 MB), once
// this way's is in place. Switching back compiles it again.
func dropOtherCompiled(cacheDir string) {
	if cacheDir == "" {
		return
	}
	if watchdogOn() {
		os.RemoveAll(filepath.Join(cacheDir, "unguarded"))
		return
	}
	old, _ := filepath.Glob(filepath.Join(cacheDir, "wazero-*"))
	for _, d := range old {
		os.RemoveAll(d)
	}
}

func (v *VM) instantiate() error {
	rt, mod, err := compile(v.cacheDir, v.setStatus)
	if err != nil {
		return err
	}
	s := currentSnapshot(v.cacheDir)
	err = v.start(rt, mod, s)
	if err != nil && s != nil {
		// a snapshot this Ruby would not start from: drop it, the long way
		forgetSnapshot(v.cacheDir)
		v.stop()
		err = v.start(rt, mod, nil)
	}
	return err
}

// stop ends the instance start made, if any.
func (v *VM) stop() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.leave()
	if v.cancel != nil {
		v.cancel()
	}
	if v.stdin != nil {
		v.stdin.CloseWithError(errors.New("restart"))
	}
	v.stdin, v.lines, v.cancel = nil, nil, nil
}

// start makes an instance of Ruby and starts it: from the snapshot s, or
// (s nil) the long way, after which, if snapshots are on and there is none
// yet, Ruby rests so one can be taken.
func (v *VM) start(rt wazero.Runtime, mod wazero.CompiledModule, s *snapshot) error {
	v.setStatus("starting Ruby…")
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	lines := make(chan string, 4096)
	ctx, cancel := context.WithCancel(experimental.WithMemoryAllocator(context.Background(), memoryAllocator()))

	go func() {
		sc := bufio.NewScanner(outR)
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	var stderr bytes.Buffer
	modName := fmt.Sprintf("ruby%d", instances.Add(1))
	cfg := wazero.NewModuleConfig().
		WithName(modName).
		WithStdin(inR).WithStdout(outW).WithStderr(&stderr).
		WithArgs("ruby")
	if s == nil {
		cfg = cfg.WithStartFunctions("_initialize")
	} else {
		cfg = cfg.WithStartFunctions() // _initialize's work is in the snapshot
	}
	// a Ruby started the long way may be told to rest: rest takes the
	// snapshot while it is still, and Ruby goes on
	var resting atomic.Bool
	took := make(chan *snapshot, 1)
	rest := func(mem api.Memory) bool {
		if !resting.Swap(false) {
			return false // it ended for another reason
		}
		took <- takeSnapshot(mem)
		return true
	}
	in := &instance{running: true}
	go func() {
		defer func() {
			v.mu.Lock()
			in.running = false
			v.strays = slices.DeleteFunc(v.strays, func(x *instance) bool { return !x.running })
			v.mu.Unlock()
		}()
		// Ruby's end, error or not, shows as its output ending: the next
		// exchange reports it, with what Ruby said on stderr
		m, err := rt.InstantiateModule(ctx, mod, cfg)
		if err == nil {
			if s != nil {
				if err = s.restore(m.Memory()); err == nil {
					err = resumeRuby(ctx, m)
				}
			} else {
				err = runRuby(ctx, m, rubyArgs(), stdlibRB+"\n"+runtimeRB, rest)
			}
			_ = m.Close(context.Background())
		}
		if err != nil && ctx.Err() == nil {
			fmt.Fprintln(&stderr, err)
		}
		outW.Close()
	}()

	v.mu.Lock()
	v.stdin, v.lines, v.cancel, v.runtime, v.modName, v.inst = inW, lines, cancel, rt, modName, in
	v.mu.Unlock()

	// the first exchange proves Ruby is listening
	ms, err := v.exchange("ping\n", 20*time.Second)
	if err != nil {
		if s := strings.TrimSpace(stderr.String()); s != "" {
			return fmt.Errorf("Ruby did not start: %s", s)
		}
		return fmt.Errorf("Ruby did not start: %w", err)
	}
	for _, m := range ms {
		if m.Kind() == "pong" {
			rubyVersion = m.Arg(0)
			if p := m.Arg(1); p != strconv.Itoa(Protocol) {
				return fmt.Errorf("Ruby's runtime speaks protocol %q; this susynth speaks %d", p, Protocol)
			}
		}
	}
	if s != nil {
		return nil // the random streams are in the snapshot
	}
	for _, name := range []string{"white", "pink", "light_pink", "dark_pink", "perlin"} {
		b, err := randStreams.ReadFile("randstream/" + name + ".s16")
		if err != nil {
			return err
		}
		if _, err := v.exchange(fmt.Sprintf("rnd\t%s\t%d\n", name, len(b))+string(b), 20*time.Second); err != nil {
			return fmt.Errorf("Ruby did not take the random streams: %w", err)
		}
	}
	if snapshotsOn() && currentSnapshot(v.cacheDir) == nil {
		resting.Store(true)
		if _, err := v.exchange("rest\n", 20*time.Second); err != nil {
			return fmt.Errorf("Ruby did not rest: %w", err)
		}
		select {
		case snap := <-took:
			if snap != nil {
				keepSnapshot(v.cacheDir, snap)
			}
		case <-time.After(20 * time.Second):
			return errors.New("Ruby did not rest")
		}
	}
	return nil
}

// exchange writes one command and collects lines up to the "." terminator.
func (v *VM) exchange(cmd string, timeout time.Duration) ([]Msg, error) {
	v.mu.Lock()
	w, lines := v.stdin, v.lines
	v.mu.Unlock()
	if w == nil {
		return nil, errors.New("Ruby is not running")
	}
	done := make(chan error, 1)
	go func() {
		_, err := io.WriteString(w, cmd)
		done <- err
	}()
	var out []Msg
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				return out, errors.New("Ruby exited")
			}
			if l == "." {
				return out, nil
			}
			out = append(out, Msg(strings.Split(l, "\t")))
		case err := <-done:
			if err != nil {
				return out, err
			}
			done = nil
		case <-deadline.C:
			return out, ErrStuck
		}
	}
}

// Call sends one command (with an optional code payload) and returns Ruby's
// messages. If Ruby does not answer within timeout it is killed and
// restarted, and ErrStuck is returned.
func (v *VM) Call(cmd string, payload string, timeout time.Duration) ([]Msg, error) {
	v.call.Lock()
	defer v.call.Unlock()
	<-v.Ready()
	if err := v.Err(); err != nil {
		return nil, err
	}
	ms, err := v.exchange(cmd+"\n"+payload, timeout)
	if errors.Is(err, ErrStuck) || (err != nil && err.Error() == "Ruby exited") {
		v.restart()
		return ms, ErrStuck
	}
	return ms, err
}

func (v *VM) restart() {
	v.stop()
	v.boot()
}

// Close stops Ruby.
func (v *VM) Close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.leave()
	v.gen++
	if v.cancel != nil {
		v.cancel()
	}
	if v.stdin != nil {
		v.stdin.Close()
	}
}

// leave gives up on the current instance (v.mu held): it is told to stop,
// and if it does not (a stuck Ruby, without the watchdog), Stray sees it.
func (v *VM) leave() {
	if in := v.inst; in != nil && in.running && in.left.IsZero() {
		in.left = time.Now()
		v.strays = append(v.strays, in)
	}
	v.inst = nil
}

// Stray is how many Rubys this VM gave up on are still running a few
// seconds later: stuck, without the watchdog to stop them, each keeping a
// processor busy until it finishes or susynth quits.
func (v *VM) Stray() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	n := 0
	for _, in := range v.strays {
		if in.running && time.Since(in.left) > 3*time.Second {
			n++
		}
	}
	return n
}

// Memory is the size of Ruby's memory, in bytes: everything Ruby holds
// (its objects, the stacks of its threads) lives in it, and it only ever
// grows, so a Ruby that keeps holding more shows here. 0 when Ruby is not
// running.
func (v *VM) Memory() uint64 {
	v.mu.Lock()
	rt, name := v.runtime, v.modName
	v.mu.Unlock()
	if rt == nil {
		return 0
	}
	m := rt.Module(name)
	if m == nil || m.Memory() == nil {
		return 0
	}
	return uint64(m.Memory().Size())
}

// Fibers is how many of Ruby's fibers are alive: one for each live_loop
// and thread playing, and a few of Ruby's own. More, and finished ones are
// being kept.
func (v *VM) Fibers() (int, error) {
	ms, err := v.Call("fibers", "", 2*time.Second)
	if err != nil {
		return 0, err
	}
	for _, m := range ms {
		if m.Kind() == "fibers" {
			return strconv.Atoi(m.Arg(0))
		}
	}
	return 0, errors.New("Ruby did not say")
}

// Convenience wrappers ---------------------------------------------------------

// Run evaluates code. cursor > 0 runs the top-level statement around that
// 1-based line (a whole live_loop, not a blank-line slice); 0 runs everything.
// at is the start time in seconds.
func (v *VM) Run(id int, cursor int, at float64, code string) ([]Msg, error) {
	return v.RunMode(id, cursor, at, "pass", code)
}

// RunMode is Run with a choice of how a live_loop that is already playing
// takes the new code: "swap" hears it from at, continuing the pass it is in;
// "pass" (Sonic Pi's way) starts it on the loop's next pass.
func (v *VM) RunMode(id int, cursor int, at float64, mode string, code string) ([]Msg, error) {
	first, last := 0, 0
	if cursor > 0 {
		var ok bool
		first, last, ok = BlockRange(code, cursor)
		if !ok {
			return []Msg{{"ran", fmt.Sprint(id), "0", "0"}}, nil
		}
	}
	return v.Call(fmt.Sprintf("run\t%d\t%d\t%d\t%.6f\t%s\t%d", id, first, last, at, mode, len(code)), code, 5*time.Second)
}

// Kill stops one live_loop or thread by name. The others keep running.
func (v *VM) Kill(name string) ([]Msg, error) {
	name = strings.ReplaceAll(name, "\t", " ")
	return v.Call("kill\t"+name, "", 2*time.Second)
}

// Cue hands Ruby a cue from outside (an OSC message, a MIDI note) at time
// at: threads that sync on path, or on a pattern it matches, wake then,
// and get(path) returns args. Each arg is typed: "i:3", "f:0.5", "s:text",
// "T:", "F:" or "N:".
func (v *VM) Cue(at float64, path string, args []string) ([]Msg, error) {
	clean := strings.NewReplacer("\t", " ", "\n", " ")
	f := []string{"xcue", fmt.Sprintf("%.6f", at), clean.Replace(path)}
	for _, a := range args {
		f = append(f, clean.Replace(a))
	}
	return v.Call(strings.Join(f, "\t"), "", 2*time.Second)
}

// Grid tells Ruby the beat grid from time at on: which beat falls then, and
// the tempo. Code that keeps to the grid (use_bpm :link) follows it.
func (v *VM) Grid(at, beat, bpm float64) ([]Msg, error) {
	return v.Call(fmt.Sprintf("grid\t%.6f\t%.6f\t%.6f", at, beat, bpm), "", 2*time.Second)
}

// Check reports syntax errors without running anything.
func (v *VM) Check(code string) ([]Msg, error) {
	return v.Call(fmt.Sprintf("chk\t%d", len(code)), code, 5*time.Second)
}

// Advance runs every thread up to time t and returns what they did.
func (v *VM) Advance(t float64) ([]Msg, error) {
	return v.Call(fmt.Sprintf("adv\t%.6f", t), "", 2*time.Second)
}

// StopAll ends every loop and thread.
func (v *VM) StopAll() ([]Msg, error) { return v.Call("stop", "", 2*time.Second) }

// NewDeck makes the loops that are playing the old set, so a set can be mixed
// in beside them. An old set that is still playing stops.
func (v *VM) NewDeck() ([]Msg, error) { return v.Call("deck", "", 2*time.Second) }

// StopOld stops the old set.
func (v *VM) StopOld() ([]Msg, error) { return v.Call("stopold", "", 2*time.Second) }

// SetTables tells Ruby which synth and sample names exist, so unknown names
// are errors with line numbers. It is safe to call at any time; the tables are
// sent again whenever Ruby restarts.
func (v *VM) SetTables(synths, samples []string) {
	v.mu.Lock()
	v.synths, v.samples = synths, samples
	v.mu.Unlock()
	if v.IsReady() {
		v.call.Lock()
		// a failure here is a Ruby that has stopped answering: the next run
		// finds that out and says so
		_ = v.sendTables()
		v.call.Unlock()
	}
}

// sendTables runs while nothing else can talk to Ruby (during boot, or with
// the call lock held). It stops at the first table Ruby does not take.
func (v *VM) sendTables() error {
	v.mu.Lock()
	syn, smp, caps := v.synths, v.samples, v.caps
	v.mu.Unlock()
	for _, cmd := range []string{
		"syn\t" + strings.Join(syn, ","),
		"cat\t" + synth.Catalogue(),
		"smp\t" + strings.Join(smp, ","),
		"cap\t" + strings.Join(caps, ","),
	} {
		if _, err := v.exchange(cmd+"\n", 2*time.Second); err != nil {
			return err
		}
	}
	return nil
}
