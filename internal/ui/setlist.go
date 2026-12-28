package ui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/safefile"
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/midi"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// ---- set list (performance mode) -----------------------------------------------------

func (a *App) loadSetlist() {
	a.setlist = nil
	b, err := os.ReadFile(paths.SetlistFile())
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			a.setlist = append(a.setlist, l)
		}
	}
}

func (a *App) saveSetlist() {
	if _, err := paths.Ensure(paths.ConfigDir()); err == nil {
		err = safefile.WriteString(paths.SetlistFile(), strings.Join(a.setlist, "\n")+"\n", 0o644)
		if err != nil {
			a.say("could not save the set list: "+withoutPath(err), true)
		}
	}
}

// freshSetlist takes the set list from its file, where another susynth may
// have changed it: each change is saved as it is made, so the file has all
// of this one's.
func (a *App) freshSetlist() {
	if _, err := os.Stat(paths.SetlistFile()); err != nil {
		return
	}
	live := ""
	if a.live >= 0 && a.live < len(a.setlist) {
		live = a.setlist[a.live]
	}
	was := a.setlist
	a.loadSetlist()
	if live != "" && !slices.Equal(was, a.setlist) {
		a.live = slices.Index(a.setlist, live)
	}
}

// freshAt is freshSetlist, and where the entry that was at i is now: -1
// when it is gone.
func (a *App) freshAt(i int) int {
	if i < 0 || i >= len(a.setlist) {
		return -1
	}
	name, was := a.setlist[i], a.setlist
	if a.freshSetlist(); slices.Equal(was, a.setlist) {
		return i
	}
	return slices.Index(a.setlist, name)
}

func (a *App) addToSetlist(name string) {
	a.freshSetlist()
	a.setlist = append(a.setlist, name)
	a.saveSetlist()
	a.say(fmt.Sprintf("added \"%s\" to the set list (position %d) — press m to open Perform", name, len(a.setlist)), false)
}

func (a *App) removeFromSetlist(i int) {
	if i = a.freshAt(i); i < 0 {
		return
	}
	a.setlist = append(a.setlist[:i], a.setlist[i+1:]...)
	if a.live == i {
		a.live = -1
	} else if a.live > i {
		a.live--
	}
	a.saveSetlist()
}

func (a *App) moveInSetlist(i, d int) int {
	at := a.freshAt(i)
	if at < 0 {
		return max(0, min(i, len(a.setlist)-1))
	}
	i = at
	j := i + d
	if i < 0 || j < 0 || i >= len(a.setlist) || j >= len(a.setlist) {
		return i
	}
	a.setlist[i], a.setlist[j] = a.setlist[j], a.setlist[i]
	switch a.live {
	case i:
		a.live = j
	case j:
		a.live = i
	}
	a.saveSetlist()
	return j
}

// goLive loads set list entry i, stops what is playing and runs the new set.
// Unsaved edits ask first.
func (a *App) goLive(i int) {
	if i < 0 || i >= len(a.setlist) {
		return
	}
	if !a.mayReplaceEditor() {
		return
	}
	name := a.setlist[i]
	if p, err := setTarget(name, true, chosen.Ending); err == nil && a.toLoad(p, func() {
		a.discardUntil = time.Now().Add(time.Minute) // that was asked
		a.goLive(slices.Index(a.setlist, name))
	}) {
		return
	}
	a.loadSetAs(name, performed)
	if a.statusErr {
		return
	}
	if a.unplayed() { // what plays goes on
		return
	}
	a.live = i
	if a.tongue().name == a.seq.Language() { // else what plays goes on until its language is ready
		a.seq.Stop(false)
	}
	a.eval(true)
	if !a.statusErr {
		said := fmt.Sprintf("LIVE %d/%d: %s", i+1, len(a.setlist), name)
		if a.seq.IsReady() && a.seq.Waiting() {
			said += a.w(", when {Lang} is ready")
		}
		a.say(said, false)
	}
}

// mayReplaceEditor checks before another set replaces unsaved code:
// a pop-up off the Play page, and on it a second press within 4 seconds.
func (a *App) mayReplaceEditor() bool {
	if a.dirty && a.page != pagePlay && a.inMint {
		// Off the Play page a pop-up asks; on it nothing covers the code.
		if !mint.Confirm("Unsaved changes", "The editor has changes that are not saved. Discard them and load the other set? (^S saves first.)") {
			return false
		}
	} else if a.dirty && time.Now().After(a.discardUntil) {
		a.discardUntil = time.Now().Add(4 * time.Second)
		a.say("unsaved changes in the editor — repeat to discard them (or ^S first)", true)
		return false
	}
	a.discardUntil = time.Time{}
	return true
}

// liveStep moves to the next (+1) or previous (-1) set in the list.
func (a *App) liveStep(d int) {
	if len(a.setlist) == 0 {
		a.say("the set list is empty — add sets on the Sets page with 'a'", true)
		return
	}
	i := a.live + d
	if a.live < 0 {
		i = 0
		if d < 0 {
			i = len(a.setlist) - 1
		}
	}
	if i < 0 || i >= len(a.setlist) {
		a.say("that is the end of the set list", true)
		return
	}
	a.goLive(i)
}

// ---- MIDI file export ------------------------------------------------------------------

// checked is what the sequencer says code cannot be played for, before it is
// exported. A sound that is not there, or what the code says, is no reason
// not to. In another language than the one it has it is not asked: the
// export finds that out, and does not hold the keys up.
func (a *App) checked(in tongue, code string) []live.Note {
	if in.name != a.seq.Language() {
		return nil
	}
	return slices.DeleteFunc(a.seq.Check(code), func(n live.Note) bool { return n.Kind != "err" && n.Kind != "ask" || n.Warn || n.Absent() != "" })
}

// absentFrom says which samples a set was played without, there being none
// by those names: "" where it had them all.
func absentFrom(ns []live.Note) string {
	var names []string
	for _, n := range ns {
		if s := n.Absent(); s != "" && !slices.Contains(names, `\`+s) {
			names = append(names, `\`+s)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return " · without " + strings.Join(names, ", ") + ": there is no sample of that name here"
}

// exportMIDI (Alt+x) plays the editor's code in a second, silent Glicol for
// the given number of seconds and writes the notes its seqs played as a
// Standard MIDI File in the recordings folder. The music that is playing
// is not interrupted.
func (a *App) exportMIDI(seconds int) {
	if a.unplayed() {
		return
	}
	in := a.tongue()
	if ns := a.checked(in, a.ed.Text()); len(ns) > 0 {
		a.errs = nil
		for _, n := range ns {
			a.errs = append(a.errs, codeErr{Line: n.Line - 1, Text: n.Text})
		}
		a.say(a.w("cannot export: {Lang} refuses the code (see the line marked)"), true)
		return
	}
	code, base := a.ed.Text(), a.seq.Base() // the tempo it is heard at, where it names none
	a.say(fmt.Sprintf("exporting %d seconds of MIDI…", seconds), false)
	go func() {
		msg, isErr := func() (string, bool) {
			e := engine.New()
			played, order, ns, err := live.CollectAt(in.run, e, paths.CacheDir(), base, code, float64(seconds))
			if err != nil {
				return "export failed: " + err.Error(), true
			}
			for _, n := range ns {
				if n.Kind == "err" {
					return "export stopped: " + n.Text, true
				}
			}
			without := absentFrom(ns)
			bpm := e.BPM()
			notes, names, skipped := midi.FromPlayed(played, bpm, order)
			if len(notes) == 0 {
				return a.w("nothing to export: no [[{notes}||{part}]] plays a synth, a drum or a drum sample"), true
			}
			if _, err := paths.Ensure(paths.RecordingsDir()); err != nil {
				return "cannot create folder: " + err.Error(), true
			}
			path := filepath.Join(paths.RecordingsDir(), "set-"+time.Now().Format("20060102-150405")+".mid")
			var smf bytes.Buffer
			set := a.songOf(code)
			err = midi.WriteSMF(&smf, bpm, set.Num, set.Den, names, notes)
			if err == nil {
				err = safefile.Write(path, smf.Bytes(), 0o644)
			}
			if err != nil {
				return "export failed: " + err.Error(), true
			}
			msg := fmt.Sprintf("MIDI → %s (%d notes, %.0f bpm)", path, len(notes), bpm)
			if skipped > 0 {
				msg += fmt.Sprintf(", %d sample hit(s) left out", skipped)
			}
			return msg + without, without != ""
		}()
		a.later(msg, isErr)
	}()
}
