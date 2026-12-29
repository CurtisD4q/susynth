package engine

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// A recording of the master is written by a thread of its own. The render, which is what is heard, only
// puts its sound in a store of a fixed size, and never waits for the disk, nor for a lock that is held
// while the disk is written to. Where the disk is slower than the sound for so long that the store is
// full, the recording is silent for what found no room, and in time after it.

// storeSeconds is how much sound the store holds, about 11 MB (a variable so that a test can make it small).
var storeSeconds = 30

const (
	pieceSeconds = 5  // the most that is written at once
	mostGaps     = 16 // that wait to be written
	// MostEnding is how many recordings may be on their way to a slow disk, beside the one that is made.
	MostEnding = 3
)

// errDiskBehind is that no more recordings can wait for the disk.
var errDiskBehind = errors.New("the disk is still busy with the recordings before this one")

// tape is a recording that is being made, or has its end written. put is the render's, run its writer's, and all else
// anybody's.
type tape struct {
	w     *WavWriter // the writer's, until done is closed
	store []float32  // stereo; frame n is at n modulo its length
	room  int64      // in frames

	in, out atomic.Int64 // the frames put in the store so far, and written from it
	// gaps go to the writer as the sound does. One is known to it before the sound that comes after it.
	gaps           [mostGaps]Gap
	gapsIn, gapOut atomic.Int64
	lost           int64 // frames that have found no room, of the gap that goes on. The render's; the writer's once stop is closed

	wake chan struct{} // there is something to write
	stop chan struct{} // no more comes
	done chan struct{} // the file is closed

	taken atomic.Int64 // frames recorded, the silent ones too
	moved atomic.Int64 // counts what the disk has done
	bad   atomic.Bool  // it ended by itself: err says why. Set after the file is closed

	err error // once done is closed

	mu    sync.Mutex // never the render's
	quiet []Gap      // gaps that are in the file, and nobody has been told of
}

// Gap is a stretch that a recording is silent for, as the disk was too slow: where it begins in the file,
// and how long it is, in frames.
type Gap struct{ At, Frames int64 }

// Place and Long are the gap in time.
func (g Gap) Place() time.Duration { return lasts(g.At) }
func (g Gap) Long() time.Duration  { return lasts(g.Frames) }

// lasts is how long so many frames are, however many.
func lasts(frames int64) time.Duration {
	return time.Duration(frames/SampleRate)*time.Second + time.Duration(frames%SampleRate)*time.Second/SampleRate
}

func newTape(w *WavWriter) *tape {
	r := &tape{w: w, room: int64(storeSeconds) * SampleRate, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	r.store = make([]float32, 2*r.room)
	for i := 0; i < len(r.store); i += 1024 { // the system gives the memory now, and not as the sound is made
		r.store[i] = 0
	}
	go r.run()
	return r
}

// put takes a block of the sound. It is the render's: it waits for nothing and asks for no memory.
func (r *tape) put(s []float32) {
	if r.bad.Load() {
		return
	}
	n := int64(len(s) / 2)
	r.taken.Add(n)
	in := r.in.Load()
	free := r.room - (in - r.out.Load())
	if r.lost > 0 && free >= max(r.room/2, n) && r.gapsIn.Load()-r.gapOut.Load() < mostGaps {
		// the disk has caught up by half: the gap ends here
		at := r.gapsIn.Load()
		r.gaps[at%mostGaps] = Gap{At: in, Frames: r.lost}
		r.gapsIn.Store(at + 1)
		r.lost = 0
	}
	if r.lost > 0 || free < n {
		r.lost += n
		return
	}
	at := 2 * (in % r.room)
	k := copy(r.store[at:], s)
	copy(r.store, s[k:])
	r.in.Store(in + n)
	select {
	case r.wake <- struct{}{}:
	default: // it is awake
	}
}

// end says that no more comes. The render is not in put, and does not come to it again (Engine.mu).
func (r *tape) end() { close(r.stop) }

// run writes what is in the store until no more comes and all of it is written, or it cannot be.
func (r *tape) run() {
	defer close(r.done)
	err := r.write()
	if cerr := r.w.Close(); err == nil {
		err = cerr
	}
	r.err = err
	r.moved.Add(1)
	select {
	case <-r.stop:
	default:
		r.bad.Store(true)
	}
}

func (r *tape) write() error {
	for {
		ended := false
		select {
		case <-r.wake:
		case <-r.stop:
			ended = true
		}
		if err := r.empty(); err != nil {
			return err
		}
		if ended {
			return r.silent(Gap{At: r.in.Load(), Frames: r.lost})
		}
	}
}

// empty writes all that there is in the store, each gap in its place.
func (r *tape) empty() error {
	for {
		out, to := r.out.Load(), r.in.Load()
		if n := r.gapOut.Load(); n < r.gapsIn.Load() { // looked at after in: what comes after a gap is not written before it
			g := r.gaps[n%mostGaps]
			if out == g.At {
				if err := r.silent(g); err != nil {
					return err
				}
				r.gapOut.Store(n + 1)
				continue
			}
			to = min(to, g.At)
		}
		if out == to {
			return nil
		}
		at := out % r.room
		n := min(to-out, r.room-at, pieceSeconds*SampleRate)
		if err := r.w.Write(r.store[2*at : 2*(at+n)]); err != nil {
			return err
		}
		r.moved.Add(1)
		r.out.Store(out + n)
	}
}

// silent writes a gap, which may be of no length, as silence.
func (r *tape) silent(g Gap) error {
	if g.Frames == 0 {
		return nil
	}
	g.At = r.w.Frames()
	none := make([]float32, 2*SampleRate)
	for left := g.Frames; left > 0; {
		n := min(left, SampleRate)
		if err := r.w.Write(none[:2*n]); err != nil {
			return err
		}
		r.moved.Add(1)
		left -= n
	}
	r.mu.Lock()
	r.quiet = append(r.quiet, g)
	r.mu.Unlock()
	return nil
}

// takeGaps are the gaps that nobody has been told of.
func (r *tape) takeGaps() []Gap {
	r.mu.Lock()
	defer r.mu.Unlock()
	g := r.quiet
	r.quiet = nil
	return g
}

// Ending is a recording that has been stopped, whose last sound may be on its way to the disk yet.
type Ending struct{ r *tape }

// Done is closed once the file is whole, or cannot be.
func (d *Ending) Done() <-chan struct{} { return d.r.done }

// Within waits for that, for so long at the most, and says whether it is so.
func (d *Ending) Within(long time.Duration) bool {
	select {
	case <-d.r.done:
		return true
	default:
	}
	t := time.NewTimer(long)
	defer t.Stop()
	select {
	case <-d.r.done:
		return true
	case <-t.C:
		return false
	}
}

// Wait waits for it as long as the disk does anything: it gives up, and says so, where the disk has done nothing
// for so long.
func (d *Ending) Wait(nothing time.Duration) bool {
	for was := int64(-1); ; {
		now := d.r.moved.Load()
		if now == was {
			return false
		}
		if was = now; d.Within(nothing) {
			return true
		}
	}
}

// Left is how much of it is not on the disk yet.
func (d *Ending) Left() time.Duration {
	return lasts(max(0, d.r.in.Load()-d.r.out.Load()))
}

// Result is how long the recording is, once it is done: with an error, how much of it was kept.
func (d *Ending) Result() (time.Duration, error) {
	<-d.r.done
	return lasts(d.r.w.Frames()), d.r.err
}

// Gaps are the stretches it is silent for that nobody has been told of yet.
func (d *Ending) Gaps() []Gap { return d.r.takeGaps() }

// StartRecording begins streaming the master output to path. One that is being made ends there.
func (e *Engine) StartRecording(path string) error {
	if e.ending() >= MostEnding {
		return errDiskBehind
	}
	w, err := NewWavWriter(path, SampleRate)
	if err != nil {
		return err
	}
	r := newTape(w)
	e.EndRecording()
	e.mu.Lock()
	e.rec = r
	e.mu.Unlock()
	return nil
}

// ending is how many recordings are not on the disk yet that have been stopped.
func (e *Engine) ending() int {
	e.endsMu.Lock()
	defer e.endsMu.Unlock()
	n := 0
	for _, d := range e.ends {
		if !d.Within(0) {
			e.ends[n] = d
			n++
		}
	}
	clear(e.ends[n:])
	e.ends = e.ends[:n]
	return n
}

// Endings are the recordings that have been stopped and are not on the disk yet.
func (e *Engine) Endings() []*Ending {
	e.ending()
	e.endsMu.Lock()
	defer e.endsMu.Unlock()
	return append([]*Ending(nil), e.ends...)
}

// RecordingFailed is why a recording stopped by itself (the disk filled,
// the file went), once: nil when none has since it was last asked.
//
// It is asked before each drawing, and does not wait for the render: while
// that has the lock, there is nothing to say yet.
func (e *Engine) RecordingFailed() error {
	if !e.mu.TryLock() {
		return nil
	}
	defer e.mu.Unlock()
	if e.rec == nil || !e.rec.bad.Load() {
		return nil
	}
	r := e.rec
	e.rec = nil
	return r.failure()
}

// failure is why it ended by itself. It has closed its file by then, and ends at once.
func (r *tape) failure() error {
	<-r.done
	return r.err
}

// RecordingGaps are the stretches that the recording being made is silent for, each told once.
func (e *Engine) RecordingGaps() []Gap {
	if !e.mu.TryLock() {
		return nil
	}
	r := e.rec
	e.mu.Unlock()
	if r == nil {
		return nil
	}
	return r.takeGaps()
}

// EndRecording stops the recording, and does not wait for what of it is not on the disk yet: nil
// where there is none.
func (e *Engine) EndRecording() *Ending {
	e.mu.Lock()
	r := e.rec
	e.rec = nil
	e.mu.Unlock()
	if r == nil {
		return nil
	}
	r.end()
	d := &Ending{r}
	e.endsMu.Lock()
	e.ends = append(e.ends, d)
	e.endsMu.Unlock()
	return d
}

// StopRecording is EndRecording, and waits until the file is whole, however long that takes. It returns
// the recorded duration: with an error, how much of it was kept.
func (e *Engine) StopRecording() (time.Duration, error) {
	d := e.EndRecording()
	if d == nil {
		return 0, nil
	}
	return d.Result()
}

// recording is whether one is being made, and for how long. e.mu is held.
func (e *Engine) recording() (is bool, long time.Duration) {
	if e.rec == nil || e.rec.bad.Load() {
		return false, 0
	}
	return true, lasts(e.rec.taken.Load())
}
