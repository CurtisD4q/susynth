package engine

// A set can say how hard each note of a chain is played and how long it is
// held (// lead vel 127 80, // lead len 0.5). A plug-in or an SFZ
// instrument is told with the note. Glicol's own synths cannot be: a seq
// has no word for either. So for a chain Glicol plays, the chain's sound
// is turned to each note's level as the note begins, and faded out when
// its length is up, until the next note. A note that rings on into the
// next is turned with it: the chain has one level at a time.

// noteGain is one track's level by its notes.
type noteGain struct {
	on      bool    // a note has said a level or a length, and the sound is being turned
	cur     float32 // the gain now
	target  float32
	gateEnd int64 // the sample the note's length is up on; -1: it rings
}

const (
	// A note's level is reached in a millisecond, so its attack is at its
	// level; its length's end fades over five, so nothing clicks.
	levelUp   = float32(1) / (SampleRate / 1000)
	levelDown = float32(1) / (5 * SampleRate / 1000)
)

// noteLevels turns the sound of each chain Glicol plays by what the set
// says of its notes, in the block just taken: bufs[i] is names[i]'s sound,
// n frames of it, and notes are those that begin in it. e.mu is held.
func (e *Engine) noteLevels(names []string, bufs [][]float32, notes []ChainNote, n int) {
	for i, name := range names {
		if i >= len(bufs) {
			break
		}
		t := e.track(name)
		g := &t.noteGain
		said := false
		for _, cn := range notes {
			if cn.Chain == name && (cn.Level > 0 || cn.Gate > 0) {
				said = true
				break
			}
		}
		if !g.on && !said {
			continue // nothing is said of this chain's notes: its sound is its own
		}
		// an instrument that plays the chain's notes has been told with each
		// note; Glicol's stand-in for it is not heard. So have the sampler, and
		// the voices of a language that gives notes
		if cp := e.chainPlugs[name]; e.chainInstrument(name) != "" || cp.SFZ != nil || cp.Drums {
			*g = noteGain{}
			continue
		}
		buf := bufs[i]
		next := 0 // the notes of this chain, in the order of their frames
		for f := 0; f < n && 2*f+1 < len(buf); f++ {
			for ; next < len(notes); next++ {
				cn := notes[next]
				if cn.Chain != name {
					continue
				}
				if cn.Frame > f {
					break
				}
				level := float32(1)
				if cn.Level > 0 {
					level = float32(min(cn.Level, 1))
				}
				if !g.on {
					g.on, g.cur = true, level // the first: at its level from its first sample
				}
				g.target, g.gateEnd = level, -1
				if cn.Gate > 0 {
					g.gateEnd = e.samples + int64(f) + int64(cn.Gate*SampleRate)
				}
			}
			if g.gateEnd >= 0 && e.samples+int64(f) >= g.gateEnd {
				g.target = 0
			}
			switch {
			case g.cur < g.target:
				g.cur = min(g.cur+levelUp, g.target)
			case g.cur > g.target:
				g.cur = max(g.cur-levelDown, g.target)
			}
			buf[2*f] *= g.cur
			buf[2*f+1] *= g.cur
		}
		// back at its own level, with no length running: nothing more to do
		// until a note says something again
		if !said && g.cur == 1 && g.target == 1 && g.gateEnd < 0 {
			g.on = false
		}
	}
}
