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
// on beside it: the key is on the screen at once, and the bar follows. The
// editor draws some times a second with nothing typed (idleEvery), and that
// is soon enough for it: a drawing asked for as a reading comes would hold
// up a key that comes with it.

// readAhead reads the set beside the thread that draws, one text at a time.
type readAhead struct {
	mu   sync.Mutex
	text string         // the text read last
	in   string         // the language it was read in
	set  *songmodel.Set // what it is (nil: nothing is read yet)
	took time.Duration  // how long that took
	busy chan struct{}  // closed when the reading under way is done; nil: none is

	want   string    // the text asked for last
	wantAt time.Time // since when
	waited string    // the text a drawing has waited for: it is not waited for twice
}

// readWait is how long a drawing waits for the set to be read. A short set
// is read in that, and is never drawn as it was.
const readWait = 5 * time.Millisecond

// A set that takes longer to read is not waited for, and is read when the
// keys pause: once they have for as long as the reading takes, or
// pauseMost, and after typeMost of typing without a pause. A reading takes
// a processor to itself, and with a set playing on another there was none
// left to draw the keys.
const (
	pauseMost = 150 * time.Millisecond
	typeMost  = time.Second
)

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
		return r.set
	}
	if r.set == nil || r.in != in { // nothing to show meanwhile
		r.mu.Unlock()
		began := time.Now()
		set := songmodel.For(l, text)
		took := time.Since(began)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.text, r.in, r.set, r.took = text, in, set, took
		return set
	}
	if r.want != text {
		r.want, r.wantAt = text, time.Now()
	}
	long := r.took > wait
	if r.busy == nil {
		done := make(chan struct{})
		r.busy = done
		go func() {
			defer close(done)
			if long {
				text = r.pause()
			}
			began := time.Now()
			set := songmodel.For(l, text)
			took := time.Since(began)
			r.mu.Lock()
			r.text, r.in, r.set, r.took, r.busy = text, in, set, took, nil
			r.mu.Unlock()
		}()
	}
	busy := r.busy
	if !long && r.waited != text {
		r.waited = text
		r.mu.Unlock()
		select {
		case <-busy:
		case <-time.After(wait):
		}
		r.mu.Lock()
	}
	defer r.mu.Unlock()
	return r.set
}

// pause waits until the keys do, and gives the text there is then.
func (r *readAhead) pause() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	rest := min(r.took, pauseMost)
	for by := time.Now().Add(typeMost); ; {
		left := min(time.Until(r.wantAt.Add(rest)), time.Until(by))
		if left <= 0 {
			return r.want
		}
		r.mu.Unlock()
		time.Sleep(left)
		r.mu.Lock()
	}
}
