// Package helper keeps a long-running helper program going for a program
// that hands it work it should not do in its own process: something that
// may crash (a third-party plug-in), block, or need other rights. Where
// run is for a pipeline that starts and ends, helper is for a companion
// that lives as long as the program does.
//
// The two talk in lines of text over the helper's standard input and
// output. The helper's first line says which protocol and version it
// speaks ("hello susynth-plughost 1"); a helper that says something else
// is stopped. When the helper ends on its own it is started again, after
// a short and growing pause, and OnRestart is told, so the program can
// bring it back to where it was. Too many restarts in a short time and it
// is given up on. Every unexpected end is recorded.
package helper

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/pmin-tools/action"
	"github.com/CurtisD4q/pmin-tools/run"
)

// State is how the helper is doing.
type State string

const (
	Starting   State = "starting"
	Running    State = "running"
	Restarting State = "restarting" // ended on its own; starting again
	Stopped    State = "stopped"    // stopped by the program
	Failed     State = "failed"     // ended too often; given up on
)

// Config says what to run and how to look after it.
type Config struct {
	// Name is what a person reads: "plug-in host".
	Name string
	Path string
	Args []string
	// Env is the helper's environment; nil means run.BaseEnv().
	Env []string

	// Protocol and Version are what this side speaks. The helper must
	// greet with the same protocol and a version from MinVersion (0 means
	// Version) to Version.
	Protocol   string
	Version    int
	MinVersion int

	// StartTimeout is how long the helper has to greet; 0 means 10 s.
	StartTimeout time.Duration
	// Restarts is how many restarts are allowed within Window before it
	// is given up on: 0 means 3, and below 0 means never restart. Window
	// 0 means a minute. Backoff is the first pause, doubled for each
	// restart in the window; 0 means 200 ms.
	Restarts int
	Window   time.Duration
	Backoff  time.Duration

	// OnLine receives each line the helper writes after its greeting. It
	// is called from another goroutine, one line at a time.
	OnLine func(line string)
	// OnRestart is called after the helper has started again and greeted:
	// the place to send it what it needs to carry on.
	OnRestart func(attempt int, why string)
	// OnFail is called once when the helper is given up on.
	OnFail func(why string)
	// Record, optional, keeps an entry for every unexpected end.
	Record action.Recorder
}

// Errors Start and Send return.
var (
	ErrNotRunning = errors.New("the helper is not running")
	ErrGreeting   = errors.New("the helper did not greet as expected")
)

// Hello is the first line a helper writes: its protocol and version.
func Hello(w io.Writer, protocol string, version int) error {
	_, err := fmt.Fprintf(w, "hello %s %d\n", protocol, version)
	return err
}

// ParseHello reads a greeting line.
func ParseHello(line string) (protocol string, version int, ok bool) {
	f := strings.Fields(line)
	if len(f) != 3 || f[0] != "hello" {
		return "", 0, false
	}
	v, err := strconv.Atoi(f[2])
	if err != nil || v < 0 {
		return "", 0, false
	}
	return f[1], v, true
}

// Helper is a running helper program and the watch kept on it.
type Helper struct {
	cfg Config

	mu       sync.Mutex
	state    State
	in       io.WriteCloser
	cmd      *exec.Cmd
	version  int
	stopping bool
	stop     chan struct{}
	done     chan struct{}
}

// Start runs the helper and waits for its greeting. When it returns nil
// the helper is running and watched until Stop.
func Start(cfg Config) (*Helper, error) {
	if cfg.Path == "" || cfg.Protocol == "" {
		return nil, errors.New("helper: Path and Protocol are needed")
	}
	if cfg.MinVersion == 0 || cfg.MinVersion > cfg.Version {
		cfg.MinVersion = cfg.Version
	}
	if cfg.StartTimeout <= 0 {
		cfg.StartTimeout = 10 * time.Second
	}
	if cfg.Restarts == 0 {
		cfg.Restarts = 3
	}
	if cfg.Window <= 0 {
		cfg.Window = time.Minute
	}
	if cfg.Backoff <= 0 {
		cfg.Backoff = 200 * time.Millisecond
	}
	if cfg.Name == "" {
		cfg.Name = cfg.Protocol
	}
	h := &Helper{cfg: cfg, state: Starting, stop: make(chan struct{}), done: make(chan struct{})}
	exit, err := h.launch()
	if err != nil {
		h.mu.Lock()
		h.state = Failed
		h.mu.Unlock()
		close(h.done)
		return nil, err
	}
	go h.watch(exit)
	return h, nil
}

// State says how the helper is doing.
func (h *Helper) State() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

// Version is the protocol version the running helper greeted with.
func (h *Helper) Version() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.version
}

// Send writes one line to the helper. Lines must not hold a newline.
func (h *Helper) Send(line string) error {
	if strings.ContainsAny(line, "\r\n") {
		return errors.New("helper: a line cannot hold a newline")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.state != Running {
		return ErrNotRunning
	}
	_, err := io.WriteString(h.in, line+"\n")
	return err
}

// Stop ends the helper: it closes its input, which a helper takes as the
// sign to finish, and ends it after grace if it has not.
func (h *Helper) Stop(grace time.Duration) {
	h.mu.Lock()
	if !h.stopping {
		h.stopping = true
		close(h.stop)
		if h.in != nil {
			h.in.Close()
		}
	}
	cmd := h.cmd
	h.mu.Unlock()
	select {
	case <-h.done:
		return
	case <-time.After(grace):
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	<-h.done
}

// Done is closed when the helper has stopped or been given up on.
func (h *Helper) Done() <-chan struct{} { return h.done }

// launch starts the program and waits for its greeting. The channel gets
// how it ended.
func (h *Helper) launch() (<-chan error, error) {
	cmd := exec.Command(h.cfg.Path, h.cfg.Args...)
	cmd.Env = h.cfg.Env
	if cmd.Env == nil {
		cmd.Env = run.BaseEnv()
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errs := newTail(20)
	cmd.Stderr = errs
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%s: %w", h.cfg.Name, err)
	}
	greeting := make(chan string, 1)
	taken := make(chan bool, 1) // whether the greeting was accepted
	exit := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		first, keep := true, false
		for sc.Scan() {
			if first {
				first = false
				greeting <- sc.Text()
				keep = <-taken
				continue
			}
			if keep && h.cfg.OnLine != nil {
				h.cfg.OnLine(sc.Text())
			}
		}
		close(greeting)
		err := cmd.Wait()
		if err == nil {
			err = errors.New("ended")
		}
		if last := errs.last(); last != "" {
			err = fmt.Errorf("%w: %s", err, last)
		}
		exit <- err
	}()

	fail := func(why error) (<-chan error, error) {
		taken <- false
		in.Close()
		_ = cmd.Process.Kill()
		<-exit
		return nil, why
	}
	var line string
	select {
	case l, ok := <-greeting:
		if !ok {
			return nil, fmt.Errorf("%s ended before it greeted: %w", h.cfg.Name, <-exit)
		}
		line = l
	case <-time.After(h.cfg.StartTimeout):
		return fail(fmt.Errorf("%s did not greet within %s", h.cfg.Name, h.cfg.StartTimeout))
	case <-h.stop:
		return fail(errors.New("stopped"))
	}
	proto, v, ok := ParseHello(line)
	if !ok || proto != h.cfg.Protocol {
		return fail(fmt.Errorf("%w: %s said %q, want protocol %s", ErrGreeting, h.cfg.Name, line, h.cfg.Protocol))
	}
	if v < h.cfg.MinVersion || v > h.cfg.Version {
		return fail(fmt.Errorf("%w: %s speaks version %d, want %d to %d", ErrGreeting, h.cfg.Name, v, h.cfg.MinVersion, h.cfg.Version))
	}
	h.mu.Lock()
	h.cmd, h.in, h.version = cmd, in, v
	if h.stopping {
		in.Close()
	} else {
		h.state = Running
	}
	h.mu.Unlock()
	taken <- true
	return exit, nil
}

// watch waits for the helper to end and starts it again, until it is
// stopped or given up on.
func (h *Helper) watch(exit <-chan error) {
	defer close(h.done)
	var recent []time.Time
	attempt := 0
	for {
		why := (<-exit).Error()
		h.mu.Lock()
		if h.stopping {
			h.state = Stopped
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()
		for {
			now := time.Now()
			kept := recent[:0]
			for _, t := range recent {
				if now.Sub(t) < h.cfg.Window {
					kept = append(kept, t)
				}
			}
			recent = kept
			give := h.cfg.Restarts < 0 || len(recent) >= h.cfg.Restarts
			h.record(why, give)
			if give {
				h.mu.Lock()
				h.state = Failed
				h.mu.Unlock()
				if h.cfg.OnFail != nil {
					h.cfg.OnFail(why)
				}
				return
			}
			h.mu.Lock()
			h.state = Restarting
			h.mu.Unlock()
			pause := h.cfg.Backoff << len(recent)
			recent = append(recent, now)
			attempt++
			select {
			case <-h.stop:
				h.mu.Lock()
				h.state = Stopped
				h.mu.Unlock()
				return
			case <-time.After(pause):
			}
			next, err := h.launch()
			if err != nil {
				h.mu.Lock()
				stopping := h.stopping
				h.mu.Unlock()
				if stopping {
					h.mu.Lock()
					h.state = Stopped
					h.mu.Unlock()
					return
				}
				why = err.Error()
				continue
			}
			exit = next
			if h.cfg.OnRestart != nil {
				h.cfg.OnRestart(attempt, why)
			}
			break
		}
	}
}

func (h *Helper) record(why string, gaveUp bool) {
	if h.cfg.Record == nil {
		return
	}
	name := h.cfg.Name + " ended unexpectedly; starting it again"
	if gaveUp {
		name = h.cfg.Name + " ended unexpectedly too often; given up"
	}
	_ = h.cfg.Record.Record(action.Entry{Time: time.Now(), Name: name, Target: h.cfg.Path, Risk: action.Read.String(),
		Commands: []string{strings.Join(append([]string{h.cfg.Path}, h.cfg.Args...), " ")}, Agreed: true, Exit: -1, Error: why})
}

// tail keeps the last lines a helper wrote to its standard error, for
// saying why it ended.
type tail struct {
	mu    sync.Mutex
	max   int
	lines []string
	part  []byte
}

func newTail(max int) *tail { return &tail{max: max} }

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.part = append(t.part, p...)
	for {
		i := strings.IndexByte(string(t.part), '\n')
		if i < 0 {
			break
		}
		if l := strings.TrimSpace(string(t.part[:i])); l != "" {
			t.lines = append(t.lines, l)
			if len(t.lines) > t.max {
				t.lines = t.lines[1:]
			}
		}
		t.part = t.part[i+1:]
	}
	if len(t.part) > 4096 {
		t.part = t.part[len(t.part)-4096:]
	}
	return len(p), nil
}

func (t *tail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if l := strings.TrimSpace(string(t.part)); l != "" {
		return l
	}
	if len(t.lines) == 0 {
		return ""
	}
	return t.lines[len(t.lines)-1]
}
