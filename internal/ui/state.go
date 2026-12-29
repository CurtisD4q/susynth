package ui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	mint "github.com/CurtisD4q/min-kit"

	txt "github.com/CurtisD4q/min-base/text"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// A song's state (songstate) is saved beside its set by ^S and opened with
// it by ^O: song.glicol has song.state. This file is where the editor
// gathers it and takes it up again.

// How a set comes to be in the editor: opened by its author (its whole
// state is taken up, and one with none is asked about), unpacked from a
// pack (the same, but a pack without a state has none to ask for), or
// brought in while performing (the master mixer, the settings and the
// view stay as the performer has them), or named as susynth was begun
// (nothing is asked).
type opening int

const (
	opened opening = iota
	unpacked
	performed
	begun
)

// sideNames are the panes beside the code, as a state file names them.
var sideNames = map[sidePane]string{sideTracks: "tracks", sideRoll: "roll", sideLog: "log", sideMixer: "mixer", sideSounds: "sounds", sidePlugins: "plugins", sideArrange: "arrangement", sideAutomation: "automation", sideDevice: "device", sideChain: "chain", sideSong: "song", sideSample: "samples"}

// stateNow gathers the state of the song in the editor, to keep beside
// the set at setPath.
func (a *App) stateNow(setPath string) *songstate.State {
	text := a.ed.Text()
	st := &songstate.State{Set: filepath.Base(setPath), TextHash: songstate.Hash(text), Saved: time.Now().UTC().Truncate(time.Second)}

	// the mix: where the song's tracks begin, and where those playing are now
	set := a.songOf(text)
	has := a.chainsOf(set, text)
	tracks := map[string]engine.TrackMix{}
	maps.Copy(tracks, a.startMix)
	mix := a.eng.HandMix() // what a move did is the set's, and not kept beside it
	maps.Copy(tracks, mix.Tracks)
	for name := range tracks {
		if !has(name) {
			delete(tracks, name)
		}
	}
	st.Mix = &songstate.Mix{Master: mix.Master, Tracks: tracks}
	st.Snapshots = a.snapshots
	st.Settings = &songstate.Settings{BPM: a.cfg.BPM, ChangeOn: a.changeOn()}
	st.View = &songstate.View{Row: a.ed.row, Col: a.ed.col, Top: a.ed.top, Left: a.ed.left, Side: sideNames[a.side], CodeOnly: a.cfg.CodeOnly}

	// the plug-ins' sounds: as they are now; with none playing and none
	// touched, those the song came with, rather than lose them because the
	// set was saved before its plug-ins had loaded
	st.Plugins = a.songPlugs
	if a.plugs != nil {
		// one never touched by hand is what the code makes it: nothing to keep
		away := a.plugs.Away() // asked first: one that is ready meanwhile is in both, and what it gives counts
		if saved := a.plugs.Save(); a.plugTouched {
			for name, was := range away {
				if _, now := saved[name]; !now {
					saved[name] = was
				}
			}
			st.Plugins = saved
		}
	}
	if len(st.Plugins) == 0 {
		st.Plugins = nil
	}
	if favs := a.favList(); len(favs) > 0 {
		st.Favourites = favs
	}
	st.Uses = a.outsideOf(set).uses()
	for _, s := range a.ed.undo {
		st.Undo = append(st.Undo, songstate.Edit{Text: s.text, Row: s.row, Col: s.col})
	}
	for _, s := range a.ed.redo {
		st.Redo = append(st.Redo, songstate.Edit{Text: s.text, Row: s.row, Col: s.col})
	}
	return st
}

// inSet reports whether name is a track of the set: a chain that is
// heard, or a bus.
func inSet(set *songmodel.Set, name string) bool {
	if set.Hears(name) {
		return true
	}
	for _, b := range set.Buses {
		if b.Name == name {
			return true
		}
	}
	return false
}

// chainsOf tells whether a name is a track of the set of text, as its
// JavaScript writes it: a script may put a chain's name together. The script
// is run only for a name that the text as it is typed does not have. Where it
// cannot be run, or is not done in a moment, nobody knows which chains there are, and each is taken to be one.
func (a *App) chainsOf(set *songmodel.Set, text string) func(name string) bool {
	written := sync.OnceValues(func() (*songmodel.Set, bool) {
		run := a.tongue().run
		if run == nil {
			return set, true
		}
		out, lost := a.scripted(a.tongue(), text, scriptPatience)
		return a.songOf(out), lost == ""
	})
	return func(name string) bool {
		if inSet(set, name) {
			return true
		}
		as, known := written()
		return !known || inSet(as, name)
	}
}

// saveState keeps the song's state beside the set at setPath. The file
// earlier versions kept the plug-ins' sounds in is then done with.
func (a *App) saveState(setPath string) bool {
	st := a.stateNow(setPath)
	theirs, err := a.stateWas.Save(st, songstate.Path(setPath))
	if err != nil {
		a.say("the set is saved, but its state (mix, plug-in sounds, settings) is not: "+withoutPath(err), true)
		return false
	}
	a.stateTheirs = theirs
	a.oldSoundsKept = letOldSoundsGo(setPath, theirs.Unread != "")
	a.startMix, a.songPlugs, a.songFavs = st.Mix.Tracks, st.Plugins, st.Favourites
	a.eng.SetStartMix(a.startMix)
	if a.plugs != nil {
		a.plugs.Kept(a.songPlugs) // one that is let go, or started afresh, comes back as it was saved
	}
	a.plugsUntouched()
	return true
}

// letOldSoundsGo takes away the file that earlier versions kept a set's
// plug-in sounds in, now that they are in its state. Where they are not,
// since that file could not be read, or was not looked at (unseen), it is
// kept under a name of its own, which is given.
func letOldSoundsGo(setPath string, unseen bool) (kept string) {
	old := plughost.SavedPath(setPath)
	if _, err := os.Stat(old); err != nil {
		return ""
	}
	if _, err := plughost.ReadSaved(setPath); err != nil || unseen {
		if kept, err = songstate.KeepAside(old, ".plugins.json"); err != nil {
			return filepath.Base(old) // where it is
		}
	}
	os.Remove(old)
	if kept == "" {
		return ""
	}
	return filepath.Base(kept)
}

// andList is a, b and c.
func andList(s []string) string {
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

// theirsSaid says what became of a state another susynth had saved for the
// set since this one opened it or last saved it, and of what was there and
// could not be read; nothing when there was neither.
func (a *App) theirsSaid() string {
	said, t := "", a.stateTheirs
	if t.Unread != "" {
		said += " · the state that could not be read is kept in " + filepath.Base(t.Unread)
	}
	if a.oldSoundsKept != "" {
		said += " · the plug-in sounds that were not read are kept in " + a.oldSoundsKept
	}
	if t.Kept != "" { // first: a narrow window cuts the end off
		said += " · another susynth's " + andList(t.Clashed) + " is kept in " + filepath.Base(t.Kept)
	}
	if len(t.Left) > 0 {
		said += " · another susynth saved the " + andList(t.Left) + ": left as it has it"
	}
	return said
}

// noState is a set opened that has no state: its tracks begin as tracks
// always did, and its plug-ins' sounds are those an earlier version kept
// beside it, if it did.
func (a *App) noState(setPath string) {
	a.startMix = nil
	a.setSnapshots(nil)
	a.eng.SetStartMix(nil)
	saved, favs, err := songstate.Plugins(setPath)
	if err != nil {
		a.say("the plug-ins' saved sounds could not be read: "+withoutPath(err), true)
	}
	a.songPlugs, a.songFavs = saved, favs
	a.keepPlugSounds()
}

// knowState notes the state as it is now that its set has been opened, and
// as its file has it (nil: it has none), for the next ^S to tell what
// another susynth has saved there since.
func (a *App) knowState(setPath string, file *songstate.State) {
	a.stateWas = songstate.Know(songstate.Path(setPath), a.stateNow(setPath), file)
}

// useState takes up a state for the set in the editor, and tells how many
// things in it did not fit this set and were left out: a track the set
// has no chain for, and the cursor and undo history of a text that is not
// this one.
func (a *App) useState(st *songstate.State, how opening) (left int) {
	text := a.ed.Text()
	set := a.songOf(text)
	a.startMix = nil
	a.setSnapshots(st.Snapshots)
	if st.Mix != nil {
		has := a.chainsOf(set, text)
		for name, m := range st.Mix.Tracks {
			if !has(name) {
				left++
				continue
			}
			if a.startMix == nil {
				a.startMix = map[string]engine.TrackMix{}
			}
			a.startMix[name] = m
		}
		if how != performed && len(st.Mix.Master) > 0 {
			a.eng.SetMixer(st.Mix.Master)
		}
	}
	a.eng.SetStartMix(a.startMix)
	if s := st.Settings; s != nil && how != performed {
		if s.BPM >= 20 && s.BPM <= 400 && a.lnk == nil { // with Link on, the tempo is the session's
			a.cfg.BPM = s.BPM
			a.eng.SetBPM(s.BPM)
		}
		if s.ChangeOn == "bar" || s.ChangeOn == "now" {
			a.cfg.ChangeOn, a.cfg.StartOnBar = s.ChangeOn, s.ChangeOn == "bar"
			if a.seq != nil {
				a.seq.SetChangeOn(s.ChangeOn)
			}
		}
	}
	same := st.TextHash == songstate.Hash(text) || a.hashAsWritten() == st.TextHash
	if v := st.View; v != nil && how != performed {
		for side, name := range sideNames {
			if name == v.Side {
				a.side = side
			}
		}
		a.cfg.CodeOnly = v.CodeOnly
		if same {
			a.ed.row = max(0, min(v.Row, len(a.ed.lines)-1))
			a.ed.col = max(0, v.Col)
			a.ed.clamp()
			a.ed.want, a.ed.top, a.ed.left = a.ed.col, max(0, v.Top), max(0, v.Left)
		}
	}
	switch {
	case same:
		a.ed.undo, a.ed.redo = nil, nil
		for _, e := range st.Undo {
			a.ed.undo = append(a.ed.undo, snapshot{e.Text, e.Row, e.Col})
		}
		for _, e := range st.Redo {
			a.ed.redo = append(a.ed.redo, snapshot{e.Text, e.Row, e.Col})
		}
	case len(st.Undo)+len(st.Redo) > 0:
		left++ // the history of another text
	}
	a.songPlugs, a.songFavs = st.Plugins, st.Favourites
	a.keepPlugSounds()
	return left
}

// hashAsWritten is the hash of the set's file as it is on the disk. Up to 2.0.3 that was the hash kept, of a set
// with a no-break space in it too, and its history is still its own.
func (a *App) hashAsWritten() string {
	b, err := os.ReadFile(a.setFile)
	if err != nil || len(b) > paths.MaxSet || !sameSet(string(b), a.ed.Text()) {
		return ""
	}
	return songstate.Hash(string(b))
}

// openState is a set just put in the editor from setPath taking up the
// state beside it, and saying what came of it after msg. A set with none
// is asked about, when the Sets page says to ask and its author opened it.
func (a *App) openState(setPath, msg string, how opening) {
	st, err := songstate.Read(songstate.Path(setPath))
	switch {
	case err == nil:
		left := a.useState(st, how)
		a.knowState(setPath, st)
		a.say(msg+" with its state"+a.formerNames()+leftOut(left)+a.toRun(), false)
	case errors.Is(err, os.ErrNotExist):
		a.noState(setPath)
		a.knowState(setPath, nil)
		a.say(msg+a.toRun()+" · it has no state file: the mixer and settings are as they were"+a.formerNames(), false)
		if how == opened && a.cfg.AskState {
			a.askForState()
		}
	default:
		a.noState(setPath)
		a.knowState(setPath, nil)
		a.say(msg+", but not its state: "+err.Error(), true)
	}
}

// formerNames says which files of the open set's are still under the name it
// had before a language was added or taken away; nothing where none is.
func (a *App) formerNames() string {
	var files []string
	for _, p := range []string{songstate.Path(a.setFile), soundfile.Path(a.setFile)} {
		if strings.TrimSuffix(p, filepath.Ext(p)) != chosen.Stem(a.setFile) {
			files = append(files, filepath.Base(p))
		}
	}
	if len(files) == 0 {
		return ""
	}
	return " (" + andList(files) + ", from before its name changed)"
}

func leftOut(n int) string {
	if n == 0 {
		return ""
	}
	return " (" + txt.Count(n, "thing") + " in it did not fit this set and " + map[bool]string{true: "was", false: "were"}[n == 1] + " left out)"
}

// askForState asks whether to load a state file for the set just opened,
// which has none, and where it is: under Mint a pop-up and then a box to
// type in, otherwise the question on the message row.
func (a *App) askForState() {
	const about = "A state file holds a song's mix, plug-in sounds, settings and undo history. On the Sets page, s turns this question off."
	if a.inMint {
		if !mint.Confirm("No state file for "+a.setName+". Load one?", about) {
			return
		}
		if path, ok := mint.Prompt("State file, or the folder it is in", "", ""); ok {
			a.takeStateFile(strings.TrimSpace(path))
		}
		return
	}
	a.startPrompt("stateask", "no state file for "+a.setName+". Load one? (y/n): ", "")
}

// statePathTyped is the state file a path typed stands for: the file, or
// in a folder the one with the set's name.
func (a *App) statePathTyped(typed string) (string, error) {
	p, err := filepath.Abs(paths.Expand(typed))
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		if a.setName == "" {
			return "", fmt.Errorf("%s is a folder: name the state file in it", shortPath(p))
		}
		name := chosen.SetFile(a.setName)
		if a.setFile != "" {
			name = filepath.Base(a.setFile)
		}
		return songstate.Path(filepath.Join(p, name)), nil
	}
	if filepath.Ext(p) == "" {
		p += songstate.Ext
	}
	return p, nil
}

// takeStateFile takes up a state file from anywhere for the set in the
// editor. The file is read and left where it is: ^S keeps the set's own
// copy beside it.
func (a *App) takeStateFile(typed string) {
	if typed == "" {
		return
	}
	p, err := a.statePathTyped(typed)
	var st *songstate.State
	if err == nil {
		st, err = songstate.Read(p)
	}
	if errors.Is(err, os.ErrNotExist) {
		a.say("there is no state file "+shortPath(p), true)
		return
	}
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	left := a.useState(st, opened)
	a.say(a.setName+" has the state of "+shortPath(p)+leftOut(left)+" — ^S keeps a copy beside the set", false)
}

// openStateFile (the Sets page's o) opens a state file and the set it
// belongs to: the one of the same name beside it. A state file
// holds no music, so without its set nothing is opened.
func (a *App) openStateFile(typed string) {
	if typed == "" {
		return
	}
	p, err := filepath.Abs(paths.Expand(typed))
	if err == nil && filepath.Ext(p) == "" {
		p += songstate.Ext
	}
	var st *songstate.State
	if err == nil {
		st, err = songstate.Read(p)
	}
	if errors.Is(err, os.ErrNotExist) {
		a.say("there is no state file "+shortPath(p), true)
		return
	}
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	setFile := songstate.SetPath(p)
	text, err := readSetFile(setFile)
	if err == nil && a.toLoad(setFile, func() { a.openStateFile(typed) }) {
		return
	}
	if err == nil {
		if err := a.speak(setFile); err != nil {
			a.say(filepath.Base(setFile)+" was not opened: "+err.Error(), true)
			return
		}
	}
	if err != nil {
		a.say(shortPath(p)+" is there, but its set "+filepath.Base(setFile)+" is not beside it ("+err.Error()+"). A state file holds no music, so nothing was opened", true)
		return
	}
	a.putSet(setFile, text)
	left := a.useState(st, opened)
	a.knowState(setFile, st)
	a.say("opened "+a.setName+" and its state"+a.formerNames()+leftOut(left)+a.toRun(), false)
	a.gotoPage(pagePlay)
}

// toggleAskState (the Sets page's s) turns the question about a set with
// no state file on and off.
func (a *App) toggleAskState() {
	a.cfg.AskState = !a.cfg.AskState
	a.saveConfig()
	if a.cfg.AskState {
		a.say("a set opened with no state file is asked about", false)
	} else {
		a.say("a set opened with no state file is not asked about", false)
	}
}

// forgetState removes what is kept beside the set at setPath, with it.
func forgetState(setPath string) {
	os.Remove(songstate.Path(setPath))
	os.Remove(plughost.SavedPath(setPath))
}
