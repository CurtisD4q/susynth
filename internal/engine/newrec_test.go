package engine

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Recordings begun in the same second have the same name to begin with:
// each gets a file of its own, and one that is there is not written over.
func TestRecordingsBegunInTheSameSecond(t *testing.T) {
	path := filepath.Join(t.TempDir(), "set-20261225-120000.wav")
	files := make([]string, 6)
	var wg sync.WaitGroup
	for i := range files {
		wg.Add(1)
		go func() { // each is a susynth of its own
			defer wg.Done()
			e := New()
			f, err := e.StartNewRecording(path)
			if err != nil {
				t.Error(err)
				return
			}
			files[i] = f
			n := 256 * (i + 1)
			e.Render(n)
			if _, err := e.StopRecording(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for i, f := range files {
		st, err := os.Stat(f)
		if err != nil || seen[f] || st.Size() != int64(wavHeader+wavBytesPerFrame*256*(i+1)) {
			t.Errorf("%d: %s, again %v: %v %v", i, f, seen[f], st, err)
		}
		seen[f] = true
	}
	if !seen[path] || !seen[filepath.Join(filepath.Dir(path), "set-20261225-120000-2.wav")] {
		t.Errorf("their names: %v", files)
	}
	if _, err := New().StartNewRecording(filepath.Join(filepath.Dir(path), "no", "folder.wav")); err == nil {
		t.Error("recorded into a folder that is not there")
	}
}
