package modules

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// One whose module is replaced while it is used is told of once, and one
// that is only written again, or is put back, is not.
func TestWatch(t *testing.T) {
	defer func(d time.Duration) { watchEvery = d }(watchEvery)
	watchEvery = 0
	dir := filepath.Join(t.TempDir(), "modules")
	has := func(version, reader string) string {
		m := taps()
		m.Version, m.Files = version, map[string]File{"reader": {Name: "reader.wasm", SHA256: sum("\x00asm" + reader)}}
		return write(t, filepath.Join(t.TempDir(), "taps"), m, map[string]string{"reader.wasm": "\x00asm" + reader})
	}
	add := func(version, reader string) Module {
		t.Helper()
		m, err := Add(dir, has(version, reader), true)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	w := NewWatch(add("0.1.0", "ONE"), "reader")
	is := func(when, want string) {
		t.Helper()
		if got := w.Changed(); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
		if got := w.Changed(); got != "" {
			t.Errorf("%s, asked again: %q", when, got)
		}
	}
	is("as it was", "")
	add("0.1.1", "ONE")
	is("the same file, another version", "")
	add("0.2.0", "TWO")
	is("replaced", "to hear taps 0.2.0, close susynth and open it again: 0.1.0 still plays")
	add("0.1.0", "ONE")
	is("put back", "")
	add("0.1.0", "THREE")
	is("built again", "to hear the new taps, close susynth and open it again: the old one still plays")
	w.Again() // it stopped, and was started again
	is("the new one is used", "")
	os.RemoveAll(filepath.Join(dir, "taps"))
	if got := w.Changed(); got != "" {
		t.Errorf("gone for a moment: %q", got)
	}
	is("removed", "the taps module is removed: it is used until you close susynth")
	add("0.3.0", "FOUR")
	is("added again", "to hear taps 0.3.0, close susynth and open it again: 0.1.0 still plays")
}
