package engine

import "time"

// The device's clock. A sound card plays at its own rate, a little off the
// computer's clock (tens to hundreds of parts in a million, more for some
// USB and Bluetooth devices), and the two drift apart for as long as a set
// plays: a hundred parts in a million is a third of a second in an hour.
// Paced by the computer's clock, the engine slowly makes too much sound
// (the output's queue grows, or sound is thrown away) or too little (the
// output runs dry), and the playhead walks away from what is heard.
//
// So where the output can say how much the device has taken (an output
// the device pulls from), that is the clock: the engine keeps its
// look-ahead in front of what the device has taken, however fast or slow
// the device runs, and the playhead, MIDI clock and Link follow it.

// devClock turns the device's pulls, which come in lumps, into a steady
// position: how many frames the device has taken by any moment.
type devClock struct {
	set     bool
	off     float64 // frames the device is ahead of the computer's clock since begin
	n       int     // readings taken
	first   float64 // off once it had settled, and when: to measure the drift
	firstAt time.Duration
	lastAt  time.Time
}

const (
	// a new reading moves the offset this share of the way: lumps of
	// tens of milliseconds are smoothed to well under one
	devClockShare = 1.0 / 64
	// a reading this far off (frames) is a jump, taken at once: the
	// device stopped and started, or the output was changed under us
	devClockJump = SampleRate / 5
	// readings before the offset has settled enough to measure drift from
	devClockSettle = 64
)

// read takes a report that the device had taken frames by moment at,
// begin being when the engine began.
func (c *devClock) read(frames int64, at, begin time.Time) {
	if at.Equal(c.lastAt) {
		return // nothing taken since the last look
	}
	c.lastAt = at
	o := float64(frames) - at.Sub(begin).Seconds()*SampleRate
	if d := o - c.off; !c.set || d > devClockJump || d < -devClockJump {
		c.first += o - c.off // a jump is not drift
		c.off, c.set = o, true
		return
	}
	c.off += (o - c.off) * devClockShare
	if c.n++; c.n == devClockSettle {
		c.first, c.firstAt = c.off, at.Sub(begin)
	}
}

// pos is how many frames the device has taken by now.
func (c *devClock) pos(now, begin time.Time) int64 {
	return int64(now.Sub(begin).Seconds()*SampleRate + c.off)
}

// begin is the moment the device would have taken its first frame at the
// rate it runs: the engine's frames are heard at this plus their time.
func (c *devClock) begin(begin time.Time) time.Time {
	return begin.Add(-time.Duration(c.off / SampleRate * float64(time.Second)))
}

// drift is how much faster than the computer's clock the device has run,
// in parts in a million (negative: slower), once there is five seconds to
// measure it over.
func (c *devClock) drift(now, begin time.Time) (ppm float64, ok bool) {
	span := now.Sub(begin) - c.firstAt
	if c.n < devClockSettle || span < 5*time.Second {
		return 0, false
	}
	return (c.off - c.first) / (span.Seconds() * SampleRate) * 1e6, true
}
