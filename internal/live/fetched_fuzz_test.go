package live

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/susynth/internal/runner"
)

// FuzzKeepFetched: whatever lies in the samples folder under a sample's
// name, and whatever is written down of it, a file that is not still what
// was fetched is the person's, and is as it was when a sample has come.
func FuzzKeepFetched(f *testing.F) {
	for i := range 81 {
		f.Add(uint8(i), uint8(i*7), "kick", i%2 == 0)
	}
	f.Fuzz(func(t *testing.T, there, listed uint8, name string, flac bool) {
		w := runner.Want{Name: name, URL: "https://example.com/new"}
		if _, err := hostOf(w); err != nil {
			return
		}
		data := t.TempDir()
		t.Setenv("SUSYNTH_DATA", data)
		dir := filepath.Join(data, "samples")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		sum := func(b string) string { s := sha256.Sum256([]byte(b)); return hex.EncodeToString(s[:]) }
		mine := map[string]string{}
		for i, end := range []string{".wav", ".flac", ".url", ".WAV", ".ogg", ".wav.url"} {
			file, text := filepath.Join(dir, name+end), "what is in "+end
			if there>>i&1 == 0 {
				continue
			}
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			switch {
			case listed>>i&1 == 0: // not written down
			case there>>6&1 == 0: // written down, and changed since
				if err := setFetched(file, fetched{URL: "https://example.com/old", SHA256: sum("another")}); err != nil {
					t.Fatal(err)
				}
			default: // as it was fetched
				if err := setFetched(file, fetched{URL: "https://example.com/old", SHA256: sum(text)}); err != nil {
					t.Fatal(err)
				}
				continue
			}
			mine[file] = text
		}
		ext := ".wav"
		if flac {
			ext = ".flac"
		}
		err := keepFetched(dir, w, ext, []byte("new"))
		for file, text := range mine {
			if b, _ := os.ReadFile(file); string(b) != text {
				t.Errorf("%s of the person's is %q now", filepath.Base(file), b)
			}
		}
		if err == nil {
			if b, _ := os.ReadFile(filepath.Join(dir, name+ext)); string(b) != "new" {
				t.Errorf("it is said to be kept, and is %q", b)
			}
		}
	})
}
