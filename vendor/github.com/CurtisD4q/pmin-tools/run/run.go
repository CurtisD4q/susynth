// Package run is the Executor for action: it runs a pipeline of programs
// directly, never through a shell, joining each stage's output to the
// next one's input itself. It gives every program a small, predictable
// environment (English messages, a dumb terminal), keeps a bounded amount
// of output, stops the whole pipeline on timeout or cancel, and reports a
// pipeline's status the way "set -o pipefail" does.
package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/pmin-tools/action"
)

// DefaultMaxOutput is how much of each stream Local keeps when MaxOutput
// is 0: 4 MiB.
const DefaultMaxOutput = 4 << 20

// Local runs pipelines on this computer.
type Local struct {
	// MaxOutput is how many bytes of standard output (the last stage's)
	// and of standard error (all stages') are kept; the rest is read and
	// dropped, and Result.Truncated is set. 0 means DefaultMaxOutput.
	MaxOutput int
	// Env is the environment every program starts with, before a
	// command's own Env. Nil means BaseEnv().
	Env []string
	// Timeout stops a pipeline whose commands set none. 0 means no limit
	// beyond the context's.
	Timeout time.Duration
	// OnLine, optional, receives each line as it arrives: the last stage's
	// output, and every stage's errors (stderr true). It is called from
	// other goroutines.
	OnLine func(line string, stderr bool)
}

// BaseEnv is a small environment that makes programs predictable: the
// caller's PATH and HOME, English messages and plain C sorting
// (LC_ALL=C), and a terminal that asks for no colours or cursor control.
func BaseEnv() []string {
	env := []string{"LC_ALL=C", "LANG=C", "TERM=dumb", "NO_COLOR=1"}
	for _, k := range []string{"PATH", "HOME", "USER", "LOGNAME", "TMPDIR", "XDG_RUNTIME_DIR"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// Run runs p and waits for it. It implements action.Executor.
func (l Local) Run(ctx context.Context, p action.Pipeline) action.Result {
	start := time.Now()
	res := l.run(ctx, p)
	res.Duration = time.Since(start)
	return res
}

func (l Local) run(ctx context.Context, p action.Pipeline) action.Result {
	if err := p.Validate(); err != nil {
		return action.Result{Err: err}
	}
	limit := l.Timeout
	for _, c := range p {
		if c.Timeout > limit {
			limit = c.Timeout
		}
	}
	if limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	max := l.MaxOutput
	if max <= 0 {
		max = DefaultMaxOutput
	}
	base := l.Env
	if base == nil {
		base = BaseEnv()
	}

	stdout := &capped{max: max, onLine: l.lineFunc(false)}
	stderr := &capped{max: max, onLine: l.lineFunc(true)}
	cmds := make([]*exec.Cmd, len(p))
	for i, c := range p {
		path, err := exec.LookPath(c.Argv[0])
		if err != nil {
			return action.Result{Err: fmt.Errorf("%s is not installed (not found on PATH)", c.Argv[0])}
		}
		cmd := &exec.Cmd{Path: path, Args: c.Argv, Dir: c.Dir, Env: append(append([]string(nil), base...), c.Env...)}
		cmd.Stderr = stderr
		setGroup(cmd)
		cmds[i] = cmd
	}
	if p[0].Stdin != nil {
		cmds[0].Stdin = bytes.NewReader(p[0].Stdin)
	}
	var closeAfterStart []io.Closer
	for i := 0; i < len(cmds)-1; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			return action.Result{Err: err}
		}
		cmds[i].Stdout = w
		cmds[i+1].Stdin = r
		closeAfterStart = append(closeAfterStart, w, r)
	}
	cmds[len(cmds)-1].Stdout = stdout

	started := 0
	var startErr error
	for _, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			startErr = fmt.Errorf("could not start %s: %w", cmd.Args[0], err)
			break
		}
		started++
	}
	for _, c := range closeAfterStart {
		c.Close()
	}
	if startErr != nil {
		for _, cmd := range cmds[:started] {
			kill(cmd)
			_ = cmd.Wait()
		}
		return action.Result{Err: startErr}
	}

	errs := make([]error, len(cmds))
	var wg sync.WaitGroup
	for i, cmd := range cmds {
		wg.Add(1)
		go func(i int, cmd *exec.Cmd) {
			defer wg.Done()
			errs[i] = cmd.Wait()
		}(i, cmd)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	var stopped error
	select {
	case <-done:
	case <-ctx.Done():
		for _, cmd := range cmds {
			kill(cmd)
		}
		<-done
		stopped = ctx.Err()
		if errors.Is(stopped, context.DeadlineExceeded) && limit > 0 {
			stopped = fmt.Errorf("stopped after %s: it took too long", limit)
		}
	}
	stdout.flush()
	stderr.flush()

	res := action.Result{Stdout: stdout.bytes(), Stderr: stderr.bytes(),
		Truncated: stdout.truncated || stderr.truncated, Err: stopped}
	for i := len(errs) - 1; i >= 0; i-- {
		code := exitCode(errs[i])
		if p[i].Succeeded(code) {
			continue
		}
		// A stage before the last that stopped because the next one
		// closed its input (head, grep -m) did nothing wrong.
		if code != 0 && i < len(errs)-1 && brokenPipe(errs[i]) {
			continue
		}
		if code != 0 {
			res.Exit = code
			break
		}
	}
	return res
}

func (l Local) lineFunc(stderr bool) func(string) {
	if l.OnLine == nil {
		return nil
	}
	return func(s string) { l.OnLine(s, stderr) }
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if c := ee.ExitCode(); c >= 0 {
			return c
		}
		return 128 + signalOf(ee)
	}
	return -1
}

// capped keeps the first max bytes written to it and passes whole lines
// to onLine as they complete.
type capped struct {
	mu        sync.Mutex
	max       int
	buf       bytes.Buffer
	truncated bool
	onLine    func(string)
	partial   []byte
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := c.max - c.buf.Len(); room > 0 {
		if len(p) > room {
			c.buf.Write(p[:room])
			c.truncated = true
		} else {
			c.buf.Write(p)
		}
	} else if len(p) > 0 {
		c.truncated = true
	}
	if c.onLine != nil {
		c.partial = append(c.partial, p...)
		for {
			i := bytes.IndexByte(c.partial, '\n')
			if i < 0 {
				break
			}
			c.onLine(strings.TrimRight(string(c.partial[:i]), "\r"))
			c.partial = c.partial[i+1:]
		}
		if len(c.partial) > 64<<10 { // a very long line: pass it on in pieces
			c.onLine(string(c.partial))
			c.partial = nil
		}
	}
	return len(p), nil
}

func (c *capped) flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.onLine != nil && len(c.partial) > 0 {
		c.onLine(string(c.partial))
		c.partial = nil
	}
}

func (c *capped) bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.buf.Bytes()...)
}

// WithMaxOutput returns a copy of l that keeps n bytes of each stream.
// Previews use it to read only as much as they show.
func (l Local) WithMaxOutput(n int) action.Executor {
	l.MaxOutput = n
	return l
}
