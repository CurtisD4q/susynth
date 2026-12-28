package songstate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/CurtisD4q/susynth/internal/dirlock"
	"github.com/CurtisD4q/susynth/internal/engine"
)

// Two susynths may have the same set open, and each writes its whole state
// when it saves. Known is what one needs to tell what it changed from what
// the other did.
type Known struct {
	path       string            // the state file it is of
	mine, file map[string]string // the parts, as here and as in the file
}

// parts are what a state holds that somebody made, by what a person calls
// them. The cursor, the history of the editing and the list of what the
// song uses are the last to save's.
var parts = []string{"mix", "kept mixes", "settings", "plug-in sounds", "favourite controls"}

// Know notes a state when its set is opened: as it is here, and as the
// file at path has it (nil: there is none).
func Know(path string, mine, file *State) Known {
	return Known{path: path, mine: mine.parts(), file: file.parts()}
}

// Theirs is what came of another susynth's saving of the state.
type Theirs struct {
	Left    []string // the parts it changed and this one did not: they stay as it has them
	Clashed []string // the parts both changed: this one's are saved
	Kept    string   // the file its state is kept in, when any clashed
	Unread  string   // the file a state that could not be read is kept in
}

// Save writes the state to path, as Write does, but for what another
// susynth has saved there since: a part it changed, and this one did not,
// stays; where both changed one, this one's is saved, and the other's
// state is kept beside it. So is a state that is there and cannot be read:
// a later susynth's, or one with a mistake in it. A set saved under another
// name than it was opened by has nobody else's changes to look for.
func (k *Known) Save(s *State, path string) (Theirs, error) {
	defer dirlock.Brief(filepath.Dir(path))()
	var t Theirs
	mine := s.parts()
	there, err := Read(path)
	if err != nil {
		there = nil
		if !errors.Is(err, os.ErrNotExist) {
			if t.Unread, err = KeepAside(path, Ext); err != nil {
				return Theirs{}, fmt.Errorf("the one there could not be read, nor kept: %w", err)
			}
		}
	}
	now := there.parts()
	out := *s
	seen := map[string]string{}
	for _, p := range parts {
		seen[p] = mine[p]
		if k.path != path || there == nil || now[p] == k.file[p] || now[p] == mine[p] {
			continue
		}
		if mine[p] == k.mine[p] {
			out.take(p, there)
			seen[p] = k.file[p] // still theirs the next time
			t.Left = append(t.Left, p)
		} else {
			t.Clashed = append(t.Clashed, p)
		}
	}
	if len(t.Clashed) > 0 {
		if t.Kept, err = KeepAside(path, Ext); err != nil {
			return Theirs{}, fmt.Errorf("another susynth had saved its own, and that could not be kept: %w", err)
		}
	}
	if err := out.Write(path); err != nil {
		if was := t.Kept + t.Unread; was != "" { // never both
			dropCopy(was, path)
		}
		return Theirs{}, err
	}
	*k = Known{path: path, mine: mine, file: seen}
	return t, nil
}

// dropCopy takes away the copy of the state at path that was made before a
// save that failed, where that state is still there as it was. A save can
// fail after the new state has taken its place: the copy is then the only one.
func dropCopy(kept, path string) {
	was, err := os.ReadFile(kept)
	if err != nil {
		return
	}
	if now, err := os.ReadFile(path); err == nil && bytes.Equal(now, was) {
		os.Remove(kept)
	}
}

// KeepAside copies the file at path, whose name ends in ext, to a name of
// its own beside it: song.before.state, song.before-2.state.
func KeepAside(path, ext string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	base := strings.TrimSuffix(path, ext) + ".before"
	for n, to := 2, base+ext; ; n++ {
		f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) && n < 1000 {
			to = fmt.Sprintf("%s-%d%s", base, n, ext)
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(to)
		}
		return to, err
	}
}

// take takes one part of another state.
func (s *State) take(part string, from *State) {
	switch part {
	case "mix":
		s.Mix = from.Mix
	case "kept mixes":
		s.Snapshots = from.Snapshots
	case "settings":
		s.Settings = from.Settings
	case "plug-in sounds":
		s.Plugins = from.Plugins
	case "favourite controls":
		s.Favourites = from.Favourites
	}
}

// parts are the state's, each as text to compare: "" for one it does not
// have. A track that is as every track begins is as good as not there.
func (s *State) parts() map[string]string {
	if s == nil {
		return map[string]string{}
	}
	text := func(v any) string {
		b, _ := json.Marshal(v)
		if t := string(b); t != "null" && t != "{}" {
			return t
		}
		return ""
	}
	var mix *Mix
	if s.Mix != nil {
		mix = &Mix{Master: s.Mix.Master, Tracks: map[string]engine.TrackMix{}}
		for name, t := range s.Mix.Tracks {
			if t != (engine.TrackMix{Level: 1}) {
				mix.Tracks[name] = t
			}
		}
	}
	return map[string]string{"mix": text(mix), "kept mixes": text(s.Snapshots), "settings": text(s.Settings),
		"plug-in sounds": text(s.Plugins), "favourite controls": text(s.Favourites)}
}
