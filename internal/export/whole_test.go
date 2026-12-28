package export

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A file that is there is written over once the new one is whole, and not
// before: a render that stops half way, and one that is not kept, leave it
// as it was, with nothing left beside it.
func TestAFileThatIsThereStaysUntilTheNewOneIsWhole(t *testing.T) {
	block := make([]float32, 2*4800)
	for _, ext := range []string{".wav", ".flac", ".mp3"} {
		if _, _, ok := MP3Tool(); ext == ".mp3" && !ok {
			continue
		}
		dir := t.TempDir()
		path := filepath.Join(dir, "song"+ext)
		if err := os.WriteFile(path, []byte("the old song"), 0o640); err != nil {
			t.Fatal(err)
		}
		whole := func(what, want string) {
			t.Helper()
			if b, _ := os.ReadFile(path); string(b) != want {
				t.Errorf("%s: %s: the file is %d bytes, and is not what it was", ext, what, len(b))
			}
			if es, _ := os.ReadDir(dir); len(es) != 1 {
				t.Errorf("%s: %s: %d files are there, and one was", ext, what, len(es))
			}
		}
		for _, target := range []*Target{nil, {LUFS: -14, PeakDB: -1}} {
			stop := errors.New("stopped")
			if _, err := WriteTagged(context.Background(), path, target, Tags{}, func(write func([]float32) error) error {
				for range 200 {
					if err := write(block); err != nil {
						return err
					}
				}
				b, _ := os.ReadFile(path)
				if string(b) != "the old song" {
					t.Errorf("%s: the old file is gone before the new one is whole", ext)
				}
				return stop
			}); !errors.Is(err, stop) {
				t.Fatalf("%s: %v", ext, err)
			}
			whole("a render that stopped", "the old song")
		}
		w, err := Create(path)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(block)
		w.Discard()
		whole("a render not kept", "the old song")

		if _, err := WriteTagged(context.Background(), path, nil, Tags{}, func(write func([]float32) error) error { return write(block) }); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(path); len(b) < 40 || strings.HasPrefix(string(b), "the old") {
			t.Errorf("%s: a render that was whole is not there: %d bytes", ext, len(b))
		}
		if st, _ := os.Stat(path); st.Mode().Perm() != 0o640 {
			t.Errorf("%s: the file's permissions are %v, and were 0640", ext, st.Mode().Perm())
		}
	}
}

// A link stays a link, and what is no file (a device) is written to and
// not replaced.
func TestALinkAndADeviceAreNotReplaced(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.wav"), filepath.Join(dir, "link.wav")
	os.WriteFile(real, []byte("old"), 0o644)
	if err := os.Symlink("real.wav", link); err != nil {
		t.Skip(err)
	}
	write := func(path string) {
		t.Helper()
		if _, err := WriteTagged(context.Background(), path, nil, Tags{}, func(w func([]float32) error) error { return w(make([]float32, 960)) }); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	write(link)
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link is a file now")
	}
	if b, _ := os.ReadFile(real); len(b) < 40 {
		t.Error("the file the link names was not written")
	}
	if _, err := os.Stat("/dev/null"); err != nil {
		t.Skip("no /dev/null")
	}
	dev := filepath.Join(dir, "null.flac")
	os.Symlink("/dev/null", dev)
	if w, err := Create(dev); err == nil { // it may not take the file's shape: it must only stay
		w.Write(make([]float32, 960))
		w.Close()
	}
	if st, err := os.Stat("/dev/null"); err != nil || st.Mode().IsRegular() {
		t.Fatal("the device was replaced")
	}
}
