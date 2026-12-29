package langhelp

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Line is susynth's end: a helper that is running, from when it has greeted to
// when it is ended. A helper that is gone does not come back on its Line.
//
// Lines are written by a goroutine that does nothing else and holds no lock,
// and every wait here ends when the helper does. So Stop returns at once, though
// a helper that reads nothing may have had the pipe full for as long as it likes.
type Line struct {
	out  chan string   // what is to be written next
	gone chan struct{} // closed when it is ended
	end  func()        // ends the helper

	mu     sync.Mutex // never held over a write or a wait
	why    error      // what ended it
	last   uint32     // the number last given to a copy
	copies map[uint32]*Copy
	left   map[uint32]*time.Timer // those closed as the helper was at their question: when it is to have ended with it
}

// Stopped is a copy of the language that is no more, though its helper goes on:
// another can be opened.
type Stopped struct{ Why string }

func (s *Stopped) Error() string { return s.Why }

// ErrGone is in every error of a helper that has ended, or was ended.
var ErrGone = errors.New("the helper is gone")

// errNumbers ends a helper that has been given every number below 1<<32: none is used twice.
var errNumbers = errors.New("it has had all the numbers there are")

// ErrClosed is the answer of a copy that has been closed.
var ErrClosed = errors.New("it has been closed")

// Talk talks with a helper that has just been started, once it has greeted,
// which may take it so long (most). in is its input and out its output; kill
// ends the program, at once and whatever it is doing, and is called once.
func Talk(in io.WriteCloser, out io.Reader, kill func(), most time.Duration) (*Line, error) {
	l := &Line{out: make(chan string), gone: make(chan struct{}), copies: map[uint32]*Copy{}, left: map[uint32]*time.Timer{}}
	l.end = func() {
		kill()
		in.Close()
	}
	greeted := make(chan struct{})
	go l.write(in)
	go l.read(out, greeted)
	t := time.NewTimer(most)
	defer t.Stop()
	select {
	case <-greeted:
		return l, nil
	case <-l.gone:
	case <-t.C:
		l.ended(fmt.Errorf("it did not greet in %v", most))
	}
	return nil, l.Err()
}

// ended ends the helper, for a reason. The first reason is kept.
func (l *Line) ended(why error) {
	l.mu.Lock()
	first := l.why == nil
	if first {
		l.why = fmt.Errorf("%w: %w", ErrGone, why)
	}
	l.mu.Unlock()
	if first {
		close(l.gone)
		go l.end() // which may wait for the system
	}
}

// Stop ends the helper. It does not wait: Gone says when no more is heard of it.
func (l *Line) Stop() { l.ended(errors.New("it was stopped")) }

// Gone is closed when the helper has ended, or was ended.
func (l *Line) Gone() <-chan struct{} { return l.gone }

// Err is why the helper is gone; nil while it is not.
func (l *Line) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.why
}

func (l *Line) write(in io.Writer) {
	for {
		select {
		case <-l.gone:
			return
		case line := <-l.out:
			if _, err := io.WriteString(in, line); err != nil {
				l.ended(errors.New("it takes no more questions"))
				return
			}
		}
	}
}

func (l *Line) read(out io.Reader, greeted chan struct{}) {
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), mostLine)
	if !sc.Scan() {
		l.ended(cmp.Or(sc.Err(), errors.New("it ended")))
		return
	}
	if sc.Text() != hello() {
		l.ended(fmt.Errorf("it greets with %q, and not with %q", Words(sc.Text()), hello()))
		return
	}
	close(greeted)
	for sc.Scan() {
		if err := l.heard(sc.Text()); err != nil {
			l.ended(err)
			return
		}
	}
	if sc.Err() != nil {
		l.ended(errors.New("it wrote a line that is too long"))
		return
	}
	l.ended(errors.New("it ended"))
}

// heard gives what the helper says to the copy it is of. An error is a line that
// is none of the protocol's, or of what was not asked.
func (l *Line) heard(line string) error {
	f := strings.SplitN(line, "\t", 4)
	var r reply
	n, ok := uint32(0), true
	switch {
	case f[0] == "opened" && len(f) == 2:
	case f[0] == "answer" && len(f) == 4:
		n, ok = number(f[2])
		r.answer = []byte(f[3])
	case f[0] == "stopped" && len(f) == 4:
		n, ok = number(f[2])
		r.stopped = &Stopped{Words(f[3])}
	default:
		return errors.New("it wrote a line that is none of " + Protocol + "'s")
	}
	id, isID := number(f[1])
	if !ok || !isID {
		return errors.New("it wrote a line that is of nothing")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.copies[id]
	if c == nil && id > 0 && id <= l.last {
		if t := l.left[id]; t != nil {
			t.Stop()
			delete(l.left, id)
		}
		return nil // it was closed before it answered
	}
	if c == nil || !c.waits || c.n != n || n == 0 && f[0] == "answer" {
		return errors.New("it answered what it was not asked")
	}
	c.waits = false
	c.reply <- r // there is room: it had one question
	return nil
}

// reply is what a question got.
type reply struct {
	answer  []byte
	stopped *Stopped
}

// Copy is a copy of the language in the helper. Its methods may be called from
// anywhere, and a question waits for the one before it.
type Copy struct {
	l      *Line
	id     uint32
	turn   chan struct{} // taken by who asks
	reply  chan reply
	closed chan struct{}
	once   sync.Once

	// l.mu's
	n     uint32    // the question last asked
	waits bool      // for its answer
	due   time.Time // when that has to be there; zero until the helper has the question
	dead  *Stopped
}

// Open opens a copy of the language, which may take it so long (most). cache is
// a folder for what is made of its files, or "". An error that is no ErrGone is a
// language that does not open.
func (l *Line) Open(cache string, most time.Duration) (*Copy, error) {
	if !oneLine(cache) {
		cache = "" // a folder that cannot be said: it is done without
	}
	c := &Copy{l: l, turn: make(chan struct{}, 1), reply: make(chan reply, 1), closed: make(chan struct{}), waits: true}
	l.mu.Lock()
	if l.last == math.MaxUint32 { // the next helper counts from 1 again
		l.mu.Unlock()
		l.ended(errNumbers)
		return nil, ErrGone
	}
	l.last++
	c.id = l.last
	l.copies[c.id] = c
	l.mu.Unlock()
	if _, err := c.ask([]string{"open", c.name(), ms(most), cache}, most); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Copy) name() string { return strconv.FormatUint(uint64(c.id), 10) }

// Ask puts a question of kit/modwire to the copy and gives its answer, which it
// may take so long over (most). An error is a *Stopped: the copy is no more; or it
// has ErrGone in it: the helper is not; or the question cannot be asked.
func (c *Copy) Ask(question []byte, most time.Duration) ([]byte, error) {
	if len(question) > MostAnswer || !oneLine(question) {
		return nil, errors.New("a question that is not one line, or is too long")
	}
	select {
	case c.turn <- struct{}{}:
		defer func() { <-c.turn }()
	case <-c.closed:
		return nil, ErrClosed
	case <-c.l.gone:
		return nil, c.l.Err()
	}
	c.l.mu.Lock()
	if c.dead != nil {
		defer c.l.mu.Unlock()
		return nil, c.dead
	}
	c.n++
	c.waits, c.due = true, time.Time{}
	n := c.n
	c.l.mu.Unlock()
	return c.ask([]string{"ask", c.name(), strconv.FormatUint(uint64(n), 10), ms(most), string(question)}, most)
}

// ask writes a line and waits for what it gets. A helper that has not answered
// Grace after it was to have is ended.
func (c *Copy) ask(fields []string, most time.Duration) ([]byte, error) {
	t, due := time.NewTimer(most+Grace), time.Now().Add(most+Grace)
	defer t.Stop()
	out, line := c.l.out, strings.Join(fields, "\t")+"\n"
	for {
		select {
		case out <- line:
			out = nil // it is being written
			c.l.mu.Lock()
			c.due = due
			c.l.mu.Unlock()
		case r := <-c.reply:
			if r.stopped != nil {
				c.l.mu.Lock()
				c.dead = r.stopped
				c.l.mu.Unlock()
				return nil, r.stopped
			}
			return r.answer, nil
		case <-c.closed:
			return nil, ErrClosed
		case <-c.l.gone:
			return nil, c.l.Err()
		case <-t.C:
			c.l.ended(fmt.Errorf("it did not answer in %v", most+Grace))
			return nil, c.l.Err()
		}
	}
}

// Close lets the copy go, whatever it is doing. It does not wait.
func (c *Copy) Close() {
	c.once.Do(func() {
		close(c.closed)
		c.l.mu.Lock()
		delete(c.l.copies, c.id)
		if c.waits && !c.due.IsZero() {
			// nobody waits for the answer any more, but a helper that never
			// gives it has stopped, and is ended for those who ask after
			l := c.l
			l.left[c.id] = time.AfterFunc(time.Until(c.due), func() { l.ended(errors.New("it did not answer in time")) })
		}
		c.l.mu.Unlock()
		go func() {
			// after a question that is being asked, and none is asked after:
			// the turn is not given back
			select {
			case c.turn <- struct{}{}:
			case <-c.l.gone:
				return
			}
			select {
			case c.l.out <- "close\t" + c.name() + "\n":
			case <-c.l.gone:
			}
		}()
	})
}
