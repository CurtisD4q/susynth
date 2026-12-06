package plughost

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"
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
	// Favourites are each plug-in's favourite controls, by name: the
	// Plug-ins page shows them first.
	Favourites map[string][]string `json:"favourites,omitempty"`
}

// ReadSaved reads the sounds kept with a set; none is not an error.
func ReadSaved(setPath string) (map[string]Saved, error) {
	f, err := readSavedFile(setPath)
	return f.Plugins, err
}

// ReadFavourites reads the favourite controls kept with a set.
func ReadFavourites(setPath string) (map[string][]string, error) {
	f, err := readSavedFile(setPath)
	return f.Favourites, err
}

func readSavedFile(setPath string) (savedFile, error) {
	b, err := os.ReadFile(SavedPath(setPath))
	if errors.Is(err, os.ErrNotExist) {
		return savedFile{}, nil
	}
	if err != nil {
		return savedFile{}, err
	}
	var f savedFile
	if err := json.Unmarshal(b, &f); err != nil {
		return savedFile{}, errors.New(SavedPath(setPath) + ": " + err.Error())
	}
	return f, nil
}

// WriteSaved keeps sounds with a set. With none, the file is removed.
func WriteSaved(setPath string, saved map[string]Saved) error {
	return WriteSet(setPath, saved, nil)
}

// WriteSet keeps sounds and favourite controls with a set. With neither,
// the file is removed.
func WriteSet(setPath string, saved map[string]Saved, favs map[string][]string) error {
	for k, v := range favs {
		if len(v) == 0 {
			delete(favs, k)
		}
	}
	if len(saved) == 0 && len(favs) == 0 {
		err := os.Remove(SavedPath(setPath))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	b, err := json.MarshalIndent(savedFile{Version: 1, Plugins: saved, Favourites: favs}, "", " ")
	if err != nil {
		return err
	}
	return safefile.WriteString(SavedPath(setPath), string(b)+"\n", 0o644)
}
