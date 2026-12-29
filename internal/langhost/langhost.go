// Package langhost is susynth's side of a language that a module runs in its
// helper: a program of the module's own, beside susynth (kit/langhelp has the
// lines the two talk in). A Host starts the helper when a copy of the language
// is first asked for, and again when one is asked for after the helper has
// ended.
//
// The helper is not trusted to end by itself, to read what it is sent, or to
// say only what it should: see langhelp.Line. What it answers is checked where
// it is asked (internal/modhost).
package langhost

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/min-tools/run"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// Config says how to run a language's helper.
type Config struct {
	Name string // what a person reads of it: "the sonicpi module's language"
	// Program is the helper's file, asked for each time it is started: it is
	// then held to what its module says of it. An error is why there is none.
	Program func() (path string, err error)
	// Log is told of a helper that ended and was not stopped (nil: nobody is).
	Log func(text string)
}

// Host is a language's helper: running, or to be started.
type Host struct {
	cfg  Config
	turn chan struct{} // taken by who starts it

	mu     sync.Mutex // never held as it is started, asked or ended
	line   *langhelp.Line
	closed bool
}

// greets is how long a helper has to greet: far more than it needs, as it may be read
// from a slow disk, or started beside much else.
const greets = time.Minute

// New is the host of a helper, which is not started yet.
func New(cfg Config) *Host { return &Host{cfg: cfg, turn: make(chan struct{}, 1)} }

// Of is the host of the language of m, a module whose helper is a language
// (modules.KindBoth). The module is read and checked again each time the helper
// is started: the program that runs is the one its manifest names then.
func Of(m modules.Module, log func(text string)) *Host {
	return New(Config{Name: "the " + m.Name + " module's language", Log: log, Program: func() (string, error) {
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

// Open opens a copy of the language, which may take it so long (most), once the
// helper runs. cache is a folder for what is made of its files, or "".
func (h *Host) Open(cache string, most time.Duration) (*langhelp.Copy, error) {
	began := time.Now()
	for again := false; ; again = true {
		l, err := h.running()
		if err != nil {
			return nil, err
		}
		c, err := l.Open(cache, most)
		// a helper that ended as it was asked may have ended for another copy's
		// sake: it is asked once more, of one that is started afresh. Not where
		// it is this that it took too long over
		if err == nil || again || !errors.Is(err, langhelp.ErrGone) || time.Since(began) >= most {
			return c, err
		}
	}
}

// running is the line to the helper, started if it does not run.
func (h *Host) running() (*langhelp.Line, error) {
	h.turn <- struct{}{} // for as long as greets, at most
	defer func() { <-h.turn }()
	h.mu.Lock()
	l, closed := h.line, h.closed
	h.mu.Unlock()
	switch {
	case closed:
		return nil, errClosed
	case l != nil && l.Err() == nil:
		return l, nil
	}
	l, err := h.start()
	if err != nil {
		return nil, fmt.Errorf("%s does not start: %w", h.cfg.Name, err)
	}
	h.mu.Lock()
	h.line, closed = l, h.closed
	h.mu.Unlock()
	if closed {
		l.Stop()
		return nil, errClosed
	}
	return l, nil
}

func (h *Host) start() (*langhelp.Line, error) {
	path, err := h.cfg.Program()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, langhelp.Arg)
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
	l, err := langhelp.Talk(in, out, func() { cmd.Process.Kill() }, greets)
	if err != nil {
		cmd.Wait()
		return nil, last.after(err)
	}
	go func() {
		<-l.Gone()
		cmd.Wait() // all it wrote has been read
		h.mu.Lock()
		closed := h.closed
		h.mu.Unlock()
		if !closed && h.cfg.Log != nil {
			h.cfg.Log(fmt.Sprintf("%s stopped, and is started again when it is next asked: %v", h.cfg.Name, last.after(l.Err())))
		}
	}()
	return l, nil
}

// Close ends the helper, whatever it is doing, and has it not started again. It
// does not wait.
func (h *Host) Close() {
	h.mu.Lock()
	h.closed = true
	l := h.line
	h.mu.Unlock()
	if l != nil {
		l.Stop()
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

// after is err with what the helper said of it, where it said anything: the
// first line of a Go program's panic, or the last line of all.
func (t *tail) after(err error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	said := ""
	for line := range bytes.Lines(t.b) {
		if text := langhelp.Words(string(line)); text != "" {
			said = text
			if strings.HasPrefix(text, "panic: ") || strings.HasPrefix(text, "fatal error: ") {
				break
			}
		}
	}
	if said == "" {
		return err
	}
	return fmt.Errorf("%w (%s)", err, said)
}
