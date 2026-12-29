package audio

import (
	"sync"
	"time"
)

// Heard is an output that can say how much of what it was given has left
// the speakers: the sound server reports where it has got to, so the
// playhead follows the sound itself rather than a guess at the output's
// delay (which some players, waiting to fill a buffer before they start,
// miss by a second or more).
type Heard interface {
	// Heard is how many of the frames written have been heard, as of the
	// moment at. ok is false until the server has said.
	Heard() (frames int64, at time.Time, ok bool)
}

// Pulling is an output the sound device pulls from as it plays, so it
// knows how much the device has taken and when: the device's own clock,
// which the engine keeps time by in place of the computer's.
type Pulling interface {
	// Pulled is how many frames the device has taken (short of them
	// silence, made up because none had been written), as of the moment
	// at, when it last took some. later is how much later what is written
	// comes for that silence: 0 for an output that leaves sound out to
	// catch up. ok is false until the device has taken any.
	Pulled() (frames, short, later int64, at time.Time, ok bool)
}

// playTrack maps the stream the server plays back to the frames the
// engine wrote: silence put in where the engine had not kept up shifts
// it one way, frames dropped to catch up shift it the other.
type playTrack struct {
	mu     sync.Mutex
	stream int64      // frames handed to the server
	short  int64      // of them, silence the engine did not write, and what the server went without
	later  int64      // the silence alone: it is in the stream, before what was written after it
	gaveAt time.Time  // when the last were handed over
	base   int64      // engine frame minus stream frame, before the shifts
	shifts []playEdit // still ahead of what has been heard

	heard   int64 // the last report, in engine frames
	heardAt time.Time
	known   bool
}

// playEdit is silence (n frames played that the engine never wrote) or a
// drop (n frames the engine wrote that were never played), at a stream
// frame.
type playEdit struct {
	at      int64
	n       int64
	silence bool
}

// gave records n frames handed to the server, of which the last pad are
// silence the engine did not write.
func (t *playTrack) gave(n, pad int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if pad > 0 {
		t.shifts = append(t.shifts, playEdit{at: t.stream + int64(n-pad), n: int64(pad), silence: true})
		t.short += int64(pad)
		t.later += int64(pad)
	}
	t.stream += int64(n)
	t.gaveAt = time.Now()
}

// ranDry records frames the server went without, though it had been
// given all it asked for: it ran out between its asking and our answer.
func (t *playTrack) ranDry(frames int64) {
	t.mu.Lock()
	t.short += frames
	t.mu.Unlock()
}

func (t *playTrack) Pulled() (frames, short, later int64, at time.Time, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stream, t.short, t.later, t.gaveAt, !t.gaveAt.IsZero()
}

// dropped records n frames the engine wrote that will not be played: they
// would have gone out next.
func (t *playTrack) dropped(n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.shifts = append(t.shifts, playEdit{at: t.stream, n: int64(n)})
}

// engineFrame is the engine's frame for a frame of the stream, and folds
// edits that are behind it into base: what has been heard will not be
// asked about again.
func (t *playTrack) engineFrame(s int64) int64 {
	off := t.base
	for i, e := range t.shifts {
		if s < e.at {
			t.shifts, t.base = t.shifts[i:], off
			return s + off
		}
		if e.silence {
			if s < e.at+e.n {
				t.shifts, t.base = t.shifts[i:], off
				return e.at + off // in the silence: no further on
			}
			off -= e.n
		} else {
			off += e.n
		}
	}
	t.shifts, t.base = t.shifts[:0], off
	return s + off
}

// report takes the server's word that stream frame s was leaving the
// speakers at moment at.
func (t *playTrack) report(s int64, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s < 0 {
		return // still filling the server's delay: nothing heard yet
	}
	t.heard, t.heardAt, t.known = t.engineFrame(s), at, true
}

func (t *playTrack) Heard() (int64, time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.heard, t.heardAt, t.known
}
