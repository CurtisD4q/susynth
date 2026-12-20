package songpack

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzOpen: a pack is a file from someone else. However it is made, Open
// refuses it or gives a pack whose files all have names Unpack may use,
// and never panics.
func FuzzOpen(f *testing.F) {
	s, _ := song(f)
	file := filepath.Join(f.TempDir(), "seed"+Ext)
	if _, err := Write(file, s); err == nil {
		if b, err := os.ReadFile(file); err == nil {
			f.Add(b)
		}
	}
	f.Add([]byte("PK\x05\x06" + string(make([]byte, 18))))
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, b []byte) {
		path := filepath.Join(dir, "x"+Ext)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := Open(path)
		if err != nil {
			return
		}
		for name := range p.files {
			if !filepath.IsLocal(filepath.FromSlash(name)) {
				t.Fatalf("an opened pack holds %q, which is not inside it", name)
			}
		}
	})
}
