package engine

import "math"

// Meter is a level as a mixing desk shows it. 1 is full scale; a track's
// level is what it sends to the mix (after its fader and mute, before its
// filter and its with_fx effects).
type Meter struct {
	Peak float64 // the loudest sample lately, falling back at 20 dB a second
	RMS  float64 // the average level over about a third of a second
	Hold float64 // the loudest peak of the last second and a half
	Clip bool    // it went over full scale in the last two seconds
}

// DB is a level in decibels, held at floor for silence.
func DB(level, floor float64) float64 {
	if level <= 0 {
		return floor
	}
	return math.Max(floor, 20*math.Log10(level))
}

// meter is a Meter being kept, a block at a time.
type meter struct {
	peak, hold float64
	power      float64 // smoothed mean square
	holdLeft   int     // frames the hold has left
	clipLeft   int     // frames the clip light has left
}

const (
	meterFall     = 20.0               // dB a second the peak falls
	meterHoldTime = SampleRate * 3 / 2 // frames a hold lasts
	meterClipTime = SampleRate * 2
	meterRMSTime  = 0.3 // seconds the average is taken over
)

// add takes a block's peak and sum of squares over count samples, n frames
// long.
func (m *meter) add(peak, sumSq float64, count, n int) {
	fall := math.Pow(10, -meterFall*float64(n)/SampleRate/20)
	m.peak = math.Max(peak, m.peak*fall)
	if m.peak < 1e-6 {
		m.peak = 0
	}
	if m.holdLeft -= n; peak >= m.hold || m.holdLeft <= 0 {
		m.hold, m.holdLeft = math.Max(peak, m.peak), meterHoldTime
	}
	if m.clipLeft > 0 {
		m.clipLeft -= n
	}
	if peak > 1 {
		m.clipLeft = meterClipTime
	}
	mean := 0.0
	if count > 0 {
		mean = sumSq / float64(count)
	}
	k := 1 - math.Exp(-float64(n)/SampleRate/meterRMSTime)
	m.power += (mean - m.power) * k
	if m.power < 1e-12 {
		m.power = 0
	}
}

// block measures an interleaved block and adds it.
func (m *meter) block(buf []float32, n int) {
	var peak, sum float64
	for _, v := range buf {
		a := float64(v)
		sum += a * a
		if a < 0 {
			a = -a
		}
		if a > peak {
			peak = a
		}
	}
	m.add(peak, sum, len(buf), n)
}

func (m *meter) view() Meter {
	return Meter{Peak: m.peak, RMS: math.Sqrt(m.power), Hold: m.hold, Clip: m.clipLeft > 0}
}

// meterBuf is the track's sound for the block being mixed, cleared.
// (a track's kbuf is its sound for effects that listen to it: fxunit.go)

func (t *track) meterBuf(n int) []float32 {
	if len(t.mbuf) != n*2 {
		t.mbuf = make([]float32, n*2)
	} else {
		clear(t.mbuf)
	}
	return t.mbuf
}
