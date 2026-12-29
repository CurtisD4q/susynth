// Package fxhost is susynth's side of an effects helper: a program a
// module brings, which runs beside susynth and makes the sound of effects
// (kit/fxhelp is the helper's side). A Host starts the helper, keeps it
// running, and is a source of effects (fx.Source) the engine can take its
// effects from: each effect it gives hands its sound to the helper and
// waits for the answer, block by block.
//
// The sound that comes back is the helper's, bit for bit, and is waited
// for: an effect is never late by a block. A helper that stops is started
// again, and its effects are made again as they were, without what was
// still ringing in them. So is one that hangs, which is ended first: where
// an effect does not answer, the helper itself is asked something, and one
// that does not answer that either hangs. While it is gone, or if an effect
// does not answer in time, the sound goes by unchanged.
package fxhost

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/min-tools/helper"
	"github.com/CurtisD4q/min-tools/run"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

var shareMem = beside.Share // a test has none to give

// Config says how to run an effects helper.
type Config struct {
	Path string        // the helper program
	Name string        // what a person reads of it: "the sonicpi module's effects"
	Wait time.Duration // how long a block is waited for; 0: two seconds
	Log  func(warn bool, text string)
}

// Host is a running effects helper, as a source of effects.
type Host struct {
	cfg   Config
	run   helper.Config // how it is started, and started again
	h     atomic.Pointer[helper.Helper]
	names []fxhelp.Named

	mu     sync.Mutex    // held as gone and gen change with the helper, and as it is closed
	closed bool          // no helper is started any more
	asking atomic.Bool   // whether it answers at all is being asked (ask)
	pong   chan struct{} // it answered
	odd    chan struct{} // it wrote a line that is none of fxhelp's
	hung   []time.Time   // when it was ended for going wrong, of late; of who holds asking

	gone atomic.Bool   // the helper is not running now
	gen  atomic.Uint32 // how many times it has been started
	next atomic.Uint32 // the next effect's number
	full atomic.Bool   // that there was no memory to share has been said, and there has been none since
	stop chan struct{}

	toldAt atomic.Int64 // when what the helper had to say was last shown
	missMu sync.Mutex
	missed map[string]time.Time // when an effect it did not make was last said, by name
	once   sync.Once
}

// Supported reports whether this system can run an effects helper: it
// needs memory two programs share.
func Supported() bool { return beside.CanShare() }

// collectSooner has a helper written in Go look for free memory once it has
// grown by a quarter; Go itself waits until it has doubled. An effect with
// a finalizer is freed a round late, and with doubling each round then comes
// later than the last: the memory would never level off.
const collectSooner = "GOGC=25"

// Open starts the helper and asks it which effects it has.
func Open(cfg Config) (*Host, error) {
	if !Supported() {
		return nil, errors.New("effects from a module need memory two programs share, which this system does not have yet")
	}
	if cfg.Wait <= 0 {
		cfg.Wait = 2 * time.Second
	}
	if cfg.Name == "" {
		cfg.Name = "effects helper"
	}
	host := &Host{cfg: cfg, stop: make(chan struct{}), pong: make(chan struct{}, 1), odd: make(chan struct{}, 1)}
	named := make(chan []fxhelp.Named, 1)
	host.run = helper.Config{
		StartTimeout: greets,
		Name:         cfg.Name, Path: cfg.Path, Protocol: fxhelp.Protocol, Version: fxhelp.Version,
		Env: append(run.BaseEnv(), collectSooner, modwire.InterfaceEnv+"="+strconv.Itoa(modwire.Interface), modwire.KnowsEnv+"="+strings.Join(modwire.Knows(), " ")),
		OnLine: func(line string) {
			var got fxhelp.Names
			text, says := strings.CutPrefix(line, "say\t")
			list, names := strings.CutPrefix(line, "names\t")
			if names {
				var err error
				got, err = fxhelp.ReadNames([]byte(list))
				names = err == nil
			}
			switch {
			case says:
				host.told(text)
			case names:
				select {
				case named <- got.Effects:
				default:
				}
				select {
				case host.pong <- struct{}{}:
				default:
				}
			default:
				select {
				case host.odd <- struct{}{}:
				default:
				}
			}
		},
		OnRestart: func(int, string) {
			host.back()
			host.log(true, cfg.Name+" stopped and was started again: its effects begin again")
		},
		OnFail: func(why string) {
			host.gone.Store(true)
			host.log(true, cfg.Name+" stopped and is not started again ("+why+"): the sound goes by its effects unchanged")
		},
	}
	h, err := helper.Start(host.run)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfg.Name, err)
	}
	host.h.Store(h)
	if err := h.Send("names"); err != nil {
		h.Stop(time.Second)
		return nil, err
	}
	select {
	case host.names = <-named:
	case <-host.odd:
		h.Stop(time.Second)
		return nil, fmt.Errorf("%s %s", cfg.Name, wroteOdd)
	case <-time.After(greets):
		h.Stop(time.Second)
		return nil, fmt.Errorf("%s did not say which effects it has", cfg.Name)
	}
	for _, n := range host.names {
		if n.Name == "" || strings.ContainsAny(n.Name, "\t\n\r ") {
			h.Stop(time.Second)
			return nil, fmt.Errorf("%s names an effect that is not a word", cfg.Name)
		}
	}
	slices.SortFunc(host.names, func(a, b fxhelp.Named) int { return strings.Compare(a.Name, b.Name) })
	go host.watch()
	return host, nil
}

// told shows what the helper has to say (fx.Teller), in the module's name.
// More than a line a second is not for a person: the rest is left out.
func (host *Host) told(text string) {
	if text = fxhelp.Words(text); text == "" {
		return
	}
	now := time.Now().UnixNano()
	if was := host.toldAt.Load(); was != 0 && now-was < int64(time.Second) || !host.toldAt.CompareAndSwap(was, now) {
		return
	}
	host.log(true, host.cfg.Name+": "+text)
}

// notMade says that the helper did not make an effect it lists: once for
// each name in ten seconds, as a set may ask for many.
func (host *Host) notMade(name string) {
	host.missMu.Lock()
	defer host.missMu.Unlock()
	if at, ok := host.missed[name]; ok && time.Since(at) < 10*time.Second {
		return
	}
	if host.missed == nil {
		host.missed = map[string]time.Time{}
	}
	host.missed[name] = time.Now()
	host.log(true, fmt.Sprintf("%s: %s is one of its effects and it did not make it, and the sound goes by it unchanged", host.cfg.Name, name))
}

// back is for when a helper has been started again: every effect is made
// again when it next has sound.
func (host *Host) back() {
	host.mu.Lock()
	defer host.mu.Unlock()
	host.gen.Add(1)
	host.gone.Store(host.closed)
}

// mostHung is how often a helper may go wrong within a minute and be started
// again, as one that stops may stop.
const mostHung = 3

// greets is how long a helper has to greet, and then to say which effects it has: far
// more than it needs, as it may be started beside much else.
const greets = time.Minute

// What a helper is ended for.
const (
	noAnswer = "did not answer"
	wroteOdd = "wrote a line that is none of " + fxhelp.Protocol + "'s"
)

// ask finds out, beside the sound, whether the helper hangs or only one of
// its effects does. One that hangs is ended and started again: it would
// not end by itself, and none of its effects would be heard again.
func (host *Host) ask() {
	if host.gone.Load() || host.asking.Swap(true) {
		return
	}
	go func() {
		defer host.asking.Store(false)
		h := host.h.Load()
		select { // what it answered before
		case <-host.pong:
		default:
		}
		if h.Send("names") != nil {
			return // it has stopped, and is started again for that
		}
		select {
		case <-host.pong:
			return // it is one effect: the others are heard
		case <-host.stop:
			return
		case <-time.After(host.cfg.Wait * 2 / 5):
		}
		if h.State() == helper.Running {
			host.startAgain(h, noAnswer)
		}
	}()
}

// heardOdd ends a helper that wrote a line that is none of fxhelp's, as those of
// a language and of voices are ended, and starts another. It reports false where
// it is being asked whether it answers: then this is to be tried again.
func (host *Host) heardOdd() bool {
	if host.asking.Swap(true) {
		return false
	}
	go func() {
		defer host.asking.Store(false)
		if h := host.h.Load(); h.State() == helper.Running {
			host.startAgain(h, wroteOdd)
		}
		host.heard() // it may have written more of them
	}()
	return true
}

// startAgain ends h, which went wrong in the way that why says, and starts
// another in its place. It is called with asking held.
func (host *Host) startAgain(h *helper.Helper, why string) {
	host.gone.Store(true) // whoever waits for it waits no longer
	h.Stop(0)
	host.hung = slices.DeleteFunc(host.hung, func(at time.Time) bool { return time.Since(at) > time.Minute })
	if len(host.hung) >= mostHung {
		host.log(true, host.cfg.Name+" "+why+", again and again: the program is ended and not started again, and the sound goes by unchanged")
		return
	}
	host.hung = append(host.hung, time.Now())
	host.mu.Lock()
	closed := host.closed
	host.mu.Unlock()
	if closed {
		return
	}
	next, err := helper.Start(host.run)
	if err != nil {
		host.log(true, host.cfg.Name+" "+why+": the program was ended and does not start again ("+err.Error()+"), and the sound goes by unchanged")
		return
	}
	host.mu.Lock()
	host.h.Store(next)
	closed = host.closed
	host.mu.Unlock()
	if closed {
		next.Stop(0)
		return
	}
	host.back()
	host.log(true, host.cfg.Name+" "+why+": the program was ended and started again, and its effects begin again")
}

// watch notices a helper that has stopped, so that no block waits its
// whole time for one that cannot answer.
func (host *Host) watch() {
	t := time.NewTicker(5 * time.Millisecond)
	defer t.Stop()
	odd := false
	for {
		select {
		case <-host.stop:
			return
		case <-t.C:
			host.mu.Lock() // or it could say so of a helper that is back by now
			if host.h.Load().State() != helper.Running {
				host.gone.Store(true)
			}
			host.mu.Unlock()
			if odd = odd || host.heard(); odd {
				odd = !host.heardOdd()
			}
		}
	}
}

// heard reports whether the helper wrote a line that is none of fxhelp's.
func (host *Host) heard() bool {
	select {
	case <-host.odd:
		return true
	default:
		return false
	}
}

func (host *Host) log(warn bool, text string) {
	if host.cfg.Log != nil {
		host.cfg.Log(warn, text)
	}
}

// Close stops the helper. Effects it gave let their sound go by unchanged
// from then on.
func (host *Host) Close() {
	host.once.Do(func() {
		close(host.stop)
		host.mu.Lock()
		host.closed = true
		host.gone.Store(true)
		h := host.h.Load()
		host.mu.Unlock()
		h.Stop(2 * time.Second)
	})
}

// number is one for a new effect, from 1 and below 1<<32.
func (host *Host) number() uint32 {
	for {
		if n := host.next.Add(1); n != 0 {
			return n
		}
	}
}

// Names are the effects the helper has, sorted.
func (host *Host) Names() []string {
	out := make([]string, len(host.names))
	for i, n := range host.names {
		out[i] = n.Name
	}
	return out
}

// DefaultMix is the mix the helper gave for name; 1 for a name it has not.
func (host *Host) DefaultMix(name string) float64 {
	for _, n := range host.names {
		if n.Name == name {
			return n.Mix
		}
	}
	return 1
}

// Times are the options of name that the helper said are times (fx.Timed).
func (host *Host) Times(name string) (options []string, said bool) {
	for _, n := range host.names {
		if n.Name == name && n.Times != nil {
			return *n.Times, true
		}
	}
	return nil, false
}

// FromHz leaves the options as the set gave them: the helper turns them
// into what its effects take, when it is given them.
func (host *Host) FromHz(string, map[string]float64) {}

// New is the helper's effect called name, or nil where it has none of
// that name or the helper is gone. An effect the helper lists and then
// does not make is said once, and what is given lets the sound by
// unchanged: whoever asked holds an effect, and does not ask again for
// every block.
func (host *Host) New(name string, sr float64, o map[string]float64) fx.Unit {
	if !slices.Contains(host.Names(), name) {
		return nil
	}
	u := &unit{host: host, id: host.number(), name: name, sr: sr, opts: map[string]float64{}}
	for k, v := range o {
		u.opts[k] = v
	}
	if err := u.share(); err != nil { // asked for again with the next block: there may be some then
		if !host.full.Swap(true) {
			host.log(true, fmt.Sprintf("%s: no memory to share for %s, and the sound goes by it unchanged until there is: %v", host.cfg.Name, name, err))
		}
		return nil
	}
	host.full.Store(false)
	// one the helper only did not answer for may be there yet, or is made by
	// the helper that is started in its place
	if !u.make() && u.gave == 0 {
		u.Free()
		if host.gone.Load() {
			return nil
		}
		host.notMade(name)
		return passed{}
	}
	// an effect that is only forgotten, and not given back (Free): the
	// helper's half and the memory go when that is noticed
	runtime.SetFinalizer(u, (*unit).Free)
	return u
}

// passed stands for an effect that could not be made: the sound goes by.
type passed struct{}

func (passed) Process(out, in []float32) { copy(out, in) }
func (passed) Set(map[string]float64)    {}
func (passed) SetKey([]float32)          {}
func (passed) KillDelay() float64        { return 0 }

// unit is one effect in the helper, as the engine holds it.
type unit struct {
	host *Host
	id   uint32
	name string
	sr   float64

	mu    sync.Mutex
	opts  map[string]float64 // all it has been given: what it is made again with
	reg   *beside.Region
	mem   fxhelp.Mem
	block uint32
	gen   uint32
	lost  bool          // the helper has not got it: the sound goes by
	late  bool          // lost, as it did not answer in time: it is back once it does
	gave  time.Duration // how long was waited for answers that did not come (Unanswered)
	bad   bool          // it gave what is not sound: it is not asked again, even by a helper started again
	key   []float32
	freed bool
}

// share gives the effect memory of its own to share with the helper, in
// place of any it had. It is called as make is.
func (u *unit) share() error {
	reg, err := shareMem("susynth-fx", fxhelp.MemSize)
	if err != nil {
		return err
	}
	mem, err := fxhelp.MemOf(reg)
	if err != nil {
		reg.Close()
		return err
	}
	u.reg.Close()
	u.reg, u.mem = reg, mem
	return nil
}

// make has the helper make the effect, with the options it has now, and
// waits until it has. The memory's file is then removed, for both have it
// open: none is left when susynth ends, however it ends. It is called with
// u.mu held, or before u is shared.
func (u *unit) make() bool {
	defer u.reg.Unlink()
	u.gen = u.host.gen.Load()
	u.block = 1
	atomic.StoreUint32(u.mem.Done, 0)
	line := fmt.Sprintf("new\t%d\t%s\t%s\t%s\t%s", u.id, u.name, fmtFloat(u.sr), u.reg.Path, fxhelp.Options(u.opts))
	u.late = false
	if u.host.gone.Load() || u.host.h.Load().Send(line) != nil {
		u.lost = true
		return false
	}
	done, how := u.await(1, 5*time.Second)
	u.lost, u.late = !done || how != fxhelp.OK, !done && !u.host.gone.Load()
	if u.late {
		u.sayLate()
	}
	return !u.lost
}

// await waits for the helper to finish a block, for so long at most, and has
// it asked whether it hangs where that takes long. It is called with u.mu
// held, or before u is shared.
func (u *unit) await(block uint32, most time.Duration) (done bool, how uint32) {
	began := time.Now()
	soon := min(u.host.cfg.Wait/2, most)
	done, how = beside.Await(u.mem.Done, u.mem.Status, block, began.Add(soon), &u.host.gone)
	if !done && !u.host.gone.Load() {
		u.host.ask()
		done, how = beside.Await(u.mem.Done, u.mem.Status, block, began.Add(most), &u.host.gone)
	}
	if !done {
		u.gave += time.Since(began)
	}
	return done, how
}

func (u *unit) sayLate() {
	u.host.log(true, fmt.Sprintf("%s: %s did not answer in time, and the sound goes by it unchanged", u.host.cfg.Name, u.name))
}

// Unanswered is how long was waited, since it was last asked, for answers
// that did not come: the sound may have dropped out for it.
func (u *unit) Unanswered() time.Duration {
	u.mu.Lock()
	defer u.mu.Unlock()
	d := u.gave
	u.gave = 0
	return d
}

func fmtFloat(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", v), "0"), ".")
}

// Set gives the effect options: only those present change.
func (u *unit) Set(o map[string]float64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for k, v := range o {
		u.opts[k] = v
	}
	if u.freed || u.lost || u.gen != u.host.gen.Load() {
		return // it is made again, with these, when it next has sound
	}
	u.host.h.Load().Send(fmt.Sprintf("set\t%d\t%s\t%s", u.id, u.name, fxhelp.Options(o)))
}

// SetKey gives the effect its sidechain for the next block.
func (u *unit) SetKey(key []float32) {
	u.mu.Lock()
	u.key = key
	u.mu.Unlock()
}

// KillDelay is 0: a helper does not say how long an effect sounds on.
func (u *unit) KillDelay() float64 { return 0 }

// Process writes the helper's sound for in to out. Where the helper does
// not answer, out is in: the sound goes by unchanged.
func (u *unit) Process(out, in []float32) {
	u.mu.Lock()
	defer u.mu.Unlock()
	key := u.key
	u.key = nil
	for at := 0; at < len(in); at += 2 * fxhelp.MaxFrames {
		end := min(at+2*fxhelp.MaxFrames, len(in))
		var k []float32
		if len(key) >= end {
			k = key[at:end]
		}
		if !u.hand(out[at:end], in[at:end], k) {
			copy(out[at:end], in[at:end])
		}
	}
}

// hand gives the helper one block and waits for its sound.
func (u *unit) hand(out, in, key []float32) bool {
	if u.freed || u.bad {
		return false
	}
	if u.gen != u.host.gen.Load() && !u.host.gone.Load() {
		// the helper was started again: the effect is made again, in new
		// memory, as the file of the old is gone
		if err := u.share(); err != nil {
			return false // tried again with the next block
		}
		u.make()
	}
	if u.late && atomic.LoadUint32(u.mem.Done) == u.block { // it answered after all
		u.late = false
		if u.lost = atomic.LoadUint32(u.mem.Status) != fxhelp.OK; !u.lost { // with what it was given meanwhile
			u.host.h.Load().Send(fmt.Sprintf("set\t%d\t%s\t%s", u.id, u.name, fxhelp.Options(u.opts)))
		}
	}
	if u.lost {
		return false
	}
	copy(u.mem.In, in)
	keyed := "0"
	if key != nil {
		copy(u.mem.Key, key)
		keyed = "1"
	}
	u.block++
	if u.block == 0 { // the count came round: 0 is no block, and 1 is the making
		u.block = 2
	}
	if u.host.h.Load().Send(fmt.Sprintf("tick\t%d\t%d\t%d\t%s", u.id, len(in)/2, u.block, keyed)) != nil {
		return false
	}
	done, how := u.await(u.block, u.host.cfg.Wait)
	if !done {
		if !u.host.gone.Load() {
			u.lost, u.late = true, true // it did not answer in time: it is not waited for again
			u.sayLate()
		}
		return false
	}
	if how != fxhelp.OK {
		return false
	}
	// what is not a number is not sound, and would silence whatever it
	// reached: the block goes by, and the effect is not asked again
	for _, x := range u.mem.Out[:len(out)] {
		if x != x || x > math.MaxFloat32 || x < -math.MaxFloat32 {
			u.bad = true
			u.host.log(true, fmt.Sprintf("%s: %s gave what is not sound (numbers that are not numbers), and the sound goes by it unchanged from here", u.host.cfg.Name, u.name))
			return false
		}
	}
	copy(out, u.mem.Out[:len(out)])
	return true
}

// Free lets the helper's effect and its memory go, for whoever is done with
// it and does not want to wait until Go finds that nothing holds it. The
// sound goes by it from then on.
func (u *unit) Free() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.freed {
		return
	}
	u.freed = true
	u.host.h.Load().Send(fmt.Sprintf("free\t%d", u.id))
	u.reg.Close()
}

// Free lets an effect the Host gave go: the helper forgets it, and its
// memory is given back. An effect of another source is left alone.
func Free(f fx.Unit) {
	if u, ok := f.(*unit); ok {
		u.Free()
	}
}
