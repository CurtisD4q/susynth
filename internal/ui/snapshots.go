package ui

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// Mixer snapshots are mixes kept by name with the song: the master's
// controls and each track's fader, mute and filter as they stood. k on the
// Mixer keeps one, g goes back to one; // move 16 snapshot chorus goes to
// one at a beat; and /mixer/snapshot chorus by OSC. They are saved in the
// song's state, with ^S.

var snapshotName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,23}$`)

// setSnapshots takes the snapshots a song has, and gives them to the
// engine for the set's moves.
func (a *App) setSnapshots(m map[string]engine.MixSnapshot) {
	a.snapshots = m
	a.eng.SetSnapshots(m)
}

func (a *App) snapshotNames() []string {
	return slices.Sorted(maps.Keys(a.snapshots))
}

// askKeepMix (k on the Mixer) asks what to call the mix as it stands.
func (a *App) askKeepMix() {
	offer := "a"
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		if _, has := a.snapshots[n]; !has {
			offer = n
			break
		}
	}
	a.startPrompt("mixkeep", "keep this mix as (a name; one you have is written over): ", offer)
}

// keepMix keeps the mix as it stands under a name.
func (a *App) keepMix(typed string) {
	name := strings.TrimSpace(typed)
	if name == "" {
		a.say("cancelled", false)
		return
	}
	if !snapshotName.MatchString(name) {
		a.say("a mix's name is small letters, digits, - and _ (verse, loud-2)", true)
		return
	}
	snap := engine.MixSnapshot{Master: a.eng.Mixer().Controls(), Tracks: a.eng.TrackMixes()}
	m := maps.Clone(a.snapshots)
	if m == nil {
		m = map[string]engine.MixSnapshot{}
	}
	_, had := m[name]
	m[name] = snap
	a.setSnapshots(m)
	a.dirty = true // the song's state has something new to save
	said := "this mix is kept as " + name
	if had {
		said = "this mix is kept as " + name + ", in place of the one that was"
	}
	a.say(said+a.w(" · g goes back to it · ^S saves it with the song · {//} move 16 snapshot ")+name+" goes to it at a beat", false)
}

// askGoMix (g on the Mixer) asks which mix to go back to.
func (a *App) askGoMix() {
	names := a.snapshotNames()
	if len(names) == 0 {
		a.say("no mix is kept yet: k keeps this one, under a name", false)
		return
	}
	typed := func() {
		a.startPrompt("mixgo", "go to the mix ("+strings.Join(names, ", ")+"; -name forgets one): ", names[0])
	}
	items := make([]keyChoice, 0, len(names)+1)
	for _, n := range names {
		items = append(items, keyChoice{label: n, do: func() { a.goMixTyped(n) }})
	}
	a.openPick("Go to a kept mix", "its number goes to it · Esc cancels", append(items, typeIt(typed)), typed)
}

// goMixTyped goes to the mix typed, or forgets it (-name).
func (a *App) goMixTyped(typed string) {
	name := strings.TrimSpace(typed)
	if forget, ok := strings.CutPrefix(name, "-"); ok {
		if _, has := a.snapshots[forget]; !has {
			a.say("no mix is kept as "+forget, true)
			return
		}
		m := maps.Clone(a.snapshots)
		delete(m, forget)
		a.setSnapshots(m)
		a.dirty = true
		a.say("the mix "+forget+" is forgotten", false)
		return
	}
	if name == "" {
		a.say("cancelled", false)
		return
	}
	a.goMix(name)
}

// goMix puts the mix as the snapshot called name has it.
func (a *App) goMix(name string) {
	snap, ok := a.snapshots[name]
	if !ok {
		a.say("no mix is kept as "+name+" (kept: "+strings.Join(a.snapshotNames(), ", ")+")", true)
		return
	}
	a.eng.Schedule(snap.Hits(a.eng.Rendered())...)
	// tracks that start later begin where the snapshot has them
	start := maps.Clone(a.startMix)
	if start == nil {
		start = map[string]engine.TrackMix{}
	}
	maps.Copy(start, snap.Tracks)
	a.startMix = start
	a.eng.SetStartMix(start)
	a.say("the mix is "+name+" · k keeps the mix as it stands, under a name", false)
}
