package ui

import (
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// The set's sound file (song.glicol has song.sound): its lines join the
// code given to Glicol, its mix goes over the state's, and its plug-in
// states are the plug-ins' sounds. A script that writes the file while
// the set plays is heard on the next bar: the file is looked at again
// each second.

// soundEvery is how often the sound file is looked at for a change.
const soundEvery = time.Second

// soundStamp is a file as it was when read: changed when either differs.
type soundStamp struct {
	mod  time.Time
	size int64
}

func stampOf(path string) (soundStamp, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return soundStamp{}, false
	}
	return soundStamp{st.ModTime(), st.Size()}, true
}

// loadSound reads the sound file of the set in the editor and takes it
// up: after a set is opened, and when the file changes. live says the set
// may be playing: its mix is then moved to the file's now.
func (a *App) loadSound(live bool) {
	a.sound, a.soundAt = nil, soundStamp{}
	a.soundSeen = time.Now()
	if a.setFile == "" {
		return
	}
	path := soundfile.Path(a.setFile)
	stamp, ok := stampOf(path)
	if !ok {
		return
	}
	a.soundAt = stamp
	sf, err := soundfile.Read(path)
	if err != nil {
		a.say("the sound file "+filepath.Base(path)+" was not read: "+err.Error(), true)
		return
	}
	a.sound = sf
	probs, _ := sf.Check()
	// its mix: tracks that start begin there, and those playing move there
	if len(sf.Master)+len(sf.Tracks) > 0 {
		start := maps.Clone(a.startMix)
		if start == nil {
			start = map[string]engine.TrackMix{}
		}
		maps.Copy(start, sf.Tracks)
		a.startMix = start
		a.eng.SetStartMix(start)
		if live {
			snap := engine.MixSnapshot{Master: sf.Master, Tracks: sf.Tracks}
			a.eng.Schedule(snap.Hits(a.eng.Rendered())...)
		} else if len(sf.Master) > 0 {
			a.eng.SetMixer(sf.Master)
		}
	}
	// its plug-in states
	if len(sf.States) > 0 {
		a.songPlugs, _ = sf.Saved(a.songPlugs) // Check has what was not read
		if a.plugs != nil {
			a.plugs.Keep(a.songPlugs)
		}
	}
	if len(probs) > 0 {
		a.say(filepath.Base(path)+": "+probs[0].String()+more(len(probs)-1), true)
	}
}

func more(n int) string {
	if n <= 0 {
		return ""
	}
	return " (and " + num(float64(n)) + " more: susynth-glicol check lists them)"
}

// withSound is code as Glicol is given it: with the sound file's lines.
func (a *App) withSound(code string) string {
	return a.sound.Merge(code, glicol.CommentMark)
}

// pollSound takes up a sound file that has changed on disk (a script
// wrote it, or an editor): if the set is playing, it is run again, so the
// change is heard on the next bar.
func (a *App) pollSound(now time.Time) {
	if a.setFile == "" || now.Sub(a.soundSeen) < soundEvery {
		return
	}
	a.soundSeen = now
	stamp, ok := stampOf(soundfile.Path(a.setFile))
	if stamp == a.soundAt && ok == (a.sound != nil || a.soundAt != soundStamp{}) {
		return
	}
	a.loadSound(true)
	a.soundSeen = now
	if a.lastRunText != "" && a.seq.Running() {
		a.give(a.lastRunText, 0, false)
		a.say("the sound file changed: it is heard on the next bar", false)
	}
}
