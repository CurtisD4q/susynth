package engine

import "maps"

// What a set's moves (// move BEAT ...) did to the mix ends with the set. The
// engine keeps where a control was before the first of them, and puts it back
// as the set goes. A control that is changed by hand after a move, or by a
// state that is loaded, is the person's from then on, and stays.

// EndMoves ends the moves made so far: the master's controls, and those of
// Tracks, go back to where they were before the first.
type EndMoves struct{ Tracks []string }

// killedFor is how many frames a voice that is cut off sounds on, at most.
const killedFor = SampleRate / 100

// keepMaster keeps where the controls that s moves are. e.mu is held.
func (e *Engine) keepMaster(s MixerSet) {
	now := e.mixer.set.Controls()
	if e.moved == nil {
		e.moved = MixerSet{}
	}
	keep := func(k string) {
		if _, had := e.moved[k]; !had {
			if v, ok := now[k]; ok {
				e.moved[k] = v
			}
		}
	}
	for k := range s {
		if k == "reset" {
			for all := range now {
				keep(all)
			}
		}
		keep(k)
	}
}

// keepTrack keeps where the control of a track that c moves is. e.mu is held.
func (e *Engine) keepTrack(c TrackCtl) {
	t := e.track(c.Name)
	if _, had := t.moved[c.Op]; had {
		return
	}
	if t.moved == nil {
		t.moved = map[string]float64{}
	}
	switch c.Op {
	case "level":
		t.moved[c.Op] = t.level
	case "mute":
		t.moved[c.Op] = 0
		if t.mute {
			t.moved[c.Op] = 1
		}
	case "filter":
		t.moved[c.Op] = float64(t.fstep)
	}
}

// HandMix is the mix as the person has it, for a file to keep: the master's
// controls, and each playing track's, where they are, and those that a set's moves
// have changed where they were before.
func (e *Engine) HandMix() MixSnapshot {
	tracks := e.TrackMixes()
	e.mu.Lock()
	defer e.mu.Unlock()
	for name, m := range tracks {
		if t, ok := e.tracks[name]; ok {
			for op, v := range t.moved {
				switch op {
				case "level":
					m.Level = v
				case "mute":
					m.Mute = v != 0
				case "filter":
					m.Filter = int(v)
				}
			}
			tracks[name] = m
		}
	}
	return MixSnapshot{Master: e.mixer.set.Apply(maps.Clone(e.moved)).Controls(), Tracks: tracks}
}

// handed has the master's controls in s be the person's: they stay when the set's
// moves go. e.mu is held.
func (e *Engine) handed(s MixerSet) {
	for k := range s {
		if delete(e.moved, k); k == "reset" {
			e.moved = nil
		}
	}
}

// endMoves is EndMoves, now. e.mu is held.
func (e *Engine) endMoves(tracks []string) {
	e.mixer.set = e.mixer.set.Apply(maps.Clone(e.moved))
	e.moved = nil
	for _, name := range tracks {
		t, ok := e.tracks[name]
		if !ok {
			continue
		}
		for op, v := range t.moved {
			switch op {
			case "level":
				t.level = v
			case "mute":
				t.mute = v != 0
			case "filter":
				t.fstep = int(v)
			}
		}
		t.moved = nil
	}
}
