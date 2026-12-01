package engine

import (
	"strconv"

	"github.com/susynth/susynth/internal/journal"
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
