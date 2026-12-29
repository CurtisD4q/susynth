// Package voicehost is susynth's side of the voices a module brings: what sounds
// the notes of its language, in the module's helper, a program beside susynth
// (kit/voicehelp has the lines the two talk in, and the memory the sound comes
// back through). A Host starts the helper, watches it, and starts it again; what
// it opens for each set that plays is an ahead.Source.
//
// A helper that hangs or ends holds nothing up: its parts are silent within the
// tenth of a second it had made ahead, and the rest plays on. It is started
// again, and given the notes from that moment. What was ringing is lost. After
// three times in a minute it is left stopped, and that is said.
package voicehost

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/min-tools/run"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// Config says how to run a module's voices.
type Config struct {
	Name string // what a person reads of it: "the sonicpi module's voices"
	// Program is the helper's file, asked for each time it is started: it is
	// then held to what its module says of it. An error is why there is none.
	Program func() (path string, err error)
	// Log is told of a helper that ended, or was ended, and of what it has to
	// say (nil: nobody is).
	Log func(text string)
	// Hangs is how long it may be to make sound, and make none, before it is
	// taken for hung (0: two seconds).
	Hangs time.Duration
	// Samples are the person's own, for voices that sound them (nil: those that a set of
	// susynth's can name).
	Samples Samples
}

const (
	// greets is how long a helper has to greet and to say what it can sound.
	greets = time.Minute
	// often is how many times in a minute it may end before it is left stopped.
	often = 3
	// look is how often it is looked at.
	look = 50 * time.Millisecond
)

// Host is a module's voices: running, to be started, or left stopped.
type Host struct {
	cfg  Config
	own  *own
	turn sync.Mutex // held by who starts it, and by who ends it for hanging

	mu      sync.Mutex // never held as it is started or ended
	line    *voicehelp.Line
	names   voicehelp.Names // as it last said them
	sources map[*source]bool
	ended   []time.Time // when it ended, of late
	stopped error       // why it is not started again
	closed  bool
}

// New is the host of a helper, which is not started yet.
func New(cfg Config) *Host {
	if cfg.Hangs <= 0 {
		cfg.Hangs = 2 * time.Second
	}
	if cfg.Samples == nil {
		cfg.Samples = folder{}
	}
	h := &Host{cfg: cfg, sources: map[*source]bool{}}
	h.own = newOwn(cfg.Samples, h.log)
	return h
}

// Of is the host of the voices of m, a module that has them (Manifest.Voices).
// The module is read and checked again each time the helper is started: the
// program that runs is the one its manifest names then.
func Of(m modules.Module, log func(text string)) *Host {
	return New(Config{Name: "the " + m.Name + " module's voices", Log: log, Program: func() (string, error) {
		m, err := modules.Again(m)
		if err != nil {
			return "", err
		}
		path, ok := m.Helper(runtime.GOOS, runtime.GOARCH)
		if !ok {
			return "", fmt.Errorf("it has no program for this kind of computer (%s %s)", runtime.GOOS, runtime.GOARCH)
		}
		return path, nil
	}})
}

var errClosed = errors.New("it has been closed")

func (h *Host) log(text string) {
	if h.cfg.Log != nil {
		h.cfg.Log(text)
	}
}

// Open opens a source for a set that plays (ahead.Options.Sound), and starts the
// helper if it does not run.
func (h *Host) Open(o lang.Options) (ahead.Source, error) {
	if err := h.revive(); err != nil { // whoever opens one asks for them to be tried again
		return nil, err
	}
	if _, err := h.running(); err != nil {
		return nil, err
	}
	s := &source{h: h, rate: o.SampleRate, gave: make(chan struct{}, 1)}
	s.forget()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, errClosed
	}
	h.sources[s] = true
	return s, nil
}

// running is the line to the helper, started if it does not run.
func (h *Host) running() (*voicehelp.Line, error) {
	h.turn.Lock()
	defer h.turn.Unlock()
	h.mu.Lock()
	l, closed, stopped := h.line, h.closed, h.stopped
	h.mu.Unlock()
	switch {
	case closed:
		return nil, errClosed
	case stopped != nil:
		return nil, stopped
	case l != nil && l.Err() == nil:
		return l, nil
	}
	l, err := h.start()
	if err != nil {
		return nil, fmt.Errorf("%s do not start: %w", h.cfg.Name, err)
	}
	h.mu.Lock()
	h.line, h.names, closed = l, l.Names(), h.closed
	h.mu.Unlock()
	if closed {
		l.End(errClosed)
		return nil, errClosed
	}
	go h.watch(l)
	return l, nil
}

func (h *Host) start() (*voicehelp.Line, error) {
	path, err := h.cfg.Program()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, voicehelp.Arg)
	cmd.Env = append(run.BaseEnv(), modwire.InterfaceEnv+"="+strconv.Itoa(modwire.Interface), modwire.KnowsEnv+"="+strings.Join(modwire.Knows(), " "))
	last := &tail{}
	cmd.Stderr = last
	cmd.WaitDelay = 2 * time.Second // should another program hold its output open
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	l, err := voicehelp.Talk(in, out, func() { _ = cmd.Process.Kill() }, greets, func(text string) { h.log(h.cfg.Name + ": " + text) })
	if err != nil {
		_ = cmd.Wait()
		return nil, last.after(err)
	}
	go func() {
		<-l.Gone()
		_ = cmd.Wait()
	}()
	return l, nil
}

// watch ends a helper that hangs, and starts another when it is gone.
func (h *Host) watch(l *voicehelp.Line) {
	t := time.NewTicker(look)
	defer t.Stop()
	type seen struct {
		p     *voicehelp.Player
		made  int64
		still int // how many looks it has got no further at
	}
	last := map[*source]seen{}
	for gone := false; !gone; {
		select {
		case <-l.Gone():
			gone = true
			continue
		case <-t.C:
		}
		all := h.all()
		for s := range last {
			if !slices.Contains(all, s) {
				delete(last, s)
			}
		}
		for _, s := range all {
			p := s.player()
			if p == nil {
				continue
			}
			made, wants := p.Progress()
			was := last[s]
			// looks are counted, and not the time: where the whole computer
			// slept, or susynth did, nothing hung
			if was.p == p && was.made == made && wants {
				was.still++
			} else {
				was = seen{p: p, made: made}
			}
			last[s] = was
			if was.still >= int(h.cfg.Hangs/look) {
				l.End(fmt.Errorf("they made no sound in %v", h.cfg.Hangs))
				break
			}
		}
	}
	h.again(l.Err())
}

// again starts another helper in the place of one that is gone, and gives it
// what plays.
func (h *Host) again(why error) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.ended = slices.DeleteFunc(h.ended, func(at time.Time) bool { return time.Since(at) > time.Minute })
	h.ended = append(h.ended, time.Now())
	if len(h.ended) >= often {
		h.stopped = fmt.Errorf("%s stopped again and again (%w)", h.cfg.Name, why)
		h.mu.Unlock()
		h.log(h.cfg.Name + " stopped again and again, and are left stopped: what they play is silent. ^G, and then running the set, tries them once more (" + reason(why) + ")")
		return
	}
	h.mu.Unlock()
	l, err := h.running()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	if err != nil {
		h.stopped = err
		h.mu.Unlock()
		h.log(err.Error() + ". What they play is silent")
		return
	}
	h.mu.Unlock()
	h.log(h.cfg.Name + " stopped, and were started again: what was ringing is lost (" + reason(why) + ")")
	for _, s := range h.all() {
		s.mu.Lock()
		s.why = reason(why)
		s.mu.Unlock()
	}
	h.goOn(l)
}

// goOn has every set that plays go on in the helper of l.
func (h *Host) goOn(l *voicehelp.Line) {
	for _, s := range h.all() {
		s.goOn(l)
	}
}

func (h *Host) all() []*source {
	h.mu.Lock()
	defer h.mu.Unlock()
	all := make([]*source, 0, len(h.sources))
	for s := range h.sources {
		all = append(all, s)
	}
	return all
}

// revive starts a helper that was left stopped once more, for who asks.
func (h *Host) revive() error {
	h.mu.Lock()
	stopped := h.stopped != nil && !h.closed
	if stopped {
		h.stopped, h.ended = nil, nil
	}
	h.mu.Unlock()
	if !stopped {
		return nil
	}
	l, err := h.running()
	if err != nil {
		h.mu.Lock()
		h.stopped = err
		h.mu.Unlock()
		return err
	}
	h.goOn(l)
	return nil
}

// reason is why a helper ended, for a person.
func reason(err error) string {
	return strings.TrimPrefix(err.Error(), voicehelp.ErrGone.Error()+": ")
}

// try is revive beside whoever asks, who does not wait.
func (h *Host) try() {
	h.mu.Lock()
	stopped := h.stopped != nil
	h.mu.Unlock()
	if stopped {
		go func() {
			if err := h.revive(); err != nil {
				h.log(err.Error() + ". What they play is silent")
			}
		}()
	}
}

// Names are what the helper said it can sound.
func (h *Host) Names() voicehelp.Names {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.names
}

// now is the line to the helper, if it runs.
func (h *Host) now() *voicehelp.Line {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.line == nil || h.line.Err() != nil {
		return nil
	}
	return h.line
}

// Close ends the helper, whatever it is doing, and has it not started again. It
// does not wait.
func (h *Host) Close() {
	h.mu.Lock()
	h.closed = true
	l := h.line
	h.mu.Unlock()
	if l != nil {
		l.End(errClosed)
	}
}

// tail keeps the end of what a helper writes to its standard error: why it
// ended, if it says.
type tail struct {
	mu sync.Mutex
	b  []byte
}

const kept = 4 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p[max(0, len(p)-kept):]...)
	t.b = t.b[max(0, len(t.b)-kept):]
	return len(p), nil
}

// after is err with the last line the helper wrote, where it wrote any.
func (t *tail) after(err error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	said := ""
	for line := range bytes.Lines(t.b) {
		if text := voicehelp.Words(string(line)); text != "" {
			said = text
		}
	}
	if said == "" {
		return err
	}
	return fmt.Errorf("%w (%s)", err, said)
}
