package instruments

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(body))
	}
	w.Close()
	return b.Bytes()
}

// An instrument is fetched as an archive of one commit and unpacked into
// its own folder; its name then stands for its SFZ file. A second install
// fetches nothing.
func TestInstall(t *testing.T) {
	t.Setenv("SUSYNTH_SONICPI_DATA", t.TempDir())
	inst := Instrument{Name: "toy", Title: "Toy Piano", Repo: "someone/toy", Commit: "0123456789abcdef0123", File: "Programs/toy.sfz", Size: "1 KB"}
	Catalogue = append(Catalogue, inst)
	defer func() { Catalogue = Catalogue[:len(Catalogue)-1] }()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.URL.Path != "/someone/toy/zip/0123456789abcdef0123" {
			http.NotFound(w, r)
			return
		}
		w.Write(archive(t, map[string]string{
			"toy-0123456789abcdef0123/Programs/toy.sfz": "<region> sample=../Samples/c4.wav",
			"toy-0123456789abcdef0123/Samples/c4.wav":   "RIFF",
			"toy-0123456789abcdef0123/readme.txt":       "a toy",
		}))
	}))
	defer srv.Close()
	old := Source
	Source = srv.URL
	defer func() { Source = old }()

	if _, err := Resolve("toy"); err == nil || !strings.Contains(err.Error(), "susynth-sonicpi instruments install toy") {
		t.Errorf("before it is installed: %v", err)
	}
	var seen int64
	if err := Install(context.Background(), inst, func(done, total int64) { seen = done }); err != nil {
		t.Fatal(err)
	}
	p, err := Resolve("toy")
	if err != nil || filepath.Base(p) != "toy.sfz" || seen == 0 {
		t.Fatalf("installed: %q %v (progress %d)", p, err, seen)
	}
	if b, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "..", "Samples", "c4.wav")); string(b) != "RIFF" {
		t.Error("the samples should be beside the SFZ file, as in the repository")
	}
	if err := Install(context.Background(), inst, nil); err != nil || asked != 1 {
		t.Errorf("a second install: %v, asked the server %d times", err, asked)
	}
	// a path, or a name that is no instrument's, is left alone
	for _, f := range []string{"~/sounds/toy.sfz", "toy.sfz", "piano/grand", "unknown"} {
		if got, err := Resolve(f); got != f || err != nil {
			t.Errorf("Resolve(%q) = %q, %v", f, got, err)
		}
	}
	if err := Remove(inst); err != nil {
		t.Fatal(err)
	}
	if _, ok := inst.Path(); ok {
		t.Error("removed, but still there")
	}
}

// An archive cannot write outside the instrument's folder.
func TestUnpackStaysInside(t *testing.T) {
	into := filepath.Join(t.TempDir(), "in")
	zr, err := zip.NewReader(bytes.NewReader(archive(t, map[string]string{"top/../../escaped.txt": "out"})), 1<<20)
	if err == nil {
		err = unpack(zr, into)
	}
	if err == nil {
		t.Error("a file that climbs out of the folder was unpacked")
	}
	if _, serr := os.Stat(filepath.Join(filepath.Dir(into), "escaped.txt")); serr == nil {
		t.Error("it was written outside")
	}
}

// Every listed instrument says where it is from, at which commit, and
// under what licence.
func TestCatalogueIsComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, i := range Catalogue {
		if i.Name == "" || seen[i.Name] || len(i.Commit) != 40 || !strings.Contains(i.Repo, "/") || !strings.HasSuffix(i.File, ".sfz") || i.Licence == "" || i.Credit == "" || i.Size == "" {
			t.Errorf("incomplete: %+v", i)
		}
		seen[i.Name] = true
	}
}
