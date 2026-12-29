package engine

import "testing"

// A track's control that is set after a move, by a kept mix or from outside, is
// the person's: it is what a state keeps, and stays when the set's moves end.
func TestATrackSetByHandAfterAMoveStays(t *testing.T) {
	for op, c := range map[string]struct {
		moved, hand float64
		of          func(TrackMix) float64
	}{
		"level":  {0.1, 0.55, func(m TrackMix) float64 { return m.Level }},
		"mute":   {0, 1, func(m TrackMix) float64 { return map[bool]float64{true: 1}[m.Mute] }},
		"filter": {400, FilterHz(3), func(m TrackMix) float64 { return FilterHz(m.Filter) }},
	} {
		e := New()
		e.Play()
		e.ThreadStarted("kick", true)
		set := func(v float64, move bool) {
			e.Schedule(Hit{At: e.Rendered(), Move: move, TrackCtl: &TrackCtl{Name: "kick", Op: op, Value: v}})
			e.Render(4800)
		}
		set(c.moved, true)
		set(c.hand, false)
		if got := c.of(e.HandMix().Tracks["kick"]); got != c.hand {
			t.Errorf("%s: a state has it at %v, want %v", op, got, c.hand)
		}
		set(c.moved, true) // a move after it is the set's again
		if got := c.of(e.HandMix().Tracks["kick"]); got != c.hand {
			t.Errorf("%s: after one more move a state has it at %v, want %v", op, got, c.hand)
		}
		e.Schedule(Hit{At: e.Rendered(), EndMoves: &EndMoves{Tracks: []string{"kick"}}})
		e.Render(4800)
		if got := c.of(e.TrackMixes()["kick"]); got != c.hand {
			t.Errorf("%s: once the moves end it is at %v, want %v", op, got, c.hand)
		}
	}
}
