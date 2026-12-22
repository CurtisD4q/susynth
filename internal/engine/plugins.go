package engine

import (
	"math"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// Third-party instruments (CLAP, and later VST3) play through a plugin.Host
// the engine is given. A plug-in's notes are hits like any other, so they
// land on their own sample; its sound joins the track that last played it,
// and so obeys that track's level, filter, mute and solo, and is in its
// stem.

// PluginNote makes a hit a note for a plug-in. The hit still carries the
// stand-in synth's sound, which plays when the plug-in will not load.
type PluginNote struct {
	Name     string             // the plug-in, as the set names it
	Velocity float64            // 0..1
	Sets     map[string]float64 // parameters to change as the note starts
}

// PluginSet is a hit that changes a plug-in's parameters and makes no
// sound.
type PluginSet struct {
	Name string
	Sets map[string]float64
	// Also are copies of it that are set as it is (a group line's)
	Also []string
}

type plugOff struct {
	at   int64
	name string
	key  int
}

// plugPart is where a plug-in's sound goes: the track of the note it last
// played, at that note's amp.
type plugPart struct {
	name  string
	track int
	amp   float32
}

// SetPlugins gives the engine the host its plug-ins play through (nil:
// none, and their notes go to the stand-in synth).
func (e *Engine) SetPlugins(h plugin.Host) {
	e.mu.Lock()
	e.plugins = h
	e.mu.Unlock()
}

// SetModulator gives the engine what moves plug-ins' controls by
// themselves (a set's lfo lines): while the engine plays, f is called
// before each block is made, after the block's own hits, with the beat the
// block starts on, counted as the engine counts it (a tempo change is
// followed). f runs on the audio thread with the engine held: it may set
// controls on the host, and must not call the engine or wait. nil: none.
func (e *Engine) SetModulator(f func(beat float64)) {
	e.mu.Lock()
	e.modulate = f
	e.mu.Unlock()
}

// Plugins is the host set with SetPlugins.
func (e *Engine) Plugins() plugin.Host {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.plugins
}

func (e *Engine) plugPart(name string) *plugPart {
	for _, p := range e.plugParts {
		if p.name == name {
			return p
		}
	}
	p := &plugPart{name: name, amp: 1}
	e.plugParts = append(e.plugParts, p)
	return p
}

// pluginNote sends a hit to its plug-in, if it is there to play it. It
// reports false when the hit should sound through the stand-in instead.
func (e *Engine) pluginNote(h Hit, t *track, off int) bool {
	if e.plugins == nil {
		return false
	}
	name := h.Plugin.Name
	switch e.plugins.Status(name) {
	case plugin.Failed:
		return false
	case plugin.Pending:
		// loading: the note is skipped, but what it set is kept for when
		// the plug-in is ready
		for k, v := range h.Plugin.Sets {
			e.plugins.Set(name, k, v, 0)
		}
		return true
	}
	for k, v := range h.Plugin.Sets {
		e.plugins.Set(name, k, v, off)
	}
	key := int(math.Round(h.Params.Note))
	kept := e.plugOffs[:0]
	for _, o := range e.plugOffs {
		if o.name == name && o.key == key { // the same key again: end the old note first
			e.plugins.Note(name, false, key, 0, off)
			continue
		}
		kept = append(kept, o)
	}
	e.plugOffs = kept
	e.plugins.Note(name, true, key, h.Plugin.Velocity, off)
	e.plugOffs = append(e.plugOffs, plugOff{at: h.At + int64(max(h.Gate, 1)), name: name, key: key})
	p := e.plugPart(name)
	p.track, p.amp = t.id, float32(h.Params.Gain)
	return true
}

func (e *Engine) pluginSet(h Hit) {
	if e.plugins == nil {
		return
	}
	off := int(max(h.At-e.samples, 0))
	for _, name := range append([]string{h.PluginSet.Name}, h.PluginSet.Also...) {
		// a plug-in still loading keeps the change for when it is ready
		if e.plugins.Status(name) == plugin.Failed {
			continue
		}
		for k, v := range h.PluginSet.Sets {
			e.plugins.Set(name, k, v, off)
		}
	}
}

// pluginBlock ends the notes whose time is up within the next n frames and
// has every plug-in make the block.
func (e *Engine) pluginBlock(n int) {
	if e.plugins == nil {
		return
	}
	end := e.samples + int64(n)
	kept := e.plugOffs[:0]
	for _, o := range e.plugOffs {
		if o.at < end {
			e.plugins.Note(o.name, false, o.key, 0, int(max(o.at-e.samples, 0)))
			continue
		}
		kept = append(kept, o)
	}
	e.plugOffs = kept
	e.runBends(n)
	e.plugins.Tick(n)
}

// pluginQuiet ends every plug-in note (Stop).
func (e *Engine) pluginQuiet() {
	e.plugOffs = nil
	if e.plugins != nil {
		e.plugins.Quiet()
	}
}

// pluginRelease ends the notes held by the plug-ins a track is playing.
func (e *Engine) pluginRelease(track int) {
	if e.plugins == nil {
		return
	}
	for _, p := range e.plugParts {
		if p.track != track {
			continue
		}
		kept := e.plugOffs[:0]
		for _, o := range e.plugOffs {
			if o.name == p.name {
				e.plugins.Note(o.name, false, o.key, 0, 0)
				continue
			}
			kept = append(kept, o)
		}
		e.plugOffs = kept
	}
}

// AuditionPlugin plays one note on a plug-in that is ready, for frames
// frames, heard at once whatever is muted: trying a plug-in out. A plug-in
// a loop is already playing is heard through that loop's strip.
func (e *Engine) AuditionPlugin(name string, key int, velocity float64, frames int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.plugins == nil || e.plugins.Status(name) != plugin.Ready {
		return false
	}
	e.plugins.Note(name, true, key, velocity, 0)
	e.plugOffs = append(e.plugOffs, plugOff{at: e.samples + int64(max(frames, 1)), name: name, key: key})
	if p := e.plugPart(name); p.track == 0 {
		p.track, p.amp = auditionTrack, 1
	}
	return true
}
