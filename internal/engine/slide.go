package engine

import (
	"math"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// bend is a note sliding on a plug-in: it began by semitones off its pitch
// at sample at, and is on it frames later.
type bend struct {
	name   string
	key    int
	by     float64
	at     int64
	frames float64
}

// bendEvery is how many frames there are between one bend of a slide and
// the next.
const bendEvery = 64

// slide has a note that begins at frame off of this block slide to its
// pitch, by semitones away, in seconds. e.mu is held.
func (e *Engine) slide(name string, key int, by, seconds float64, off int) {
	if _, ok := e.plugins.(plugin.Bender); !ok || name == "" {
		return
	}
	kept := e.bends[:0]
	for _, b := range e.bends {
		if b.name != name || b.key != key {
			kept = append(kept, b)
		}
	}
	e.bends = append(kept, bend{name, key, by, e.samples + int64(off), max(1, seconds*SampleRate)})
}

// runBends gives the plug-ins the bends of the next n frames. e.mu is held.
func (e *Engine) runBends(n int) {
	if len(e.bends) == 0 {
		return
	}
	to, ok := e.plugins.(plugin.Bender)
	if !ok { // the host was taken away while a note was sliding
		e.bends = nil
		return
	}
	kept := e.bends[:0]
	for _, b := range e.bends {
		done := false
		for f := int64(0); f < int64(n) && !done; {
			at := e.samples + f
			if at < b.at {
				f = b.at - e.samples
				continue
			}
			x := float64(at-b.at) / b.frames
			by := 0.0
			if x < 1 {
				// even in frequency, as Glicol's slides are
				from := math.Pow(2, b.by/12)
				by = 12 * math.Log2(from+(1-from)*x)
			} else {
				done = true
			}
			to.Bend(b.name, b.key, by, int(f))
			f += bendEvery
		}
		if !done {
			kept = append(kept, b)
		}
	}
	e.bends = kept
}
