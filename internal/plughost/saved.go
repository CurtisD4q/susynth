package plughost

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/CurtisD4q/pmin-base/safefile"
)

// A set's plug-in sounds are kept in a file beside it: song.rb has
// song.plugins.json. It holds each plug-in's own saved state, so a sound
// shaped by hand (or one a plug-in has no preset for) comes back with the
// set.

// SavedPath is where the plug-in sounds of the set at setPath are kept.
func SavedPath(setPath string) string {
	return strings.TrimSuffix(setPath, ".rb") + ".plugins.json"
}

type savedFile struct {
	Version int              `json:"version"`
	Plugins map[string]Saved `json:"plugins"`
}

// ReadSaved reads the sounds kept with a set; none is not an error.
func ReadSaved(setPath string) (map[string]Saved, error) {
	b, err := os.ReadFile(SavedPath(setPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f savedFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, errors.New(SavedPath(setPath) + ": " + err.Error())
	}
	return f.Plugins, nil
}

// WriteSaved keeps sounds with a set. With none, the file is removed.
func WriteSaved(setPath string, saved map[string]Saved) error {
	if len(saved) == 0 {
		err := os.Remove(SavedPath(setPath))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	b, err := json.MarshalIndent(savedFile{Version: 1, Plugins: saved}, "", " ")
	if err != nil {
		return err
	}
	return safefile.WriteString(SavedPath(setPath), string(b)+"\n", 0o644)
}
