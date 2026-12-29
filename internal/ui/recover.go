package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/CurtisD4q/min-base/recovery"
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// codeKind is what susynth's recovery copies are called.
const codeKind = "susynth.code"

// keptCode is the editor's unsaved code in a recovery copy.
type keptCode struct {
	Text string `json:"text"`
	Set  string `json:"set,omitempty"`
	File string `json:"file,omitempty"` // the set's file, where it has one
}

// recovery keeps a copy of the editor's unsaved code, so a crash or a
// closed terminal does not lose it, unless o says not to.
func (a *App) recovery(o Options) *mint.Recovery {
	if o.NoRecovery {
		return nil
	}
	open := func() (*recovery.Store, error) { return recovery.Open("susynth", "") }
	if dir := paths.RecoveryDir(); dir != "" {
		open = func() (*recovery.Store, error) { return recovery.OpenDir(dir, "susynth", "") }
	}
	store, err := open()
	if err != nil {
		a.say("recovery copies are off: "+withoutPath(err), true)
		return nil
	}
	return &mint.Recovery{
		Store:   store,
		Work:    &mint.Work{Snapshot: a.snapshotCode},
		Restore: map[string]func(recovery.Copy) (*mint.Screen, error){codeKind: a.restoreCode},
	}
}

// sayAskedFirst says that a set given on the command line, which is opened once its
// language is ready, waits for the question about unsaved work: nothing else goes on
// while that is on the screen.
func (a *App) sayAskedFirst() {
	if a.rec == nil || a.loading == "" {
		return
	}
	if found, _ := a.rec.Store.List(); len(found) > 0 {
		a.say(a.loading+" opens once you have answered the question about unsaved work", false)
	}
}

// snapshotCode is the editor's code, and whether it has unsaved changes.
func (a *App) snapshotCode() (recovery.Copy, bool) {
	if a.tookBack != "" && !a.dirty { // saved so soon that Mint has kept no copy of its own to take away
		os.Remove(a.tookBack)
		a.tookBack = ""
	}
	b, _ := json.Marshal(keptCode{Text: a.ed.Text(), Set: a.setName, File: ownPath(a.setFile)})
	title := "the editor"
	if a.setName != "" {
		title = "the set " + a.setName
	}
	return recovery.Copy{Kind: codeKind, Title: title, Work: b}, a.dirty
}

// copyFile is the file of the recovery copy that holds work, "" where there is none.
func (a *App) copyFile(work []byte) string {
	if a.rec == nil {
		return ""
	}
	files, _ := filepath.Glob(filepath.Join(a.rec.Store.Dir, "*.json"))
	for _, file := range files {
		var c recovery.Copy
		if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &c) == nil && bytes.Equal(c.Work, work) {
			return file
		}
	}
	return ""
}

// ownPath is the whole path of a set's file; "" where it has none.
func ownPath(file string) string {
	if file == "" {
		return ""
	}
	return absOf(file)
}

// restoreCode puts recovered code back in the editor, unsaved.
func (a *App) restoreCode(c recovery.Copy) (*mint.Screen, error) {
	var k keptCode
	if err := json.Unmarshal(c.Work, &k); err != nil {
		return nil, errors.New("the copy is damaged: " + err.Error())
	}
	file := k.File
	if file == "" {
		file = chosen.SetFile(k.Set) // a copy an older susynth kept
	}
	if err := a.speak(file); err != nil {
		_ = a.speakIn(nil) // its text is worth having all the same
	}
	a.ed.SetText(k.Text)
	a.lineSnap = a.ed.Lines()
	a.lineEdits, a.runEpoch = nil, nil
	a.setName, a.dirty = k.Set, true
	a.tookBack = a.copyFile(c.Work)
	// the copy is of the set it names: a file opened beside it (one named
	// when the program was started) is not its file
	switch {
	case k.File != "" && absOf(a.setFile) != k.File:
		a.setFile = k.File // ^S saves it where it came from
		text, _ := readSetFile(k.File)
		a.markSetOnDisk(text)
		a.loadSound(false)
	case k.File == "" && a.setFile != "" && chosen.SetName(a.setFile) != k.Set:
		a.setFile = ""
		a.loadSound(false)
	}
	a.whichSet(a.setFile, k.Text)
	a.errs, a.marks = nil, map[int]bool{}
	a.say("recovered code that was not saved — ^S saves it", false)
	return nil, nil
}
