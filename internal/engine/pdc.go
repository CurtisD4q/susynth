package engine

// Delay compensation. An effect that looks ahead (a limiter) or filters
// without smearing phase (a linear-phase equaliser) gives its sound out
// late, by a number of frames it reports. Left alone, a loop playing
// through one falls behind the loops that are not, and the mix flams.
//
// So where the chains meet, whatever arrives early is held back to meet
// what arrives latest (chains.go). With every sound equally late the mix
// is in time with itself again; it is all just that much later, which is
// how every desk with compensation works. Nothing is done, and nothing
// costs anything, while no effect in use is late. Instrument plug-ins are
// taken to be on time.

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

// maxLatency is the most delay compensated for: a second.
const maxLatency = SampleRate
