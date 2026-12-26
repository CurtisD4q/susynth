package plughost

import "testing"

func TestSavedPath(t *testing.T) {
	for in, want := range map[string]string{
		"/sets/song.glicol": "/sets/song.plugins.json",
		"song":              "song.file.plugins.json",
		"a.b/song.glicol":   "a.b/song.plugins.json",
	} {
		if got := SavedPath(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
