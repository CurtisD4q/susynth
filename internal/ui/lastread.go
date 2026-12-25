package ui

import (
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// A language in a module takes some hundredths of a second to read a long
// set, and the set is another after every key. So what is only looked at
// while a key is typed (the bar beside the part the cursor is in, the
// tracks) is drawn from the set as it was last read, and the reading goes
// on beside it: the key is on the screen at once, and the bar follows.

// readAhead reads the set beside the thread that draws, one text at a time.
type readAhead struct {
	mu   sync.Mutex
	text string         // the text read last
	in   string         // the language it was read in
	set  *songmodel.Set // what it is (nil: nothing is read yet)
	busy chan struct{}  // closed when the reading under way is done; nil: none is
	news bool           // a reading has come that is not drawn yet

	waited string // the text a drawing has waited for: it is not waited for twice
}

// readWait is how long a drawing waits for the set to be read. A short set
// is read in that, and is never drawn as it was.
const readWait = 5 * time.Millisecond

// lastRead is song for what is drawn as the person types: the set as it is, or
// as it was a few keys ago when reading it takes longer than readWait. Its
// lines may be other than the editor's. What changes the set, or is asked
// for by a key, asks song.
func (a *App) lastRead() *songmodel.Set {
	if a.readWait == 0 {
		return a.song()
	}
	return a.ahead.read(a.language(), a.ed.Text(), a.readWait)
}

func (r *readAhead) read(l lang.Reader, text string, wait time.Duration) *songmodel.Set {
	in := l.Describe().Name
	r.mu.Lock()
	if r.set != nil && r.text == text && r.in == in {
		defer r.mu.Unlock()
		r.news = false
		return r.set
	}
	if r.set == nil || r.in != in { // nothing to show meanwhile
		r.mu.Unlock()
		set := songmodel.For(l, text)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.text, r.in, r.set = text, in, set
		return set
	}
	if r.busy == nil {
		done := make(chan struct{})
		r.busy = done
		go func() {
			set := songmodel.For(l, text)
			r.mu.Lock()
			r.text, r.in, r.set, r.busy, r.news = text, in, set, nil, true
			r.mu.Unlock()
			close(done)
		}()
	}
	busy := r.busy
	if r.waited != text {
		r.waited = text
		r.mu.Unlock()
		select {
		case <-busy:
		case <-time.After(wait):
		}
		r.mu.Lock()
	}
	defer r.mu.Unlock()
	if r.text == text {
		r.news = false
	}
	return r.set
}

// landed reports whether a reading has come that the screen is to be drawn
// again for: until what is drawn is the set as it stands.
func (r *readAhead) landed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.news
}
