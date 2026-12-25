package songpack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// tree is every file under root and what is in it.
func tree(t testing.TB, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// FuzzUnpack: whatever names a stranger gives the files of a pack, and a
// list that is right about them, unpacking it writes only in the three
// folders it is given, and every file that was in them is as it was.
func FuzzUnpack(f *testing.F) {
	for _, name := range []string{
		"samples/kick.wav", "samples/a/b.wav", "samples/../x.wav", "samples/a/../../x.wav", "/samples/x.wav", `samples\..\x.wav`,
		"samples/.x.wav", "samples/..wav", "samples/a/.wav", "samples/x.wav/", "library/presets/a", "library/presets/..", "library/states/a/b",
		"library/presets/a/../../../x", "library/x/y", "s.state", "s.sound", "../s.sound", "S.GLICOL", "samples/kick.WAV", "samples/C:/x.wav", "samples/a//b.wav", "",
	} {
		f.Add(name, "s", "text", false)
	}
	f.Add("samples/kick.wav", "../s", "x", false)
	f.Add("samples/link.wav", "s", "/etc/passwd", true)
	f.Fuzz(func(t *testing.T, name, set, text string, link bool) {
		root := t.TempDir()
		sets, samples, library := filepath.Join(root, "in", "sets"), filepath.Join(root, "in", "samples"), filepath.Join(root, "in", "library")
		for p, b := range map[string]string{
			filepath.Join(root, "secret"): "mine", filepath.Join(root, "in", "x.wav"): "mine", filepath.Join(sets, "s.glicol"): "mine", filepath.Join(sets, "s.state"): "mine",
			filepath.Join(samples, "kick.wav"): "mine", filepath.Join(library, "presets", "a"): "mine",
		} {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(b), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		before := tree(t, root)

		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		m := Manifest{Version: 1, Set: set}
		add := func(name, text string, link bool) {
			h := &zip.FileHeader{Name: name, Method: zip.Deflate}
			if link {
				h.SetMode(fs.ModeSymlink | 0o777)
			}
			if w, err := z.CreateHeader(h); err == nil {
				w.Write([]byte(text))
			}
			sum := sha256.Sum256([]byte(text))
			m.Files = append(m.Files, File{Name: name, Bytes: int64(len(text)), SHA256: hex.EncodeToString(sum[:])})
		}
		add(set+".glicol", "o: sin 1", false)
		add(name, text, link)
		list, _ := json.Marshal(m)
		if w, err := z.Create(listName); err == nil {
			w.Write(list)
		}
		z.Close()
		file := filepath.Join(t.TempDir(), "x"+Ext)
		if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := Open(file)
		if err != nil {
			return
		}
		if link {
			t.Fatalf("a pack with a link in it (%q) is opened", name)
		}
		_, _, _ = p.UnpackLibrary(library)
		_, _ = p.Unpack(sets, samples)
		after := tree(t, root)
		for p, was := range before {
			if after[p] != was {
				t.Errorf("%q changed %s", name, p)
			}
		}
		for p := range after {
			_, was := before[p]
			ok := false
			for _, dir := range []string{"sets", "samples", "library"} {
				if rel, err := filepath.Rel(filepath.Join("in", dir), p); err == nil && filepath.IsLocal(rel) {
					ok = true
				}
			}
			if !was && !ok {
				t.Errorf("%q was written at %s", name, p)
			}
		}
	})
}
