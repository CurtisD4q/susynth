package plughost

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// A set's plug-in sounds were once kept in a file of their own beside it:
// song.glicol had song.plugins.json, with each plug-in's own saved state.
// They are now part of the song's state (package songstate); this file is
// still read, for the sets saved before.

// SavedPath is where the plug-in sounds of the set at setPath are kept.
func SavedPath(setPath string) string {
	return strings.TrimSuffix(setPath, filepath.Ext(setPath)) + ".plugins.json"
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
