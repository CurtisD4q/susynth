package engine

import (
	"math"
	"strconv"

	"github.com/susynth/susynth-glicol/internal/journal"
)

// SetJournal makes the engine note every live control that moves (mute,
// solo, level and filter from the keys, a track stopped by a key or by
// code, the old set fading) in j, by track, with the beat it happened on. Nothing reads it yet: it is what will let those moves be
// written back as code, undone, and replayed into a plug-in that had to be
// restarted. With no journal (the default) nothing is noted.
func (e *Engine) SetJournal(j *journal.Journal) {
	e.mu.Lock()
	e.journal = j
	e.mu.Unlock()
}

// Journal is the journal set with SetJournal, or nil.
func (e *Engine) Journal() *journal.Journal {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.journal
}

// Targets in the journal: "track:<name>" for a track, "master" for the
// whole set.
const journalMaster = "master"

func journalTrack(name string) string { return "track:" + name }

// note records a move. e.mu is held.
func (e *Engine) note(target, op string, args ...string) {
	if e.journal == nil {
		return
	}
	beat := 0.0
	if e.playing {
		beat = e.beatAt(e.samples)
	}
	e.journal.Add(target, beat, op, args...)
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// trackCtl applies a change code made to a track's controls. It is not
// noted in the journal: the journal keeps what the performer did. e.mu is
// held.
func (e *Engine) trackCtl(c TrackCtl) {
	if math.IsNaN(c.Value) || math.IsInf(c.Value, 0) {
		return // no level, mute or cutoff: one NaN in a fader silenced the mix
	}
	t := e.track(c.Name)
	switch c.Op {
	case "level":
		t.level = math.Max(0, math.Min(1.5, c.Value))
	case "mute":
		t.mute = c.Value != 0
	case "filter":
		t.fstep = filterStepFor(c.Value)
	}
}

// filterStepFor is the filter step nearest a cutoff in Hz (0 or above the
// first step: open).
func filterStepFor(hz float64) int {
	if hz <= 0 {
		return 0
	}
	best, bestD := 0, math.Inf(1)
	for s := 1; s <= FilterSteps; s++ {
		if d := math.Abs(math.Log(FilterHz(s) / hz)); d < bestD {
			best, bestD = s, d
		}
	}
	if hz > FilterHz(1)*1.2 {
		return 0
	}
	return best
}

// NoteMove records a move made by hand that the engine did not make
// itself (the master's controls, a plug-in's control), so Alt+w can write
// it as code with the rest. target is "master" or "plugin:<name>".
func (e *Engine) NoteMove(target, op string, args ...string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.note(target, op, args...)
}
