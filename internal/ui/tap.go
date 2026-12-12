package ui

import (
	"fmt"
	"math"
	"slices"
	"time"

	txt "github.com/CurtisD4q/min-base/text"

	"github.com/susynth/susynth-sonicpi/internal/audio"
)

// The output delay's tap test. susynth-sonicpi plays a run of clicks and you tap
// Space on each as you hear it. Where your taps land against where the
// playhead has the clicks is how much later (or sooner) this output plays
// than susynth-sonicpi takes it to: the delay moves by that, and the piano roll's
// line then meets the sound.

const (
	tapClicks  = 16
	tapEvery   = 0.6 // seconds between clicks
	tapWarmUp  = 3   // clicks to find the beat before taps count
	tapMinHits = 6   // taps that must land near a click
	tapUneven  = 0.04
)

type tapTest struct {
	clicks []float64 // engine times of the clicks
	taps   []float64 // engine times the playhead had at each tap
}

func (t *tapTest) status() string {
	return fmt.Sprintf("tap Space on each click you hear · %s · Esc stops", txt.Count(len(t.taps), "tap"))
}

// outDelay is how late the output plays what it is given: its own guess,
// and what has been set for it on this machine.
func (a *App) outDelay() time.Duration {
	if a.sink == nil {
		return 0
	}
	return a.sink.Latency() + time.Duration(a.cfg.OutputDelay[a.sink.Name()])*time.Millisecond
}

// isHeard says whether the output tells susynth-sonicpi what has been heard, so
// its delay is measured rather than guessed.
func (a *App) isHeard() bool {
	_, ok := a.sink.(audio.Heard)
	return ok
}

// setOutOffset sets the current output's added delay, in milliseconds,
// and moves the playhead by it at once.
func (a *App) setOutOffset(ms int) {
	if a.sink == nil {
		return
	}
	ms = max(-int(a.sink.Latency().Milliseconds()), min(1000, ms))
	if a.cfg.OutputDelay == nil {
		a.cfg.OutputDelay = map[string]int{}
	}
	if ms == 0 {
		delete(a.cfg.OutputDelay, a.sink.Name())
	} else {
		a.cfg.OutputDelay[a.sink.Name()] = ms
	}
	a.eng.SetSinkLatency(a.outDelay())
	if a.cfg.Internal {
		a.eng.SetOutputDelay(a.outDelay())
	}
	if a.feed != nil {
		a.inLate = a.inputLatency()
	}
	a.saveConfig()
}

func (a *App) startTap() {
	if _, ok := a.eng.HeardAt(time.Now()); !ok {
		a.say("the tap test needs a sound output", true)
		return
	}
	first := a.eng.Now() + 0.5
	t := &tapTest{}
	for i := range tapClicks {
		t.clicks = append(t.clicks, first+float64(i)*tapEvery)
	}
	a.eng.Clicks(t.clicks...)
	a.tap = t
	a.say("tap Space on each click as you hear it", false)
}

// tapKey takes every key while the test runs: Space taps, Esc stops it.
func (a *App) tapKey(k key) {
	switch {
	case k.kind == kEsc:
		a.tap = nil
		a.say("tap test stopped; the output delay is as it was", false)
	case k.kind == kRune && k.r == ' ' && !k.alt:
		if at, ok := a.eng.HeardAt(time.Now()); ok {
			a.tap.taps = append(a.tap.taps, at)
		}
	}
}

// pollTap ends the test once the last click has been heard.
func (a *App) pollTap() {
	t := a.tap
	if t == nil {
		return
	}
	now, ok := a.eng.HeardAt(time.Now())
	if !ok {
		a.tap = nil
		return
	}
	if now < t.clicks[len(t.clicks)-1]+tapEvery/2 {
		return
	}
	a.tap = nil
	late, spread, n := t.result()
	switch {
	case n < tapMinHits:
		a.say(fmt.Sprintf("only %s landed near a click: Enter to try again", txt.Count(n, "tap")), true)
	case spread > tapUneven:
		a.say(fmt.Sprintf("the taps were uneven (±%.0f ms): Enter to try again", spread*1000), true)
	default:
		was := a.outDelay() + a.eng.OutputMiss()
		a.setOutOffset(a.cfg.OutputDelay[a.sink.Name()] + int(math.Round(late*1000)))
		a.say(fmt.Sprintf("output delay %d ms (was %d): heard %+.0f ms from where the line had it · ←→ to fine-tune",
			(a.outDelay()+a.eng.OutputMiss()).Milliseconds(), was.Milliseconds(), late*1000), false)
	}
}

// result is how much later than the playhead's clicks the taps fell (the
// median), how far they strayed from that, and how many counted: taps
// after the first clicks, each within half a gap of a click.
func (t *tapTest) result() (late, spread float64, n int) {
	var errs []float64
	for _, at := range t.taps {
		i := int(math.Round((at - t.clicks[0]) / tapEvery))
		if i < tapWarmUp || i >= len(t.clicks) {
			continue
		}
		if e := at - t.clicks[i]; math.Abs(e) < tapEvery/2 {
			errs = append(errs, e)
		}
	}
	if len(errs) == 0 {
		return 0, 0, 0
	}
	late = median(errs)
	dev := make([]float64, len(errs))
	for i, e := range errs {
		dev[i] = math.Abs(e - late)
	}
	return late, median(dev), len(errs)
}

func median(x []float64) float64 {
	s := slices.Clone(x)
	slices.Sort(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
