package songstate

import (
	"os"
	"path/filepath"
	"testing"
)

// A state that cannot be read is kept beside the one that is saved in its
// place, and never over one kept before.
func TestAStateThatCannotBeReadIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "z.state")
	k := Know(path, &State{}, nil)
	for i, c := range []struct{ text, kept string }{
		{`{"version": 99, "mix": {}}`, "z.before.state"},
		{`{"version": 1, "mix": {`, "z.before-2.state"},
	} {
		if err := os.WriteFile(path, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := k.Save(&State{Settings: &Settings{BPM: 90}}, path)
		if err != nil || filepath.Base(got.Unread) != c.kept {
			t.Fatalf("%d: kept %q, %v", i, got.Unread, err)
		}
		if b, err := os.ReadFile(got.Unread); err != nil || string(b) != c.text {
			t.Errorf("%d: what was kept: %q %v", i, b, err)
		}
		if s, err := Read(path); err != nil || s.Settings.BPM != 90 {
			t.Errorf("%d: saved: %+v %v", i, s, err)
		}
	}
	if got, err := k.Save(&State{}, path); err != nil || got.Unread != "" {
		t.Errorf("one that can be read: kept %q, %v", got.Unread, err)
	}
	// one that cannot be kept is not written over
	os.Remove(path)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Save(&State{}, path); err == nil {
		t.Error("saved over what could not be kept")
	}
}
