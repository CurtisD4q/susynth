package plughost

import (
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/CurtisD4q/susynth/kit/beside"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/min-sys/shm"
	"github.com/CurtisD4q/min-tools/helper"
	"github.com/CurtisD4q/susynth/internal/plugin"
)

// SessionConfig says how a Session runs plug-ins.
type SessionConfig struct {
	// Path is the susynth-plughost program; Env its environment (nil:
	// this program's).
	Path string
	Env  []string
	// Rate is the sample rate; MaxFrames the longest block Tick is asked
	// for.
	// SlowAnswers has a block's answer come as a line of text even where
	// the shared words could give it: to compare, and for tests
	SlowAnswers bool
	Rate        float64
	MaxFrames   int
	// Wait is for rendering to a file: Want returns once the plug-in has
	// loaded and Tick waits as long as a plug-in takes, so a render is the
	// same every time. Without it (live), plug-ins load in the background
	// and one that is late for a block is silent for that block.
	Wait bool
	// Late is how long a live Tick waits for the plug-ins (0: 40 ms).
	Late time.Duration
	// Log, optional, hears what the person should know: a plug-in not
	// found, a crash, a parameter that does not exist.
	Log func(text string, warn bool)
	// Words, optional, puts the words of the set's language into what is said
	// (internal/words): its word for a part, and its comment mark.
	Words func(text string) string
	// Effects, optional, gives the names of the effects that are no
	// plug-ins: a name no plug-in has may be a slip for one of them.
	Effects func() []string
	// Held, optional, says that a plug-in the code no longer names is wanted
	// all the same, and is not to be let go (Use). It must answer at once.
	Held func(name string) bool
	// Buses, optional, gives what the set's language says of them (Ask).
	Buses func() Buses
	// NoShm passes audio as text lines even where memory can be shared.
	NoShm bool
}

// Session runs the plug-ins a set uses and is the engine's plugin.Host.
// Each plug-in has a helper program of its own, so one that crashes or is
// slow to load never stops another, and they work side by side.
type Session struct {
	cfg SessionConfig

	mu    sync.Mutex
	plugs map[string]*plug
	order []*plug
	went  map[string]string // the names of those let go, by their keys
	gone  []*plug           // those of order the code no longer names, the one that went first at the front (Use)
	made  int64             // how many plugs there have been
	found []plugin.Info
	seen  bool // found has been filled
	said  map[string]bool
	shut  bool

	kept map[string]Saved // sounds saved with the set, by plug-in name, to give back

	scanMu sync.Mutex // one look through the plug-in folders at a time
	scans  int        // how many have finished

	blocks, late atomic.Int64
}

type plug struct {
	s      *Session
	name   string
	serial int64 // which of all there have been (Serial)
	life   *plugin.Lifecycle

	// lock is held by whoever is talking to the helper: one question, then
	// its answer.
	lock chan struct{}
	h    *helper.Helper
	// asking is set while the lock is held for a short question (between):
	// a block of sound waits for it to be answered rather than go silent.
	asking atomic.Int32
	// ticked is told each time a block of sound has been made: right after,
	// the helper is idle for the longest, the time to ask it something.
	ticked chan struct{}
	lines  *lineQueue
	owed   int // answers a late Tick did not wait for

	// a block's answer by the words in the shared memory (fast.go)
	done, status *uint32
	lateWord     *uint32     // the plug-in's delay, as the helper last found it
	seq          uint32      // the last block asked for
	fastOwed     bool        // it was not finished when its Tick gave up
	gone         atomic.Bool // the helper has died: no answer will come

	mem   *shm.Region
	info  plugin.Info
	plist []plugin.Param
	byKey map[string]plugin.Param

	evmu sync.Mutex
	evs  []event
	sets map[uint32]float64 // every parameter a set has changed, to put back
	keys map[int]bool       // the notes held down

	state   []byte // its settings when it loaded, or when last saved or given back
	inState string // the preset those settings already hold

	fx      bool         // wanted as an effect: sound goes through it (Process)
	latency atomic.Int32 // frames late its sound comes out

	presets    []plugin.Preset
	presetsGot int32 // 0 not asked, 1 asking, 2 listed
	desc       plugin.Desc
	descGot    int32              // as presetsGot
	texts      map[textKey]string // values' words, as the plug-in gives them ("": asked, none)
	textWant   map[textKey]bool
	textBusy   bool
	now        map[uint32]float64 // every control's value, as last read
	nowAt      time.Time
	nowBusy    bool
	failed     error
	early      map[string]float64 // controls set before it had loaded, by name
	preset     string             // the preset file a set asked for, and
	loaded     string             // the one it has

	blocks, late, crashes atomic.Int64
	notes                 atomic.Int64  // notes it was given to play
	bad                   atomic.Int64  // samples that were not sound, made silent (clean)
	badPeak               atomic.Uint64 // the loudest sample of its sound, as math.Float64bits
	// the loudest sample of the last block that went in (an effect) and
	// came out, as math.Float64bits, and when that was (Live)
	liveIn, liveOut atomic.Uint64
	// tap is the newest of what it gave out, both sides as one, for a
	// spectrum to be drawn from; tapMu is only ever tried on the audio side
	tapMu  sync.Mutex
	tap    [tapLen]float32
	tapAt  int
	liveAt atomic.Int64
	// why blocks were late: the plug-in was being asked something else
	// (lateBusy), was still making an earlier block (lateOwed), or did not
	// answer in time (lateSlow)
	lateBusy, lateOwed, lateSlow atomic.Int64
	asked                        atomic.Pointer[string] // the last thing asked of the helper
	busyWith                     atomic.Pointer[string] // what it was being asked when a block was last late for it
	askedAt, busyFor             atomic.Int64           // when that was asked, and how long before the block gave up (ns)

	sent bool // the Tick in hand asked it for a block
	out  []float32
	has  bool
	buf  []float32 // the block, when no memory is shared
}

type event struct {
	note   bool
	on     bool
	bend   bool   // the note id is value semitones off its pitch
	id     uint32 // key or parameter
	value  float64
	at     int
	queued bool
}

const (
	crashLine = "\x00crash"
	failLine  = "\x00fail"
)

var (
	errLate    = errors.New("the plug-in did not answer in time")
	errCrashed = errors.New("the plug-in crashed")
)

// NewSession makes a Session; no program is started until a plug-in is
// wanted.
func NewSession(cfg SessionConfig) *Session {
	if cfg.MaxFrames <= 0 {
		cfg.MaxFrames = 4096
	}
	if cfg.Late <= 0 {
		cfg.Late = 40 * time.Millisecond
	}
	return &Session{cfg: cfg, plugs: map[string]*plug{}, said: map[string]bool{}}
}

// inWords is an error in the words of the set's language.
func (s *Session) inWords(text string) error {
	if s.cfg.Words != nil {
		text = s.cfg.Words(text)
	}
	return errors.New(text)
}

func (s *Session) log(warn bool, format string, a ...any) {
	if s.cfg.Log == nil {
		return
	}
	text := fmt.Sprintf(format, a...)
	if s.cfg.Wait {
		s.cfg.Log(text, warn)
		return
	}
	go s.cfg.Log(text, warn) // never hold up the audio for a message
}

// once says a thing only the first time.
func (s *Session) once(key string, format string, a ...any) {
	s.mu.Lock()
	seen := s.said[key]
	s.said[key] = true
	s.mu.Unlock()
	if !seen {
		s.log(true, format, a...)
	}
}

func key(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func (s *Session) plug(name string) *plug {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plugs[key(name)]
}

// Want is plugin.Host's.
func (s *Session) Want(name string) { s.want(name, false) }

// WantFX is plugin.FXHost's: the plug-in is wanted as an effect.
func (s *Session) WantFX(name string) { s.want(name, true) }

func (s *Session) want(name string, fx bool) {
	s.mu.Lock()
	if s.shut || s.plugs[key(name)] != nil {
		s.mu.Unlock()
		return
	}
	p := &plug{s: s, fx: fx, name: strings.TrimSpace(name), life: plugin.NewLifecycle(), lock: make(chan struct{}, 1), ticked: make(chan struct{}, 1),
		lines: newLineQueue(), sets: map[uint32]float64{}, keys: map[int]bool{}}
	s.made++
	p.serial = s.made
	s.plugs[key(name)] = p
	s.order = append(s.order, p)
	s.mu.Unlock()
	load := func() {
		p.load()
		s.letGo() // the code may have done with it, or with others, while it loaded
	}
	if s.cfg.Wait {
		load()
		return
	}
	go load()
}

// Status is plugin.Host's.
func (s *Session) Status(name string) plugin.Status {
	p := s.plug(name)
	if p == nil {
		return plugin.Failed
	}
	switch st := p.life.State(); {
	case st.Sounding():
		if p.h.State() != helper.Running {
			return plugin.Pending // it has just crashed and is being started again
		}
		return plugin.Ready
	case st == plugin.Closed:
		return plugin.Failed
	}
	return plugin.Pending
}

// Err is why a plug-in failed, or nil.
func (s *Session) Err(name string) error {
	if p := s.plug(name); p != nil {
		p.evmu.Lock()
		defer p.evmu.Unlock()
		return p.failed
	}
	return nil
}

// Scan lists the plug-ins installed, asking a helper started for the
// purpose (so one that crashes while being looked at harms nothing).
func (s *Session) Scan() ([]plugin.Info, error) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	return s.scan()
}

// find is the installed plug-in a name means, looking through the folders
// when it is not among those already seen. Several plug-ins wanted at once
// share one look, rather than each opening every plug-in on the machine.
func (s *Session) find(name string, fx bool) (plugin.Info, error) {
	resolveInstrument := func(found []plugin.Info, name string) (plugin.Info, error) {
		if fx {
			return resolveKind(found, name, plugin.Effect)
		}
		return resolveKind(found, name, plugin.Instrument)
	}
	known := func() (plugin.Info, int, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		info, err := resolveInstrument(s.found, name)
		if !s.seen && err == nil {
			err = errors.New("not looked for yet")
		}
		return info, s.scans, err
	}
	info, before, err := known()
	if err == nil {
		return info, nil
	}
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if info, now, err := known(); err == nil || now != before {
		return info, err // found, or looked for while we waited
	}
	found, serr := s.scan()
	if serr != nil && len(found) == 0 {
		return plugin.Info{}, serr
	}
	return resolveInstrument(found, name)
}

// resolveInstrument is Resolve for a name a set wants to play notes on: it
// looks among the instruments first, so part of a name ("surge") is not
// made unclear by the effects that share it. A name that only fits an
// effect still finds it, to be told it is one.
func resolveKind(found []plugin.Info, name string, kind plugin.Kind) (plugin.Info, error) {
	var inst []plugin.Info
	for _, i := range found {
		if i.Kind == kind {
			inst = append(inst, i)
		}
	}
	info, err := Resolve(inst, name)
	if err == nil {
		return info, nil
	}
	if fx, ferr := Resolve(found, name); ferr == nil {
		return fx, nil
	}
	return info, err
}

func (s *Session) scan() ([]plugin.Info, error) {
	lines := make(chan string, 4096)
	h, err := StartHost(HostConfig{Path: s.cfg.Path, Env: s.cfg.Env, OnLine: func(l string) { lines <- l },
		OnRestart: func(int, string) { lines <- crashLine }, OnFail: func(string) { lines <- failLine }})
	if err != nil {
		return nil, err
	}
	defer h.Stop(time.Second)
	if err := h.Send("scan"); err != nil {
		return nil, err
	}
	var out []plugin.Info
	timeout := time.After(60 * time.Second)
	for {
		select {
		case l := <-lines:
			f := strings.Split(l, "\t")
			switch f[0] {
			case "plug":
				if len(f) >= 7 {
					out = append(out, plugin.Info{Format: f[1], ID: f[2], Name: f[3], Vendor: f[4], Kind: plugin.Kind(f[5]), Path: f[6]})
				}
			case "ok", "err":
				sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
				s.mu.Lock()
				s.found, s.seen = out, true
				s.scans++
				s.mu.Unlock()
				if f[0] == "err" && len(f) > 1 {
					return out, errors.New(f[1])
				}
				return out, nil
			case crashLine, failLine:
				return out, errors.New("a plug-in crashed while being looked at")
			}
		case <-timeout:
			return out, errors.New("looking for plug-ins took too long")
		}
	}
}

// Found is the plug-ins the last Scan saw.
func (s *Session) Found() []plugin.Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]plugin.Info(nil), s.found...)
}

// Resolve finds the installed plug-in a name means: its id, its name
// whatever the case, or the one plug-in whose name contains it. A format
// and a colon before the name ("vst3:Dexed") keeps to that format.
func Resolve(found []plugin.Info, name string) (plugin.Info, error) {
	want := key(name)
	// "vst3:Surge XT" or "clap:Surge XT" picks between two kinds of the
	// same plug-in; without, the first found (CLAP before VST3) is used
	if format, rest, ok := strings.Cut(want, ":"); ok && (format == "clap" || format == "vst3") {
		var of []plugin.Info
		for _, i := range found {
			if i.Format == format {
				of = append(of, i)
			}
		}
		found, want, name = of, strings.TrimSpace(rest), strings.TrimSpace(name[len(format)+1:])
	}
	var part []plugin.Info
	for _, i := range found {
		if i.ID == name || strings.ToLower(i.Name) == want {
			return i, nil
		}
		if want != "" && strings.Contains(strings.ToLower(i.Name), want) {
			part = append(part, i)
		}
	}
	switch len(part) {
	case 1:
		return part[0], nil
	case 0:
		return plugin.Info{}, errNotHere
	}
	var names []string
	for _, i := range part {
		names = append(names, i.Name)
	}
	return plugin.Info{}, fmt.Errorf("the name fits %s; use one of those", strings.Join(names, ", "))
}

// load finds, starts and readies the plug-in.
func (p *plug) load() {
	s := p.s
	fail := func(err error) {
		p.evmu.Lock()
		p.failed = err
		p.evmu.Unlock()
		p.life.To(plugin.Closed)
		if p.fx {
			s.log(true, "effect %q: %v; the sound goes by without it", p.name, err)
			return
		}
		s.log(true, "plug-in %q: %v; the set's own sound plays in its place", p.name, err)
	}
	info, err := s.find(BaseName(p.name), p.fx) // looks again when it is not known: it may have been installed since
	if err != nil {
		var effects []string
		var bus Buses
		if s.cfg.Effects != nil {
			effects = s.cfg.Effects()
		}
		if s.cfg.Buses != nil {
			bus = s.cfg.Buses()
		}
		if how := BusHas(p.name, effects, bus); p.fx && how != "" {
			err = s.inWords(how)
		} else if errors.Is(err, errNotHere) {
			err = s.inWords(notHere(s.Found(), p.name, p.fx, effects, bus.Takes))
		}
	}
	if err != nil {
		fail(err)
		return
	}
	switch {
	case p.fx && info.Kind != plugin.Effect:
		fail(s.inWords("it is an instrument: a {part} plays it ({//} lead plays NAME); through is for effects"))
		return
	case !p.fx && info.Kind != plugin.Instrument:
		fail(s.inWords("it is an effect: a {part} goes through it ({//} lead through NAME); plays is for instruments"))
		return
	}
	p.info = info
	p.lock <- struct{}{}
	defer func() { <-p.lock }()
	h, err := StartHost(HostConfig{Path: s.cfg.Path, Env: s.cfg.Env,
		OnLine:    p.lines.push,
		OnRestart: func(int, string) { p.crashed(false) },
		OnFail:    func(string) { p.crashed(true) },
	})
	if err != nil {
		fail(err)
		return
	}
	p.h = h
	if err := p.setup(); err != nil {
		h.Stop(time.Second)
		fail(err)
		return
	}
	if !p.giveBack() {
		p.state, _ = p.save()
	}
	p.syncPreset()
	p.askLatency()
	p.life.To(plugin.Loaded)
	p.life.To(plugin.Active)
	p.evmu.Lock()
	early := p.early
	p.early = nil
	p.evmu.Unlock()
	for param, v := range early { // what the set asked of it while it loaded
		s.Set(p.name, param, v, 0)
	}
	s.log(false, "plug-in %s is ready", info.Name)
}

// BaseName is the plug-in a name asks for: "sfizz#piano" is a copy of sfizz
// of its own, called piano, so one plug-in can be used twice in a set with
// different sounds.
func BaseName(name string) string {
	if i := strings.Index(name, "#"); i > 0 {
		return strings.TrimSpace(name[:i])
	}
	return name
}

// Saved is a plug-in's sound as kept with a set.
type Saved struct {
	// ID and Format are the plug-in it was saved from: it is only given
	// back to the same one.
	ID     string `json:"id"`
	Format string `json:"format"`
	// Preset is the preset the plug-in had been asked for: the state holds
	// it already, so it is not loaded again on top.
	Preset string `json:"preset,omitempty"`
	State  []byte `json:"state"`
}

// save asks the plug-in for its settings. The caller holds the lock.
func (p *plug) save() ([]byte, error) {
	st, err := p.ask(10*time.Second, "save\t1")
	if err != nil {
		return nil, err
	}
	for _, l := range st {
		if f := strings.SplitN(l, "\t", 2); f[0] == "state" && len(f) == 2 {
			return base64.StdEncoding.DecodeString(f[1])
		}
	}
	return nil, errors.New("it gave no state")
}

// giveBack restores the sound kept with the set, if there is one for this
// plug-in. The caller holds the lock.
func (p *plug) giveBack() bool {
	p.s.mu.Lock()
	k, ok := p.s.kept[key(p.name)]
	p.s.mu.Unlock()
	if !ok || len(k.State) == 0 || k.ID != p.info.ID || k.Format != p.info.Format {
		return false
	}
	if _, err := p.ask(60*time.Second, "restore\t1\t%s", base64.StdEncoding.EncodeToString(k.State)); err != nil {
		p.s.log(true, "plug-in %s: the sound saved with the set would not load: %v", p.info.Name, strings.TrimPrefix(err.Error(), "refused: "))
		return false
	}
	p.state = k.State
	p.evmu.Lock()
	p.inState = k.Preset
	if p.preset == k.Preset || p.preset == "" {
		p.loaded = p.preset // the state holds it
	}
	p.evmu.Unlock()
	return true
}

// Save is every ready plug-in's sound, by the name the set uses for it, to
// keep with the set. It waits for each plug-in to answer.
func (s *Session) Save() map[string]Saved {
	s.mu.Lock()
	order := append([]*plug(nil), s.order...)
	s.mu.Unlock()
	out := map[string]Saved{}
	for _, p := range order {
		if !p.life.State().Sounding() {
			continue
		}
		select {
		case p.lock <- struct{}{}:
		case <-time.After(5 * time.Second):
			continue
		}
		st, err := p.save()
		if err == nil && p.life.State().Sounding() {
			p.evmu.Lock()
			preset := p.loaded
			p.inState = preset
			p.evmu.Unlock()
			p.state = st // a crash now puts it back as it was saved
			out[p.name] = Saved{ID: p.info.ID, Format: p.info.Format, Preset: preset, State: st}
		}
		<-p.lock
	}
	return out
}

// Keep takes the sounds saved with a set: each is given to its plug-in when
// it loads, or now if it is playing already.
func (s *Session) Keep(saved map[string]Saved) {
	s.Kept(saved)
	s.mu.Lock()
	order := append([]*plug(nil), s.order...)
	kept := s.kept
	s.mu.Unlock()
	for _, p := range order {
		if _, ok := kept[key(p.name)]; !ok || !p.life.State().Sounding() {
			continue
		}
		apply := func() {
			p.lock <- struct{}{}
			defer func() { <-p.lock }()
			if p.life.State().Sounding() && p.giveBack() {
				p.evmu.Lock()
				clear(p.sets) // what was set by hand before is in the past
				p.evmu.Unlock()
				p.syncPreset()
			}
		}
		if s.cfg.Wait {
			apply()
		} else {
			go apply()
		}
	}
}

// Presets lists the presets a plug-in offers, once it has been asked: the
// first call for a ready plug-in starts the asking and ok is false until
// the list is in.
func (s *Session) Presets(name string) (list []plugin.Preset, ok bool) {
	p := s.plug(name)
	if p == nil || !p.life.State().Sounding() {
		return nil, false
	}
	if atomic.CompareAndSwapInt32(&p.presetsGot, 0, 1) {
		read := func() {
			release := p.short(7)
			defer release()
			var lines []string
			var err error
			if p.life.State().Sounding() && !s.cfg.Wait && p.h.Version() >= 7 {
				lines, err = p.beside(120*time.Second, "presetsbg\t1")
			} else {
				lines, err = p.ask(120*time.Second, "presets\t1")
			}
			if err != nil {
				atomic.StoreInt32(&p.presetsGot, 0)
				return
			}
			var out []plugin.Preset
			for _, l := range lines {
				if f := strings.Split(l, "\t"); f[0] == "preset" && len(f) >= 5 {
					out = append(out, plugin.Preset{Name: f[1], Internal: f[2] == "internal", Location: f[3], Key: f[4]})
				}
			}
			p.evmu.Lock()
			p.presets = out
			p.evmu.Unlock()
			atomic.StoreInt32(&p.presetsGot, 2)
		}
		if s.cfg.Wait {
			read()
		} else {
			go read()
		}
	}
	if atomic.LoadInt32(&p.presetsGot) != 2 {
		return nil, false
	}
	p.evmu.Lock()
	defer p.evmu.Unlock()
	return p.presets, true
}

// Describe is what a plug-in says of itself (its features, its controls'
// shapes, its pages), once it has been asked: the first call for a ready
// plug-in starts the asking, and ok is false until the answer is in.
func (s *Session) Describe(name string) (d plugin.Desc, ok bool) {
	p := s.plug(name)
	if p == nil || !p.life.State().Sounding() {
		return plugin.Desc{}, false
	}
	if atomic.CompareAndSwapInt32(&p.descGot, 0, 1) {
		read := func() {
			// in pieces, each between two blocks of sound
			d := plugin.Desc{Shapes: map[uint32]plugin.Shape{}}
			for at := 0; at >= 0; {
				var lines []string
				var err error
				p.between(func() { lines, err = p.ask(10*time.Second, "describe\t1\t%d", at) })
				if err != nil {
					atomic.StoreInt32(&p.descGot, 0)
					return
				}
				parseDescInto(&d, lines)
				at = nextOf(lines, at)
			}
			p.evmu.Lock()
			p.desc = d
			p.evmu.Unlock()
			atomic.StoreInt32(&p.descGot, 2)
		}
		if s.cfg.Wait {
			read()
		} else {
			go read()
		}
	}
	if atomic.LoadInt32(&p.descGot) != 2 {
		return plugin.Desc{}, false
	}
	p.evmu.Lock()
	defer p.evmu.Unlock()
	return p.desc, true
}

// nextOf is where an answer given in pieces goes on from, -1 when it has
// finished. A piece that would not move on ends it too.
func nextOf(lines []string, at int) int {
	for _, l := range lines {
		if f := strings.Split(l, "\t"); f[0] == "next" && len(f) >= 2 {
			if n, err := strconv.Atoi(f[1]); err == nil && n > at {
				return n
			}
		}
	}
	return -1
}

// parseDescInto adds a piece of the answer to describe to d.
func parseDescInto(d *plugin.Desc, lines []string) {
	for _, l := range lines {
		f := strings.Split(l, "\t")
		switch {
		case f[0] == "feature" && len(f) >= 2:
			d.Features = append(d.Features, f[1])
		case f[0] == "shape" && len(f) >= 5:
			id, _ := strconv.ParseUint(f[1], 10, 32)
			sh := plugin.Shape{Kind: plugin.ShapeKind(f[2])}
			sh.N, _ = strconv.Atoi(f[3])
			for _, o := range strings.Split(f[4], "\x1f") {
				if v, label, ok := strings.Cut(o, "="); ok {
					sh.Options = append(sh.Options, plugin.Option{Value: num(v), Label: label})
				}
			}
			d.Shapes[uint32(id)] = sh
		case f[0] == "page" && len(f) >= 4:
			pg := plugin.Page{Section: f[1], Name: f[2]}
			for _, x := range strings.Split(f[3], ",") {
				if id, err := strconv.ParseUint(x, 10, 32); err == nil {
					pg.Params = append(pg.Params, uint32(id))
				}
			}
			d.Pages = append(d.Pages, pg)
		}
	}
}

type textKey struct {
	id uint32
	v  float64
}

// Text is the plug-in's own words for a control's value ("2.1 kHz"). The
// first call for a value asks for it, and ok is false until it is known.
func (s *Session) Text(name string, id uint32, v float64) (string, bool) {
	p := s.plug(name)
	if p == nil || !p.life.State().Sounding() {
		return "", false
	}
	k := textKey{id, v}
	p.evmu.Lock()
	defer p.evmu.Unlock()
	if t, ok := p.texts[k]; ok {
		return t, t != ""
	}
	if p.texts == nil || len(p.texts) > 8192 {
		p.texts = map[textKey]string{}
	}
	if p.textWant == nil {
		p.textWant = map[textKey]bool{}
	}
	p.textWant[k] = true
	if !p.textBusy {
		p.textBusy = true
		go p.readTexts()
	}
	return "", false
}

// Now is every control's value as the plug-in has it: what a preset or
// its own start left there, not only what the set has set. It is read at
// most every two seconds, and only while it is being asked for; nil until
// the first reading is in.
func (s *Session) Now(name string) map[uint32]float64 {
	p := s.plug(name)
	if p == nil || !p.life.State().Sounding() {
		return nil
	}
	p.evmu.Lock()
	defer p.evmu.Unlock()
	if !p.nowBusy && time.Since(p.nowAt) > 2*time.Second {
		p.nowBusy = true
		go func() {
			now := map[uint32]float64{}
			for at := 0; at >= 0; { // in pieces, each between two blocks of sound
				var lines []string
				var err error
				p.between(func() { lines, err = p.ask(5*time.Second, "values\t1\t%d", at) })
				if err != nil {
					now = nil
					break
				}
				for _, l := range lines {
					if f := strings.Split(l, "\t"); f[0] == "v" && len(f) >= 3 {
						id, _ := strconv.ParseUint(f[1], 10, 32)
						now[uint32(id)] = num(f[2])
					}
				}
				at = nextOf(lines, at)
			}
			p.evmu.Lock()
			if now != nil {
				p.now = now
			}
			p.nowAt, p.nowBusy = time.Now(), false
			p.evmu.Unlock()
		}()
	}
	return p.now // replaced whole, never changed: safe to read
}

// ValueOf is the value of a control that the plug-in shows as words
// ("440 Hz", "2.5"); ok is false when it cannot say.
func (s *Session) ValueOf(name string, id uint32, words string) (float64, bool) {
	p := s.plug(name)
	words = strings.Join(strings.Fields(words), " ")
	if p == nil || !p.life.State().Sounding() || words == "" {
		return 0, false
	}
	var lines []string
	var err error
	p.between(func() { lines, err = p.ask(3*time.Second, "value\t1\t%d\t%s", id, words) })
	if err != nil {
		return 0, false
	}
	for _, l := range lines {
		if f := strings.Split(l, "\t"); f[0] == "value" && len(f) >= 3 {
			return num(f[2]), true
		}
	}
	return 0, false
}

// readTexts asks for the values' words that are wanted, until none are.
func (p *plug) readTexts() {
	for {
		p.evmu.Lock()
		var keys []textKey
		for k := range p.textWant {
			keys = append(keys, k)
			if len(keys) == 16 { // a few at a time: answered between two blocks of sound
				break
			}
		}
		if len(keys) == 0 {
			p.textBusy = false
			p.evmu.Unlock()
			return
		}
		for _, k := range keys {
			delete(p.textWant, k)
			p.texts[k] = "" // asked: not asked again, whatever comes back
		}
		p.evmu.Unlock()
		qs := make([]string, len(keys))
		for i, k := range keys {
			qs[i] = fmt.Sprintf("%d=%s", k.id, strconv.FormatFloat(k.v, 'g', -1, 64))
		}
		var lines []string
		var err error
		p.between(func() { lines, err = p.ask(5*time.Second, "text\t1\t%s", strings.Join(qs, ";")) })
		if err != nil {
			p.evmu.Lock()
			for _, k := range keys {
				delete(p.texts, k) // not answered: to be asked again when next wanted
			}
			p.textBusy = false
			p.evmu.Unlock()
			return
		}
		p.evmu.Lock()
		for _, l := range lines {
			if f := strings.Split(l, "\t"); f[0] == "text" && len(f) >= 4 {
				id, _ := strconv.ParseUint(f[1], 10, 32)
				p.texts[textKey{uint32(id), num(f[2])}] = f[3]
			}
		}
		p.evmu.Unlock()
	}
}

// Preset has a plug-in load a preset file (a .vstpreset, for a VST3
// plug-in): now if it is ready, or as soon as it is. Asking again for the
// one it has does nothing.
func (s *Session) Preset(name, path string) {
	p := s.plug(name)
	if p == nil {
		return
	}
	p.evmu.Lock()
	same := p.preset == path
	p.preset = path
	p.evmu.Unlock()
	if same {
		// a loop names its preset on every pass: there is nothing to do, and
		// taking the plug-in's lock for nothing would cost it a block of sound
		return
	}
	s.kickPreset(p)
}

// kickPreset loads p's preset if it is not the one loaded.
func (s *Session) kickPreset(p *plug) {
	apply := func() {
		release := p.short(6)
		defer release()
		if p.life.State().Sounding() {
			p.syncPreset()
		}
	}
	if s.cfg.Wait {
		apply()
		return
	}
	go apply()
}

// syncPreset loads the preset asked for, if it is not the one loaded. The
// caller holds the lock.
func (p *plug) syncPreset() {
	p.evmu.Lock()
	want, have := p.preset, p.loaded
	p.evmu.Unlock()
	if want == "" || want == have {
		return
	}
	what := strings.NewReplacer("\t", " ", "\n", " ").Replace(want)
	var err error
	if p.life.State().Sounding() && !p.s.cfg.Wait && p.h.Version() >= 6 {
		err = p.presetBeside(what)
	} else {
		_, err = p.ask(60*time.Second, "preset\t1\t%s", what)
	}
	p.evmu.Lock()
	p.loaded = want // right or wrong, it is not tried again until another is asked for
	p.evmu.Unlock()
	if err != nil {
		p.s.log(true, "plug-in %s: preset %s: %v", p.info.Name, want, strings.TrimPrefix(err.Error(), "refused: "))
		return
	}
	if p.life.State().Sounding() {
		p.asking.Add(1) // a short question: a block wanted meanwhile waits for it
		p.askLatency()  // another sound may be later, or less late
		p.asking.Add(-1)
	}
}

// short takes the plug-in's lock for work that goes beside the sound
// when the helper can do that (its protocol is at least version; see
// beside): then all that is done with the lock held is short, and it is
// counted in asking from before the lock is asked for until it is let go,
// so no block finds the lock taken and gives up at once.
func (p *plug) short(version int) (release func()) {
	beside := p.life.State().Sounding() && !p.s.cfg.Wait && p.h != nil && p.h.Version() >= version
	if beside {
		p.asking.Add(1)
	}
	p.lock <- struct{}{}
	return func() {
		<-p.lock
		if beside {
			p.asking.Add(-1)
		}
	}
}

// presetBeside loads a preset while the plug-in goes on playing: the
// helper loads it on a thread of its own, and the lock is let go while it
// does, so blocks are asked for as usual. Loading one in the helper's own
// thread, as preset does, left the plug-in silent until it was done: a
// quarter of a second for some of Surge XT's. The caller holds the lock,
// and holds it again after.
func (p *plug) presetBeside(what string) error {
	_, err := p.beside(60*time.Second, "presetbg\t1\t%s", what)
	return err
}

// beside asks the helper for something it does on a thread of its own
// while blocks go on being made (presetbg, presetsbg), and waits for it:
// what presetpoll tells when it is done, less its last line. The caller
// holds the lock, and holds it again after.
func (p *plug) beside(limit time.Duration, format string, a ...any) ([]string, error) {
	// starting it is a short question, and so is all the caller does with
	// the lock before and after (it counts itself in asking, see short): a
	// block wanted meanwhile waits the moment it takes, where it would be
	// given up as late
	_, err := p.ask(5*time.Second, format, a...)
	if err != nil {
		return nil, err
	}
	<-p.lock // blocks are asked for as usual while it loads
	p.asking.Add(-1)
	defer func() {
		p.asking.Add(1)
		p.lock <- struct{}{}
	}()
	deadline := time.Now().Add(limit)
	for {
		time.Sleep(20 * time.Millisecond)
		var got []string
		// a short question, put between two blocks
		p.between(func() { got, err = p.ask(5*time.Second, "presetpoll") })
		switch {
		case err != nil:
			return nil, err
		case len(got) == 0 || got[0] != "loading":
			if n := len(got); n > 0 && got[n-1] == "done" {
				got = got[:n-1]
			}
			return got, nil
		case time.Now().After(deadline):
			return nil, fmt.Errorf("it took over %s", limit)
		}
	}
}

// setup readies a helper that has just started: shared memory, the
// plug-in, its parameters. The caller holds the lock.
func (p *plug) setup() error {
	s := p.s
	p.owed, p.fastOwed, p.seq = 0, false, 0
	p.done, p.status, p.lateWord = nil, nil, nil
	p.gone.Store(false)
	p.mem.Close()
	p.mem = nil
	if shm.Supported() && !s.cfg.NoShm {
		m, err := shm.Create("susynth-plug", memSize(s.cfg.MaxFrames))
		if err == nil {
			if _, err = p.ask(10*time.Second, "shm\t%s\t%d", m.Path, s.cfg.MaxFrames); err == nil {
				m.Unlink() // both hold it now; nothing is left if we crash
				p.mem = m
				if beside.Fast && p.h.Version() >= 5 && !s.cfg.SlowAnswers {
					p.done, p.status, p.lateWord = ackWords(m, s.cfg.MaxFrames)
				}
			} else {
				m.Close()
			}
		}
	}
	if _, err := p.ask(120*time.Second, "load\t%s\t%s", p.info.Path, p.info.ID); err != nil {
		return err
	}
	ps, err := p.ask(30*time.Second, "params\t1")
	if err != nil {
		return err
	}
	var plist []plugin.Param
	byKey := map[string]plugin.Param{}
	for _, l := range ps {
		f := strings.Split(l, "\t")
		if f[0] != "param" || len(f) < 6 {
			continue
		}
		id, _ := strconv.ParseUint(f[1], 10, 32)
		pm := plugin.Param{ID: uint32(id), Name: f[2], Min: num(f[3]), Max: num(f[4]), Default: num(f[5])}
		if len(f) >= 9 {
			fl, _ := strconv.Atoi(f[7])
			pm.Group, pm.Flags = f[6], plugin.ParamFlags(fl)
			pm.Steps, _ = strconv.Atoi(f[8])
		}
		plist = append(plist, pm)
		if k := plugin.ParamKey(pm.Name); k != "" {
			if _, dup := byKey[k]; !dup {
				byKey[k] = pm
			}
		}
	}
	p.evmu.Lock()
	p.plist, p.byKey = plist, byKey
	p.evmu.Unlock()
	mode := ""
	if s.cfg.Wait {
		mode = "\toffline" // a render: the plug-in may take the time it needs
	}
	if _, err := p.ask(30*time.Second, "activate\t1\t%g\t%d%s", s.cfg.Rate, s.cfg.MaxFrames, mode); err != nil {
		return err
	}
	return nil
}

// crashed is called when the helper has ended: it is running again (or,
// gone, has been given up on).
func (p *plug) crashed(gone bool) {
	p.gone.Store(true)
	p.lines.push(crashLine) // wake whoever waits for an answer
	if st := p.life.State(); st == plugin.Closed || st == plugin.Found || st == plugin.Loaded {
		return // it never got as far as playing; load is dealing with it
	}
	p.life.To(plugin.Crashed)
	p.crashes.Add(1) // after: once a crash is counted, a plug-in that is ready is back
	if gone {
		p.evmu.Lock()
		p.failed = errors.New("it keeps crashing")
		p.evmu.Unlock()
		p.life.To(plugin.Closed)
		p.s.log(true, "plug-in %s keeps crashing and has been stopped; the set's own sound plays in its place", p.info.Name)
		return
	}
	go func() {
		p.lock <- struct{}{}
		defer func() { <-p.lock }()
		if p.life.State() != plugin.Crashed {
			return
		}
		p.life.To(plugin.Recovering)
		p.lines.clear()
		err := p.setup()
		if err == nil && p.state != nil {
			_, err = p.ask(30*time.Second, "restore\t1\t%s", base64.StdEncoding.EncodeToString(p.state))
		}
		if err == nil {
			p.evmu.Lock()
			p.loaded = p.inState // the saved settings may hold the preset already
			p.evmu.Unlock()
			p.syncPreset()
		}
		if err != nil {
			if p.life.State() == plugin.Recovering {
				p.life.To(plugin.Crashed) // it crashed again while coming back; the next restart retries
			}
			return
		}
		p.evmu.Lock()
		p.evs = p.evs[:0] // notes from before the crash are gone
		clear(p.keys)
		for id, v := range p.sets {
			p.evs = append(p.evs, event{id: id, value: v})
		}
		p.evmu.Unlock()
		p.life.To(plugin.Active)
		p.s.log(true, "plug-in %s crashed; it has been started again with its settings", p.info.Name)
	}()
}

// ask sends one line and gathers the answer's lines up to its "ok". The
// caller holds the lock.
func (p *plug) ask(wait time.Duration, format string, a ...any) ([]string, error) {
	if err := p.settle(wait); err != nil {
		return nil, err
	}
	verb, _, _ := strings.Cut(format, "\t")
	p.asked.Store(&verb)
	p.askedAt.Store(time.Now().UnixNano())
	if err := p.h.Send(fmt.Sprintf(format, a...)); err != nil {
		return nil, err
	}
	return p.answer(time.Now().Add(wait))
}

// settle reads the answers owed to Ticks that gave up waiting.
func (p *plug) settle(wait time.Duration) error {
	for p.owed > 0 {
		p.owed--
		if _, err := p.answer(time.Now().Add(wait)); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	if p.fastOwed {
		if done, _ := beside.Await(p.done, p.status, p.seq, time.Now().Add(wait), &p.gone); !done {
			return errLate
		}
		p.fastOwed = false
	}
	return nil
}

// sendBlock asks the helper for a block (line is its tick line), with
// the answer to come by the shared words where they are there.
func (p *plug) sendBlock(line string) error {
	if p.done != nil {
		p.seq++
		line += fastField(p.seq)
	}
	return p.h.Send(line)
}

// blockAnswer waits for the answer to the block sendBlock asked for.
func (p *plug) blockAnswer(until time.Time) ([]string, error) {
	if p.done == nil {
		return p.answer(until)
	}
	done, how := beside.Await(p.done, p.status, p.seq, until, &p.gone)
	switch {
	case !done && p.gone.Load():
		return nil, errCrashed
	case !done:
		p.fastOwed = true
		return nil, errLate
	case how != ackOK:
		return nil, fmt.Errorf("%w: it would not make the block", errRefused)
	}
	// a plug-in may find its delay out only once it has played a little
	p.latency.Store(int32(min(atomic.LoadUint32(p.lateWord), 1<<20)))
	return nil, nil
}

// lateLine takes a block's answer given as lines, and keeps the plug-in's
// delay if the helper sent it along (it had changed).
func (p *plug) lateLine(got []string) {
	for _, l := range got {
		if f := strings.Split(l, "\t"); f[0] == "latency" && len(f) == 2 {
			n, _ := strconv.Atoi(f[1])
			p.latency.Store(int32(max(0, n)))
		}
	}
}

var errRefused = errors.New("refused")

func (p *plug) answer(until time.Time) ([]string, error) {
	var got []string
	t := time.NewTimer(time.Until(until))
	defer t.Stop()
	for {
		l, ok := p.lines.next(t.C) // what has arrived always counts, even past the time
		if !ok {
			p.owed++
			return got, errLate
		}
		switch {
		case l == "ok":
			return got, nil
		case l == crashLine:
			return got, errCrashed
		case strings.HasPrefix(l, "err\t") || l == "err":
			return got, fmt.Errorf("%w: %s", errRefused, strings.TrimPrefix(strings.TrimPrefix(l, "err"), "\t"))
		}
		got = append(got, l)
	}
}

// Note is plugin.Host's.
func (s *Session) Note(name string, on bool, k int, velocity float64, at int) {
	p := s.plug(name)
	if p == nil {
		return
	}
	k = max(0, min(127, k))
	p.evmu.Lock()
	p.evs = append(p.evs, event{note: true, on: on, id: uint32(k), value: velocity, at: at})
	if on {
		p.notes.Add(1)
		p.keys[k] = true
	} else {
		delete(p.keys, k)
	}
	p.evmu.Unlock()
}

// Bend is plugin.Bender's.
func (s *Session) Bend(name string, k int, semitones float64, at int) {
	p := s.plug(name)
	if p == nil || !p.life.State().Sounding() {
		return
	}
	p.evmu.Lock()
	p.evs = append(p.evs, event{bend: true, id: uint32(max(0, min(127, k))), value: semitones, at: at})
	p.evmu.Unlock()
}

// Set is plugin.Host's. A value past the parameter's range is held at its
// edge.
func (s *Session) Set(name, param string, value float64, at int) {
	p := s.plug(name)
	if p == nil {
		return
	}
	if st := p.life.State(); !st.Sounding() {
		// not ready yet (plugin_set at the top of a set runs before the
		// plug-in has loaded): kept, and made as soon as it is
		if st != plugin.Closed {
			p.evmu.Lock()
			if p.early == nil {
				p.early = map[string]float64{}
			}
			p.early[param] = value
			p.evmu.Unlock()
		}
		return
	}
	p.evmu.Lock()
	pm, ok := p.byKey[plugin.ParamKey(param)]
	plist := p.plist
	p.evmu.Unlock()
	if !ok {
		var like []string
		k := plugin.ParamKey(param)
		for _, x := range plist {
			if k != "" && strings.Contains(plugin.ParamKey(x.Name), k) && len(like) < 6 {
				like = append(like, strconv.Quote(x.Name))
			}
		}
		hint := "susynth plugins " + strconv.Quote(p.info.Name) + " lists its controls"
		if len(like) > 0 {
			hint = "did you mean " + strings.Join(like, ", ") + "?"
		}
		s.once("param:"+key(name)+":"+k, "plug-in %s has no control named %q; %s", p.info.Name, param, hint)
		return
	}
	if pm.Max > pm.Min {
		if held := max(pm.Min, min(pm.Max, value)); held != value {
			why := ""
			if p.info.Format == "vst3" && pm.Min == 0 && pm.Max == 1 {
				why = " (a VST3 plug-in's controls run from 0 to 1; its CLAP build, where there is one, takes its own units)"
			}
			s.once("range:"+key(name)+":"+plugin.ParamKey(param), "plug-in %s: %q runs from %g to %g, so %g was held at %g%s", p.info.Name, pm.Name, pm.Min, pm.Max, value, held, why)
			value = held
		}
	}
	p.evmu.Lock()
	p.sets[pm.ID] = value
	p.evs = append(p.evs, event{id: pm.ID, value: value, at: at})
	p.evmu.Unlock()
}

// Params lists a loaded plug-in's controls.
func (s *Session) Params(name string) []plugin.Param {
	p := s.plug(name)
	if p == nil || !p.life.State().Sounding() {
		return nil
	}
	p.evmu.Lock()
	defer p.evmu.Unlock()
	return append([]plugin.Param(nil), p.plist...)
}

// Info is the installed plug-in a wanted name turned out to be.
func (s *Session) Info(name string) (plugin.Info, bool) {
	p := s.plug(name)
	if p == nil || !p.life.State().Sounding() {
		return plugin.Info{}, false
	}
	return p.info, true
}

// Names are the plug-ins wanted so far, in the order they were asked for.
func (s *Session) Names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, p := range s.order {
		out = append(out, p.name)
	}
	return out
}

// Tick is plugin.Host's. Every ready plug-in is sent its block first and
// the answers are gathered after, so they all work at once.
func (s *Session) Tick(frames int) {
	s.mu.Lock()
	ps := append([]*plug(nil), s.order...)
	s.mu.Unlock()
	until := time.Now().Add(s.cfg.Late)
	if s.cfg.Wait {
		until = time.Now().Add(5 * time.Minute)
	}
	for _, p := range ps {
		p.sent, p.has = false, false
		if p.fx {
			continue // an effect is run by Process, when its sound is in
		}
		if !p.life.State().Sounding() || frames <= 0 || frames > s.cfg.MaxFrames {
			p.stale()
			continue
		}
		if !p.take(s.cfg.Wait, until) {
			p.stale()
			p.blocks.Add(1)
			p.late.Add(1)
			p.lateBusy.Add(1)
			p.busyWith.Store(p.asked.Load())
			p.busyFor.Store(time.Now().UnixNano() - p.askedAt.Load())
			s.blocks.Add(1)
			s.late.Add(1)
			continue // being saved or restored: silent for this block
		}
		if p.owed > 0 || p.fastOwed {
			// still working on an earlier block; take what has arrived
			wait := time.Duration(0)
			if s.cfg.Wait {
				wait = time.Minute
			}
			if p.settle(wait) != nil {
				<-p.lock
				p.stale()
				p.blocks.Add(1)
				p.late.Add(1)
				p.lateOwed.Add(1)
				s.blocks.Add(1)
				s.late.Add(1)
				continue // still busy with an earlier block: silent for this one too
			}
		}
		if err := p.sendBlock(p.tickLine(frames)); err != nil {
			<-p.lock
			continue
		}
		p.sent = true
	}
	for _, p := range ps {
		if !p.sent {
			continue
		}
		got, err := p.blockAnswer(until)
		p.lateLine(got)
		s.blocks.Add(1)
		p.blocks.Add(1)
		if err != nil {
			s.late.Add(1)
			p.late.Add(1)
			p.lateSlow.Add(1)
		}
		if err == nil {
			if p.mem != nil {
				// copied while the lock is held: the memory goes away if
				// the helper is restarted
				p.buf = append(p.buf[:0], shm.Float32s(p.mem.Data)[:2*frames]...)
				p.clean(p.buf)
				p.out, p.has = p.buf, true
			} else {
				for _, l := range got {
					if f := strings.SplitN(l, "\t", 2); f[0] == "audio" && len(f) == 2 {
						if a, derr := DecodeAudio(f[1]); derr == nil && len(a) >= 2*frames {
							p.buf = append(p.buf[:0], a[:2*frames]...)
							p.clean(p.buf)
							p.out, p.has = p.buf, true
						}
					}
				}
			}
		} else if errors.Is(err, errRefused) {
			s.once("tick:"+key(p.name), "plug-in %s: %v", p.info.Name, err)
		}
		<-p.lock
		p.made()
	}
}

// tooLoud is a sample no sound has: 60 dB over full scale. A plug-in that
// makes one has gone wrong, and what follows it (a filter, the limiter)
// would carry the fault to every track.
const tooLoud = 1000

// clean makes silent the samples of a plug-in's block that are not sound:
// not numbers, endless, or tooLoud. One such sample used to silence the
// whole mix; now it costs the plug-in that sample, and the count says so
// (PlugView.Bad).
func (p *plug) clean(buf []float32) {
	bad := 0
	var peak float32
	for i, v := range buf {
		if v != v || v > tooLoud || v < -tooLoud { // v != v: not a number
			buf[i] = 0
			bad++
			continue
		}
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	if bad > 0 {
		p.bad.Add(int64(bad))
	}
	if old := math.Float64frombits(p.badPeak.Load()); float64(peak) > old {
		p.badPeak.Store(math.Float64bits(float64(peak)))
	}
	p.liveOut.Store(math.Float64bits(float64(peak)))
	p.liveAt.Store(time.Now().UnixNano())
	if p.tapMu.TryLock() { // never waited for: a block not taken is a block the picture skips
		for i := 0; i+1 < len(buf); i += 2 {
			p.tap[p.tapAt] = (buf[i] + buf[i+1]) / 2
			p.tapAt = (p.tapAt + 1) % tapLen
		}
		p.tapMu.Unlock()
	}
}

// tapLen is how many frames of a plug-in's sound are kept for its
// spectrum: a power of two.
const tapLen = 1024

// Wave is the newest tapLen frames plug-in name gave out, oldest first,
// or nil for one not wanted.
func (s *Session) Wave(name string) []float32 {
	p := s.plug(name)
	if p == nil {
		return nil
	}
	out := make([]float32, tapLen)
	p.tapMu.Lock()
	n := copy(out, p.tap[p.tapAt:])
	copy(out[n:], p.tap[:p.tapAt])
	p.tapMu.Unlock()
	return out
}

// Live is a plug-in as it sounds now, for a page to show: the loudest
// sample of the last block that went into it (an effect) and came out of
// it (1 is full scale), how long ago that block was, and the notes held.
type Live struct {
	Effect  bool
	In, Out float64
	Age     time.Duration
	Keys    []int
}

// Live is how the plug-in sounds now; ok is false for one not wanted.
func (s *Session) Live(name string) (Live, bool) {
	p := s.plug(name)
	if p == nil {
		return Live{}, false
	}
	l := Live{Effect: p.fx, In: math.Float64frombits(p.liveIn.Load()), Out: math.Float64frombits(p.liveOut.Load()),
		Age: time.Hour}
	if at := p.liveAt.Load(); at != 0 {
		l.Age = time.Duration(time.Now().UnixNano() - at)
	}
	p.evmu.Lock()
	for k := range p.keys {
		l.Keys = append(l.Keys, k)
	}
	p.evmu.Unlock()
	sort.Ints(l.Keys)
	return l, true
}

// take takes the helper for a block of sound, by until at the latest. A
// short question being answered (between) is waited for; a long job (a
// save, a restore, a restart) is not, and take reports false.
func (p *plug) take(wait bool, until time.Time) bool {
	if wait {
		p.lock <- struct{}{}
		return true
	}
	select {
	case p.lock <- struct{}{}:
		return true
	default:
	}
	if p.asking.Load() <= 0 {
		return false
	}
	t := time.NewTimer(min(time.Until(until), 2*chunkWait))
	defer t.Stop()
	select {
	case p.lock <- struct{}{}:
		return true
	case <-t.C:
		return false
	}
}

// chunkWait is the most a short question keeps the helper: the helper's
// own piece (2 ms) and the time its answer takes to come back.
const chunkWait = 5 * time.Millisecond

// made says a block of sound has been made, for between.
func (p *plug) made() {
	select {
	case p.ticked <- struct{}{}:
	default:
	}
}

// between runs fn with the helper to itself, right after a block of sound
// has been made, so that it is answered before the next block is wanted.
// fn must be quick: one question that the helper answers in a piece. With
// no sound being made (nothing plays it, or a render), it does not wait.
func (p *plug) between(fn func()) {
	if !p.s.cfg.Wait {
		select {
		case <-p.ticked:
		case <-time.After(50 * time.Millisecond):
		}
	}
	// counted before the lock is asked for and until it is let go: a
	// block that finds the lock taken must find the count there too
	p.asking.Add(1)
	p.lock <- struct{}{}
	defer func() {
		<-p.lock
		p.asking.Add(-1)
	}()
	fn()
}

// Process is plugin.FXHost's: a block goes through an effect and comes
// back, in place. It answers within the time a block allows or not at all:
// then the block is left as it was, and counted late.
func (s *Session) Process(name string, buf, side []float32) bool {
	p := s.plug(name)
	frames := len(buf) / 2
	if p == nil || !p.fx || !p.life.State().Sounding() || frames <= 0 || frames > s.cfg.MaxFrames {
		return false
	}
	late := func(why *atomic.Int64) bool {
		p.stale()
		p.blocks.Add(1)
		p.late.Add(1)
		why.Add(1)
		s.blocks.Add(1)
		s.late.Add(1)
		return false
	}
	if !p.take(s.cfg.Wait, time.Now().Add(s.cfg.Late)) {
		p.busyWith.Store(p.asked.Load())
		p.busyFor.Store(time.Now().UnixNano() - p.askedAt.Load())
		return late(&p.lateBusy) // being saved or restored
	}
	defer func() {
		<-p.lock
		p.made()
	}()
	if !p.life.State().Sounding() {
		return false // it was let go meanwhile
	}
	if p.mem == nil { // sound reaches an effect through shared memory only
		s.once("fxmem:"+key(p.name), "plug-in %s: effects need shared memory, which this system did not give; the sound goes by unchanged", p.info.Name)
		return false
	}
	if p.owed > 0 || p.fastOwed {
		wait := time.Duration(0)
		if s.cfg.Wait {
			wait = time.Minute
		}
		if p.settle(wait) != nil {
			return late(&p.lateOwed) // still busy with an earlier block
		}
	}
	mem := shm.Float32s(p.mem.Data)
	copy(mem[:2*frames], buf)
	var in float32 // what goes in, for Live
	for _, v := range buf {
		if v < 0 {
			v = -v
		}
		if v > in {
			in = v
		}
	}
	p.liveIn.Store(math.Float64bits(float64(in)))
	line := p.tickLine(frames)
	if len(side) >= 2*frames && len(mem) >= 2*s.cfg.MaxFrames+2*frames {
		copy(mem[2*s.cfg.MaxFrames:], side[:2*frames])
		line += "\tk"
	}
	if err := p.sendBlock(line); err != nil {
		return false
	}
	until := time.Now().Add(s.cfg.Late)
	if s.cfg.Wait {
		until = time.Now().Add(5 * time.Minute)
	}
	got, err := p.blockAnswer(until)
	p.lateLine(got)
	s.blocks.Add(1)
	p.blocks.Add(1)
	if err != nil {
		s.late.Add(1)
		p.late.Add(1)
		p.lateSlow.Add(1)
		if errors.Is(err, errRefused) {
			s.once("tick:"+key(p.name), "plug-in %s: %v", p.info.Name, err)
		}
		return false
	}
	copy(buf, mem[:2*frames])
	p.clean(buf)
	return true
}

// Flush runs silence through an effect until nothing more comes out (or a
// minute of it has), so a render that starts next does not begin with the
// tail of the last. It is for renders, which wait for each block.
func (s *Session) Flush(name string) {
	p := s.plug(name)
	if p == nil || !p.fx || !s.cfg.Wait {
		return
	}
	frames := min(s.cfg.MaxFrames, 480)
	buf := make([]float32, 2*frames)
	quiet := 0
	rate := int(s.cfg.Rate)
	for done := 0; done < 60*rate && quiet < rate/4; done += frames {
		clear(buf)
		if !s.Process(name, buf, nil) {
			return
		}
		quiet += frames
		for _, v := range buf {
			if v > 1e-6 || v < -1e-6 {
				quiet = 0
				break
			}
		}
	}
}

// Latency is plugin.FXHost's.
func (s *Session) Latency(name string) int {
	if p := s.plug(name); p != nil {
		return int(p.latency.Load())
	}
	return 0
}

// askLatency reads how late the plug-in's sound is. The caller holds the lock.
func (p *plug) askLatency() {
	lines, err := p.ask(5*time.Second, "latency\t1")
	if err != nil {
		return
	}
	for _, l := range lines {
		if f := strings.Split(l, "\t"); f[0] == "latency" && len(f) == 2 {
			n, _ := strconv.Atoi(f[1])
			p.latency.Store(int32(max(0, n)))
		}
	}
}

// stale marks the waiting events as late: their block was skipped, so they
// go at the start of the next one.
func (p *plug) stale() {
	p.evmu.Lock()
	for i := range p.evs {
		p.evs[i].queued = true
	}
	p.evmu.Unlock()
}

// Quiet is plugin.Host's: it ends every note that is held.
func (s *Session) Quiet() {
	s.mu.Lock()
	ps := append([]*plug(nil), s.order...)
	s.mu.Unlock()
	for _, p := range ps {
		p.evmu.Lock()
		for k := range p.keys {
			p.evs = append(p.evs, event{note: true, id: uint32(k)})
		}
		clear(p.keys)
		p.evmu.Unlock()
	}
}

// tickLine takes the queued events and writes the block's line.
func (p *plug) tickLine(frames int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "tick\t1\t%d\t", frames)
	p.evmu.Lock()
	for _, e := range p.evs {
		at := e.at
		if e.queued {
			at = 0 // it was for a block that was skipped: as soon as possible
		}
		at = max(0, min(frames-1, at))
		if e.bend {
			fmt.Fprintf(&b, "b,%d,%g,%d;", e.id, e.value, at)
		} else if e.note {
			on := 0
			if e.on {
				on = 1
			}
			fmt.Fprintf(&b, "n,%d,%d,%g,%d;", on, e.id, e.value, at)
		} else {
			fmt.Fprintf(&b, "p,%d,%g,%d;", e.id, e.value, at)
		}
	}
	p.evs = p.evs[:0]
	p.evmu.Unlock()
	return b.String()
}

// Stats counts the blocks plug-ins have been asked for and how many of
// them did not arrive in time (and so were silent).
func (s *Session) Stats() (blocks, late int64) { return s.blocks.Load(), s.late.Load() }

// Out is plugin.Host's.
func (s *Session) Out(name string) []float32 {
	if p := s.plug(name); p != nil && p.has {
		return p.out
	}
	return nil
}

// Close stops every plug-in and its helper.
func (s *Session) Close() {
	s.mu.Lock()
	ps := s.order
	s.plugs, s.order, s.gone, s.shut = map[string]*plug{}, nil, nil, true
	s.mu.Unlock()
	for _, p := range ps {
		select {
		case p.lock <- struct{}{}:
		case <-time.After(2 * time.Second):
		}
		p.life.To(plugin.Closed)
		if p.h != nil {
			p.h.Stop(time.Second)
		}
		p.mem.Close()
		p.mem = nil
	}
}

// PlugView is one wanted plug-in, for a screen that lists them.
type PlugView struct {
	Name string      // as the set asked for it
	Info plugin.Info // what it turned out to be, once found
	// State is "loading", "ready", "restarting" (after a crash) or
	// "stand-in" (it would not load, and a built-in synth plays for it).
	State  string
	Why    string // for a stand-in: what went wrong
	Preset string // the preset file asked for
	Blocks int64  // blocks of sound asked of it
	Late   int64  // and how many came too late to be heard
	// of the late ones: the plug-in was being asked something else, was
	// still making an earlier block, or did not answer in time
	LateBusy, LateOwed, LateSlow int64
	BusyWith                     string        // what it was being asked, the last time
	BusyFor                      time.Duration // and how long ago it had been asked, when the block gave up
	Crashes                      int64
	Effect                       bool  // an effect, not an instrument
	Notes                        int64 // notes it was given to play
	// Bad counts the samples it made that were not sound (not numbers, or
	// far past full scale) and were made silent; Peak is the loudest sample
	// of the rest (1 is full scale).
	Bad  int64
	Peak float64
	// Silent is an instrument that was given notes and made no sound at all.
	Silent bool
}

// Plugs lists the plug-ins wanted so far, in the order they were asked for.
func (s *Session) Plugs() []PlugView {
	s.mu.Lock()
	ps := append([]*plug(nil), s.order...)
	s.mu.Unlock()
	out := make([]PlugView, 0, len(ps))
	for _, p := range ps {
		v := PlugView{Name: p.name, Blocks: p.blocks.Load(), Late: p.late.Load(), Crashes: p.crashes.Load(), Effect: p.fx, Notes: p.notes.Load(),
			LateBusy: p.lateBusy.Load(), LateOwed: p.lateOwed.Load(), LateSlow: p.lateSlow.Load(),
			Bad: p.bad.Load(), Peak: math.Float64frombits(p.badPeak.Load())}
		if w := p.busyWith.Load(); w != nil {
			v.BusyWith = *w
			v.BusyFor = time.Duration(p.busyFor.Load())
		}
		v.Silent = !p.fx && v.Notes > 0 && v.Blocks > v.Late && v.Peak == 0
		p.evmu.Lock()
		v.Preset = p.preset
		if p.failed != nil {
			v.Why = p.failed.Error()
		}
		p.evmu.Unlock()
		switch st := p.life.State(); {
		case st.Sounding():
			v.State, v.Info = "ready", p.info
		case st == plugin.Closed:
			v.State = "stand-in"
		case st == plugin.Crashed || st == plugin.Recovering:
			v.State, v.Info = "restarting", p.info
		default:
			v.State = "loading"
		}
		out = append(out, v)
	}
	return out
}

// Values are the controls of a plug-in that a set has changed, by id, and
// what each was set to.
func (s *Session) Values(name string) map[uint32]float64 {
	p := s.plug(name)
	if p == nil {
		return nil
	}
	p.evmu.Lock()
	defer p.evmu.Unlock()
	out := make(map[uint32]float64, len(p.sets))
	for k, v := range p.sets {
		out[k] = v
	}
	return out
}

// Restart stops a plug-in's helper and loads the plug-in afresh, with the
// preset it had: for one that has been given up on, or is misbehaving.
func (s *Session) Restart(name string) {
	s.mu.Lock()
	p := s.plugs[key(name)]
	if p == nil || s.shut {
		s.mu.Unlock()
		return
	}
	delete(s.plugs, key(name))
	for i, o := range s.order {
		if o == p {
			s.order = append(s.order[:i:i], s.order[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	p.evmu.Lock()
	preset := p.preset
	p.evmu.Unlock()
	go func() { // let it finish what it is doing, then stop it
		select {
		case p.lock <- struct{}{}:
		case <-time.After(5 * time.Second):
		}
		p.life.To(plugin.Closed)
		if p.h != nil {
			p.h.Stop(time.Second)
		}
		p.mem.Close()
	}()
	s.want(p.name, p.fx)
	if preset != "" {
		s.Preset(p.name, preset)
	}
}

// ReloadPreset loads a plug-in's preset file again, as it is on disk now.
func (s *Session) ReloadPreset(name string) bool {
	p := s.plug(name)
	if p == nil {
		return false
	}
	p.evmu.Lock()
	path := p.preset
	p.loaded = ""
	p.evmu.Unlock()
	if path == "" {
		return false
	}
	s.kickPreset(p)
	return true
}
