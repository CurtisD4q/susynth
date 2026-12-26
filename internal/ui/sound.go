package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/kit/songmodel"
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
		a.say("the sound file "+filepath.Base(path)+" was not read: "+withoutPath(err), true)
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
	return " (and " + num(float64(n)) + " more: susynth check lists them)"
}

// withSound is code as Glicol is given it: with the sound file's lines.
func (a *App) withSound(code string) string {
	return a.sound.Merge(code, a.mark())
}

// heardSet is the set as it is heard: the editor's code with the sound
// file's lines, for reading what the song says (which chain the keys
// play, what a pad does). What is written is written to the editor's own
// set (a.song()): its lines are numbered as the editor's.
func (a *App) heardSet() *songmodel.Set { return a.songOf(a.withSound(a.ed.Text())) }

// placed puts what Glicol said of a line of the code it was given where
// that line is: a line the sound file added is the sound file's, by its
// own number, and is no line of the editor's (0).
func (a *App) placed(line int, text string) (int, string) {
	if w := a.sound.Where(a.lastRunText, a.mark(), line); w > 0 {
		return 0, fmt.Sprintf("%s: line %d: %s", filepath.Base(a.sound.Path), w, text)
	}
	return line, text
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
	had := a.sound
	a.loadSound(true)
	a.soundSeen = now
	if had != nil && a.sound == nil && !ok { // taken away: its mix goes with it
		a.unmixSound(had)
	}
	if a.lastRunText != "" && a.playing() {
		a.give(a.lastRunText, 0, false)
		a.say("the sound file changed: it is heard on the next bar", false)
	}
}

// ---- keeping ------------------------------------------------------------

// What the hands change is heard at once and kept in the sound file when
// asked: k on a plug-in's controls keeps its turned controls as set lines,
// k on its presets keeps the preset under the cursor (its file goes in the
// library), and K on the Mixer keeps the mix.

// editSound rewrites the set's sound file through fn and takes it up. It
// says why not when the set has no file to be beside.
func (a *App) editSound(fn func(text string) (string, error)) bool {
	if a.setFile == "" {
		a.say("save the set first (^S): its sound file is kept beside it", true)
		return false
	}
	path := soundfile.Path(a.setFile)
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		a.say("the sound file was not read: "+withoutPath(err), true)
		return false
	}
	text, err := fn(string(old))
	if err == nil {
		err = safefile.WriteString(path, text, 0o644)
	}
	if err != nil {
		a.say("not kept: "+withoutPath(err), true)
		return false
	}
	a.loadSound(true)
	return true
}

// unkeptKey is a turned control not yet kept.
func unkeptKey(plug, control string) string {
	return strings.ToLower(plug) + "\x00" + control
}

// unkeptOf is how many of plug's controls were turned and not kept.
func (a *App) unkeptOf(plug string) int {
	n := 0
	for k := range a.unkept {
		if strings.HasPrefix(k, strings.ToLower(plug)+"\x00") {
			n++
		}
	}
	return n
}

// keepPlugControls keeps the controls of plug turned by hand: one the
// set's own code sets has its line in the set rewritten, and the others
// become set lines in the sound file.
func (a *App) keepPlugControls(plug string) {
	m := a.plugModel(plug)
	coded := a.codedSets(plug)
	type turn struct {
		name string
		v    float64
	}
	var inSet, inSound []turn
	for _, p := range m.params {
		v, ok := a.unkept[unkeptKey(plug, p.Name)]
		if !ok {
			continue
		}
		if _, is := coded[strings.ToLower(p.Name)]; is {
			inSet = append(inSet, turn{p.Name, v})
		} else {
			inSound = append(inSound, turn{p.Name, v})
		}
	}
	if len(inSet)+len(inSound) == 0 {
		a.say(plug+": nothing turned since it was last kept", false)
		return
	}
	if len(inSound) > 0 && !a.editSound(func(text string) (string, error) {
		for _, t := range inSound {
			text = soundfile.PutSet(text, plug, t.name, t.v)
		}
		return text, nil
	}) {
		return
	}
	for _, t := range inSet {
		a.codeFollows(plug, t.name, t.v)
	}
	for _, t := range append(inSet, inSound...) {
		delete(a.unkept, unkeptKey(plug, t.name))
	}
	var where []string
	if len(inSet) > 0 {
		where = append(where, countOf(len(inSet), "line")+" of the set")
	}
	if len(inSound) > 0 {
		where = append(where, filepath.Base(soundfile.Path(a.setFile)))
	}
	a.say(fmt.Sprintf("%s: %s kept in %s", plug, countOf(len(inSet)+len(inSound), "control"), strings.Join(where, " and ")), false)
}

// keepPlugState keeps the whole of plug's sound as it is now, what its
// controls do not hold with the rest (a patch built inside it), as a
// state in the library that the sound file names. Each keeping is a file
// of its own, named with its fingerprint.
func (a *App) keepPlugState(plug string) {
	if a.setFile == "" {
		a.say("save the set first (^S): its sound file is kept beside it", true)
		return
	}
	var saved plughost.Saved
	found := false
	for name, s := range a.plugs.Save() {
		if strings.EqualFold(name, plug) {
			saved, found = s, true
		}
	}
	js, err := json.Marshal(saved)
	if !found || len(saved.State) == 0 || err != nil {
		a.say(plug+" gave no state to keep", true)
		return
	}
	base := strings.TrimSuffix(filepath.Base(a.setFile), filepath.Ext(a.setFile))
	lib := "states/" + soundfile.LibName(base+"-"+plughost.BaseName(plug)+"-"+soundfile.Fingerprint(js)[:6]) + ".state"
	print, err := soundfile.Keep(lib, js)
	if err != nil {
		a.say("not kept: "+withoutPath(err), true)
		return
	}
	if !a.editSound(func(text string) (string, error) {
		return soundfile.PutFile(soundfile.PutState(text, plug, lib), lib, print), nil
	}) {
		return
	}
	a.say(fmt.Sprintf("%s: its whole sound is kept in the library as %s, and named in %s", plug, lib, filepath.Base(soundfile.Path(a.setFile))), false)
}

func countOf(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// keepPreset keeps the preset under the cursor as plug's sound: a preset
// that is a file is copied into the library and named from there, so the
// song has it wherever it goes; one inside the plug-in is named.
func (a *App) keepPreset(plug string) {
	p, ok := a.selectedPreset()
	if !ok {
		return
	}
	ref, lib, print := p.Name, "", ""
	if !p.Internal && p.Location != "" && p.Key == "" {
		if b, err := os.ReadFile(p.Location); err == nil {
			lib = "presets/" + soundfile.LibName(plughost.BaseName(plug)) + "/" + soundfile.LibName(filepath.Base(p.Location))
			// two folders of presets may each have a Bass: both can be kept
			if lib, print, err = soundfile.KeepBeside(lib, b); err != nil {
				a.say("not kept: "+withoutPath(err), true)
				return
			}
			ref = "lib:" + lib
		}
	}
	if !a.editSound(func(text string) (string, error) {
		text = soundfile.PutPreset(text, plug, ref)
		if lib != "" {
			text = soundfile.PutFile(text, lib, print)
		}
		return text, nil
	}) {
		return
	}
	a.plugs.Preset(plug, p.Name)
	a.plugTouched, a.dirty = true, true
	where := "by its name"
	if lib != "" {
		where = "its file is in the library"
	}
	a.say(fmt.Sprintf("%s: preset %s kept in %s (%s)", plug, p.Name, filepath.Base(soundfile.Path(a.setFile)), where), false)
	if a.lastRunText != "" && a.playing() {
		a.give(a.lastRunText, 0, false)
	}
}

// keepMixInSound keeps the mix as it stands in the sound file: the master's
// controls and every chain's fader, mute and filter.
func (a *App) keepMixInSound() {
	tracks := map[string]engine.TrackMix{}
	if a.sound != nil {
		maps.Copy(tracks, a.sound.Tracks) // chains not playing now stay as the file has them
	}
	maps.Copy(tracks, a.eng.TrackMixes())
	master := a.eng.Mixer().Controls()
	if a.editSound(func(text string) (string, error) { return soundfile.PutMix(text, master, tracks), nil }) {
		a.say("the mix is kept in "+filepath.Base(soundfile.Path(a.setFile))+" · k keeps it under a name to go back to", false)
	}
}

// playing says whether a set is running.
func (a *App) playing() bool { return a.seq != nil && a.seq.Running() }

// unmixSound takes a sound file's mix away again: the chains and master
// controls it set go back to where the set's state file has them, or to
// where a track starts.
func (a *App) unmixSound(had *soundfile.File) {
	if len(had.Master)+len(had.Tracks) == 0 {
		return
	}
	var base songstate.Mix
	if m, err := songstate.StartMix(a.setFile); err == nil && m != nil {
		base = *m
	}
	back := engine.MixSnapshot{Master: engine.MixerSet{}, Tracks: map[string]engine.TrackMix{}}
	def := engine.DefaultMixer.Controls()
	for k := range had.Master {
		if v, ok := base.Master[k]; ok {
			back.Master[k] = v
		} else {
			back.Master[k] = def[k]
		}
	}
	start := maps.Clone(a.startMix)
	for name := range had.Tracks {
		if t, ok := base.Tracks[name]; ok {
			back.Tracks[name] = t
			start[name] = t
		} else {
			back.Tracks[name] = engine.TrackMix{Level: 1}
			delete(start, name)
		}
	}
	a.startMix = start
	a.eng.SetStartMix(start)
	a.eng.Schedule(back.Hits(a.eng.Rendered())...)
	a.say("the sound file is gone: the mix is as the set's state has it", false)
}

// mixUnkept says whether the mix as it stands is not the sound file's: a
// fader, a mute, a filter or a master control moved and not kept.
func (a *App) mixUnkept() bool {
	var master engine.MixerSet
	var tracks map[string]engine.TrackMix
	if a.sound != nil {
		master, tracks = a.sound.Master, a.sound.Tracks
	}
	def := engine.DefaultMixer.Controls()
	for c, v := range a.eng.Mixer().Controls() {
		want := def[c]
		if hv, ok := master[c]; ok {
			want = hv
		}
		if num(v) != num(want) {
			return true
		}
	}
	for name, t := range a.eng.TrackMixes() {
		want := engine.TrackMix{Level: 1}
		if ht, ok := tracks[name]; ok {
			want = ht
		}
		if num(t.Level) != num(want.Level) || t.Mute != want.Mute || t.Filter != want.Filter {
			return true
		}
	}
	return false
}

// unkeptSaid is what a save says of what is heard and not kept in the
// code: the state file has it, so nothing is lost, but the set and its
// sound file do not say it. "" when all is kept.
func (a *App) unkeptSaid() string {
	var what []string
	if n := len(a.unkept); n > 0 {
		what = append(what, countOf(n, "turned control")+" (k on the plug-in keeps them)")
	}
	if a.mixUnkept() {
		what = append(what, "the mix (K on the Mixer keeps it)")
	}
	if len(what) == 0 {
		return ""
	}
	return " · only in the state file, not in the code: " + strings.Join(what, ", and ")
}
