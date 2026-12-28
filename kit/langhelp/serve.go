package langhelp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// Language is an open copy of a language in the helper. Its methods are called
// one at a time.
type Language interface {
	// Ask answers a question of kit/modwire with its bytes. It is to give up
	// when ctx is done. An error is a copy that is not asked again.
	Ask(ctx context.Context, question []byte) ([]byte, error)
	// Close lets it go.
	Close()
}

// Open opens a copy that has been asked nothing. It is to give up when ctx is
// done. cache is a folder to keep what is made of the language's files in, or "".
// It may be called several times at once.
type Open func(ctx context.Context, cache string) (Language, error)

// Serve answers susynth from in on out with the language open opens, until in
// ends. It is the whole of a helper's main when it is started with Arg. The
// program is to end once it returns: a copy that does not give up is not waited
// for.
func Serve(open Open, in io.Reader, out io.Writer) error {
	var mu sync.Mutex
	say := func(fields ...string) {
		line := strings.Join(fields, "\t") + "\n"
		mu.Lock()
		defer mu.Unlock()
		io.WriteString(out, line)
	}
	say(hello())
	all, end := context.WithCancel(context.Background())
	defer end()
	copies := map[string]*served{}
	defer func() {
		for _, c := range copies {
			close(c.asks)
		}
	}()
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), mostLine)
	for sc.Scan() {
		f := strings.SplitN(sc.Text(), "\t", 5)
		switch {
		case f[0] == "open" && len(f) == 4:
			most, ok := limit(f[2])
			if _, isID := number(f[1]); !ok || !isID || copies[f[1]] != nil {
				return errors.New("a line that opens nothing")
			}
			ctx, stop := context.WithCancel(all)
			c := &served{id: f[1], asks: make(chan asked, 1), stop: stop, say: say}
			copies[f[1]] = c
			go c.run(ctx, open, most, f[3])
		case f[0] == "ask" && len(f) == 5:
			c, most, ok := copies[f[1]], time.Duration(0), false
			if most, ok = limit(f[3]); !ok || c == nil {
				return errors.New("a line that asks nothing")
			}
			select {
			case c.asks <- asked{n: f[2], most: most, question: f[4]}:
			default: // this end goes on reading, whatever the other does
				return errors.New("a copy is asked again before it has answered")
			}
		case f[0] == "close" && len(f) == 2:
			if c := copies[f[1]]; c != nil {
				c.stop()
				close(c.asks)
				delete(copies, f[1])
			}
		default:
			return errors.New("a line that is none of " + Protocol + "'s")
		}
	}
	return sc.Err()
}

// asked is a question a copy has been put.
type asked struct {
	n        string
	most     time.Duration
	question string
}

// served is a copy in the helper.
type served struct {
	id   string
	asks chan asked
	stop context.CancelFunc
	say  func(fields ...string)
}

// run opens the copy and has it answer, until it is closed.
func (c *served) run(ctx context.Context, open Open, most time.Duration, cache string) {
	defer c.stop()
	in, done := context.WithTimeout(ctx, most)
	l, err := open(in, cache)
	late := in.Err() != nil
	done()
	stopped := func(n string, most time.Duration, late bool, err error) {
		if late {
			err = fmt.Errorf("no answer in %v", most)
		}
		c.say("stopped", c.id, n, words(err.Error()))
	}
	if err == nil {
		c.say("opened", c.id)
	} else {
		stopped("0", most, late, err)
	}
	for q := range c.asks {
		if l == nil {
			c.say("stopped", c.id, q.n, "it has stopped")
			continue
		}
		in, done := context.WithTimeout(ctx, q.most)
		answer, err := l.Ask(in, []byte(q.question))
		late := in.Err() != nil
		done()
		if err == nil {
			err = sound(answer)
			late = false
		}
		if err != nil {
			l.Close()
			l = nil
			stopped(q.n, q.most, late, err)
			continue
		}
		c.say("answer", c.id, q.n, string(answer))
	}
	if l != nil {
		l.Close()
	}
}

// sound is what is wrong with an answer, before it may be sent on: what a
// language answers may be the set's own words, and a line is the helper's.
func sound(answer []byte) error {
	switch {
	case len(answer) > MostAnswer:
		return errors.New("its answer is too large")
	case len(answer) == 0:
		return errors.New("it gave no answer")
	case !oneLine(answer):
		return errors.New("its answer is not one line")
	}
	return nil
}
