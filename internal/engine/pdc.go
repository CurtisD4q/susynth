package engine

// Delay compensation. An effect that looks ahead (a limiter) or filters
// without smearing phase (a linear-phase equaliser) gives its sound out
// late, by a number of frames it reports. Left alone, a loop playing
// through one falls behind the loops that are not, and the mix flams.
//
// So wherever sounds meet (the master, or the input of an effect unit that
// has units inside it), whatever arrives early is held back to meet what
// arrives latest. With every sound equally late the mix is in time with
// itself again; it is all just that much later, which is how every desk
// with compensation works. Nothing is done, and nothing costs anything,
// while no effect in use is late.
//
// Inside a unit, the unprocessed sound is already held back to meet the
// effect's (fxUnit.delayed); this lines the units up with each other.
// Instrument plug-ins are taken to be on time.

// pdcDelay holds interleaved stereo back by a number of frames.
type pdcDelay struct {
	buf []float32
	at  int
}

// run delays x in place by frames. A change of delay starts from silence.
func (d *pdcDelay) run(x []float32, frames int) {
	if frames <= 0 {
		d.buf = nil
		return
	}
	if len(d.buf) != frames*2 {
		d.buf, d.at = make([]float32, frames*2), 0
	}
	for k := range x {
		x[k], d.buf[d.at] = d.buf[d.at], x[k]
		d.at++
		if d.at == len(d.buf) {
			d.at = 0
		}
	}
}

// unitLatency is how late a unit's effect gives its sound out, in frames.
func unitLatency(u *fxUnit) int {
	if l, ok := u.proc.(interface{ Latency() int }); ok {
		return max(0, min(l.Latency(), maxLatency))
	}
	return 0
}

// maxLatency is the most delay compensated for: a second.
const maxLatency = SampleRate

// compensate works out how late the sound at each meeting point is, and
// holds back the notes played straight into each (they are on time, so
// they wait the longest). It reports whether anything is late at all; the
// units' own outputs are held back as they run.
func (e *Engine) compensate(mix []float32, n int) bool {
	any := false
	for _, u := range e.units {
		u.inLat = 0
	}
	e.pdcIn = 0
	// newest first: a unit inside another is always the newer
	for i := len(e.units) - 1; i >= 0; i-- {
		u := e.units[i]
		if u.dead {
			continue
		}
		out := u.inLat + unitLatency(u)
		if out > 0 {
			any = true
		}
		if p := e.unitFor(u.parent); p != nil {
			p.inLat = max(p.inLat, out)
		} else {
			e.pdcIn = max(e.pdcIn, out)
		}
	}
	e.pdcMaster.run(mix, e.pdcIn)
	for _, u := range e.units {
		if !u.dead {
			u.inHold.run(u.buf(n), u.inLat)
		}
	}
	return any
}

// Compensation is how late the whole mix is, in frames, because of
// effects that are: 0 when none is.
func (e *Engine) Compensation() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pdcIn
}
