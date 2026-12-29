// Package songstate keeps what belongs to a song and is not its code: the
// mix, the plug-ins' sounds, the settings it was made with, where its
// author was looking and what they could undo. It is a file beside the set,
// song.glicol has song.state, so the set itself stays plain Glicol that
// plays anywhere; without its state file a set still plays, at the mix
// and settings the program has.
package songstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/plughost"
)

// Version is the form of the file this program writes. A file of a later
// form is not read: its program knew things this one does not.
const Version = 1

// Ext ends a state file's name.
const Ext = ".state"

// maxBytes is the largest state file read.
const maxBytes = 32 << 20

// MaxUndoBytes is how much text the undo history kept in a file may hold,
// the newest steps first to be kept.
const MaxUndoBytes = 1 << 20

// State is what a state file holds. A part that is nil was not saved, and
// is left as the program has it when the state is opened.
type State struct {
	Version int `json:"version"`
	// Set is the name of the set's file it was saved beside, and TextHash
	// the hash (Hash) of the set's text then: what is true only of that
	// text (the cursor, the undo history) is given only to that text.
	Set      string    `json:"set"`
	TextHash string    `json:"text_sha256"`
	Saved    time.Time `json:"saved,omitzero"`

	Mix *Mix `json:"mix,omitempty"`
	// Snapshots are mixes kept by name to go back to (the Mixer's k and g).
	Snapshots map[string]engine.MixSnapshot `json:"snapshots,omitempty"`
	Settings  *Settings                     `json:"settings,omitempty"`
	View      *View                         `json:"view,omitempty"`
	// Plugins are each plug-in's own saved state, and Favourites each one's
	// favourite controls, by the plug-in's name.
	Plugins    map[string]plughost.Saved `json:"plugins,omitempty"`
	Favourites map[string][]string       `json:"favourites,omitempty"`
	// Uses is what the song plays that is not in the set or the program:
	// for whoever has the files to know what else to have.
	Uses *Uses `json:"uses,omitempty"`
	// Undo and Redo are the editor's history, the oldest step first.
	Undo []Edit `json:"undo,omitempty"`
	Redo []Edit `json:"redo,omitempty"`
}

// Uses lists what a song plays from outside itself: the samples it names
// that are files in the samples folder, its plug-ins and its SFZ
// instruments, each by the name the set gives it.
type Uses struct {
	Samples []string `json:"samples,omitempty"`
	Plugins []string `json:"plugins,omitempty"`
	SFZ     []string `json:"sfz,omitempty"`
}

// Mix is the master mixer and where each track begins.
type Mix struct {
	// Master is the master mixer by its controls' names (engine.MixerSet):
	// volume, drive, hpf, lpf, mono, swap, limiter.
	Master engine.MixerSet            `json:"master,omitempty"`
	Tracks map[string]engine.TrackMix `json:"tracks,omitempty"`
}

// Settings are the settings a song is played with.
type Settings struct {
	BPM      float64 `json:"bpm,omitempty"`       // the tempo, for a set that names none
	ChangeOn string  `json:"change_on,omitempty"` // a change is heard on the next bar, or now
}

// View is where the author was looking.
type View struct {
	Row      int    `json:"row"`
	Col      int    `json:"col"`
	Top      int    `json:"top"`
	Left     int    `json:"left"`
	Side     string `json:"side,omitempty"` // the pane beside the code
	CodeOnly bool   `json:"code_only,omitempty"`
}

// Edit is one step of the editor's history: the text as it was, and the
// cursor.
type Edit struct {
	Text string `json:"text"`
	Row  int    `json:"row"`
	Col  int    `json:"col"`
}

// Path is where the state of the set at setPath is kept: beside it, under
// the same name, or the one it had (chosen.Beside).
func Path(setPath string) string { return chosen.Beside(setPath, Ext) }

// SetPath is the set a state file at statePath belongs to: the one of the
// same name in the same folder.
func SetPath(statePath string) string {
	return chosen.OfKept(strings.TrimSuffix(statePath, filepath.Ext(statePath)))
}

// Hash is the hash of a set's text kept in State.TextHash. Line ends and
// the blank lines at its end do not count.
func Hash(text string) string {
	text = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Read reads a state file. One that is not there is os.ErrNotExist.
func Read(path string) (*State, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", path)
	}
	if st.Size() > maxBytes {
		return nil, fmt.Errorf("%s is %d MB: too big to be a state file", path, st.Size()>>20)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s is not a state file: %w", path, err)
	}
	switch {
	case s.Version < 1:
		return nil, fmt.Errorf("%s is not a state file: it names no version", path)
	case s.Version > Version:
		return nil, fmt.Errorf("%s was written by a later susynth (its form is %d, this program reads up to %d)", path, s.Version, Version)
	}
	return &s, nil
}

// Write writes the state to path, whole or not at all.
func (s *State) Write(path string) error {
	b, err := s.Bytes()
	if err != nil {
		return err
	}
	return safefile.Write(path, b, 0o644)
}

// Bytes is the state as its file has it.
func (s *State) Bytes() ([]byte, error) {
	s.Version = Version
	s.Undo, s.Redo = TrimHistory(s.Undo, s.Redo, MaxUndoBytes)
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// TrimHistory keeps the newest steps of an editor's history whose text
// fits in limit bytes: the newest of undo are its last, and redo is kept
// only whole.
func TrimHistory(undo, redo []Edit, limit int) ([]Edit, []Edit) {
	size := 0
	for _, e := range redo {
		size += len(e.Text)
	}
	if size > limit {
		redo, size = nil, 0
	}
	keep := len(undo)
	for keep > 0 && size+len(undo[keep-1].Text) <= limit {
		keep--
		size += len(undo[keep].Text)
	}
	return undo[keep:], redo
}

// Plugins are the plug-in sounds and favourite controls kept with the set
// at setPath: those of its state file, or else of the song.plugins.json
// that earlier versions kept beside a set. None is not an error.
func Plugins(setPath string) (map[string]plughost.Saved, map[string][]string, error) {
	s, err := Read(Path(setPath))
	if err == nil && (s.Plugins != nil || s.Favourites != nil) {
		return s.Plugins, s.Favourites, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	saved, err := plughost.ReadSaved(setPath)
	if err != nil {
		return nil, nil, err
	}
	favs, _ := plughost.ReadFavourites(setPath)
	return saved, favs, nil
}

// StartMix is the mix a render of the set at setPath begins from: its
// state file's, if it has one with a mix.
func StartMix(setPath string) (*Mix, error) {
	s, err := Read(Path(setPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.Mix, nil
}

// Snapshots are the mixes kept by name in the state beside the set at
// setPath, nil when it has no state or none are kept.
func Snapshots(setPath string) map[string]engine.MixSnapshot {
	s, err := Read(Path(setPath))
	if err != nil {
		return nil
	}
	return s.Snapshots
}

// Apply gives the engine the mix: the master mixer now, and where each
// track begins when it next starts.
func (m *Mix) Apply(e *engine.Engine) {
	if m == nil {
		e.SetStartMix(nil)
		return
	}
	if len(m.Master) > 0 {
		e.SetMixer(m.Master)
	}
	e.SetStartMix(m.Tracks)
}
