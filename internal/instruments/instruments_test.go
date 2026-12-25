package instruments

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
	t.Setenv("SUSYNTH_DATA", t.TempDir())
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

	if _, err := Resolve("toy"); err == nil || !strings.Contains(err.Error(), "susynth instruments install toy") {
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

// Two susynths that install one instrument at the same time both end with
// all of its files, and it is fetched once.
func TestTwoInstallOneAtOnce(t *testing.T) {
	inst := Instrument{Name: "toy", Title: "Toy", Repo: "someone/toy", Commit: "0123456789abcdef0123", File: "toy.sfz"}
	files := map[string]string{"toy-0/toy.sfz": "<region>"}
	for i := range 400 {
		files[fmt.Sprintf("toy-0/Samples/%d.wav", i)] = strings.Repeat(fmt.Sprint(i, " "), 2000)
	}
	zipped := archive(t, files)
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write(zipped)
	}))
	defer srv.Close()
	old := Source
	Source = srv.URL
	defer func() { Source = old }()
	for range 10 {
		t.Setenv("SUSYNTH_DATA", t.TempDir())
		asked.Store(0)
		os.MkdirAll(filepath.Join(Dir(), "someone_other-0123.partial"), 0o755) // one that was killed left these
		os.WriteFile(filepath.Join(Dir(), "fetch-1.zip"), []byte("PK"), 0o600)
		var errs [2]error
		var wg sync.WaitGroup
		for k := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				time.Sleep(time.Duration(k) * 5 * time.Millisecond)
				errs[k] = Install(context.Background(), inst, nil)
			}()
		}
		wg.Wait()
		p, _ := inst.Path()
		wrong := 0
		for name, body := range files {
			if b, _ := os.ReadFile(filepath.Join(filepath.Dir(p), strings.TrimPrefix(name, "toy-0/"))); string(b) != body {
				wrong++
			}
		}
		left, _ := os.ReadDir(Dir())
		if errs != [2]error{} || wrong > 0 || asked.Load() != 1 || len(left) != 1 {
			t.Fatalf("they said %v; %d of %d files are missing or wrong; fetched %d times; %d things in the folder", errs, wrong, len(files), asked.Load(), len(left))
		}
	}
}
