package modules

import (
	"os"
	"path/filepath"
	"testing"
)

// Whatever module.json holds, reading the module neither falls over nor
// gives a module whose name is not a folder's name or whose files are not
// plain names.
func FuzzRead(f *testing.F) {
	f.Add([]byte(`{"susynth":1,"name":"taps","kind":"language","version":"1","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`))
	f.Add([]byte(`{"susynth":1,"name":"fx","kind":"effects","version":"1","files":{"helper-linux-amd64":{"name":"h","sha256":"` + sum("H") + `"}}}`))
	f.Add([]byte(`{"susynth":1,"name":"../x","kind":"language","version":"1","extensions":[".a"],"files":{"reader":{"name":"../../etc/passwd"}}}`))
	f.Add([]byte(`{`))
	dir := f.TempDir()
	os.WriteFile(filepath.Join(dir, "reader.wasm"), []byte("\x00asmR"), 0o644)
	os.WriteFile(filepath.Join(dir, "h"), []byte("H"), 0o644)
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, ManifestFile), data, 0o644); err != nil {
			t.Skip()
		}
		m, err := Read(dir)
		if err != nil {
			return
		}
		if !GoodName(m.Name) {
			t.Errorf("a module called %q is read", m.Name)
		}
		for role, file := range m.Files {
			if file.Name != filepath.Base(file.Name) || file.Name == "." || file.Name == ".." {
				t.Errorf("%s is the file %q", role, file.Name)
			}
		}
	})
}
