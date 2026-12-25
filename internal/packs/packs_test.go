package packs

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
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	z.Close()
	return b.Bytes()
}

func TestInstall(t *testing.T) {
	data := archive(t, map[string]string{
		"repo-main/LICENSE":                          "CC0 text",
		"repo-main/README.md":                        "not a sample",
		"repo-main/bd/BD0000.WAV":                    "kick",
		"repo-main/bd/BD0010.wav":                    "kick 2",
		"repo-main/Strings/Cello Section/sus/C2.wav": "cello",
		"repo-main/Brass/Horn Section/sus/C2.wav":    "horn",
		"repo-main/top.flac":                         "loose",
		"repo-main/../../escape.wav":                 "must stay inside",
	})
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/tidalcycles/sounds-tr808-fischer/zip/HEAD" {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	old := BaseURL
	BaseURL = srv.URL + "/"
	defer func() { BaseURL = old }()

	dir := t.TempDir()
	p, _ := Find("TR808")
	res, err := Install(context.Background(), p, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 5 || res.Banks != 4 { // the escaping entry is skipped
		t.Errorf("%+v", res)
	}
	for _, f := range []string{"tr808_bd/bd0000.wav", "tr808_bd/bd0010.wav", "tr808_cello_section_sus/c2.wav",
		"tr808_horn_section_sus/c2.wav", "tr808/top.flac"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	found := false
	filepath.Walk(filepath.Dir(dir), func(path string, _ os.FileInfo, _ error) error {
		found = found || strings.HasSuffix(path, "escape.wav") && !strings.HasPrefix(path, dir)
		return nil
	})
	if found {
		t.Error("an archive path escaped the samples folder")
	}
	lic, _ := os.ReadFile(res.Licence)
	if !strings.Contains(string(lic), "CC0 text") || !strings.Contains(string(lic), "has not been confirmed") {
		t.Errorf("licence file: %q", lic)
	}
	// again: finishes or repeats without harm
	if res2, err := Install(context.Background(), p, dir, nil); err != nil || res2.Files != res.Files {
		t.Errorf("second install %+v %v", res2, err)
	}
	q, _ := Find("vcsl")
	if _, err := Install(context.Background(), q, dir, nil); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a failed download should say so: %v", err)
	}
}

func TestBankNames(t *testing.T) {
	n := newNamer("vsco")
	long := "Percussion/A Very Long Folder Name Indeed/Another Long One Here/x.wav"
	b1, _ := n.place(long)
	b2, _ := n.place("Other/A Very Long Folder Name Indeed/Another Long One Here/y.wav")
	if len(b1) > 31 || len(b2) > 31 || b1 == b2 {
		t.Errorf("%q %q", b1, b2)
	}
	_, f1 := n.place("Kit/Snare.WAV")
	_, f2 := n.place("Kit/snare.wav")
	if f1 == f2 {
		t.Errorf("two files with one name: %q", f1)
	}
}

// Two susynths that install one pack at the same time both end with all of
// its files.
func TestTwoInstallOneAtOnce(t *testing.T) {
	files := map[string]string{"repo-main/LICENSE": "CC0 text"}
	for i := range 400 {
		files[fmt.Sprintf("repo-main/bd/%d.wav", i)] = strings.Repeat(fmt.Sprint(i, " "), 2000)
	}
	zipped := archive(t, files)
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write(zipped)
	}))
	defer srv.Close()
	old := BaseURL
	BaseURL = srv.URL + "/"
	defer func() { BaseURL = old }()
	p, _ := Find("tr808")
	for range 10 {
		dir := t.TempDir()
		asked.Store(0)
		var errs [2]error
		var res [2]Result
		var wg sync.WaitGroup
		for k := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res[k], errs[k] = Install(context.Background(), p, dir, nil)
			}()
		}
		wg.Wait()
		wrong := 0
		for name, body := range files {
			if strings.HasSuffix(name, ".wav") {
				if b, _ := os.ReadFile(filepath.Join(dir, "tr808_bd", filepath.Base(name))); string(b) != body {
					wrong++
				}
			}
		}
		parts, _ := filepath.Glob(filepath.Join(dir, "*", "*.part"))
		if errs != [2]error{} || wrong > 0 || len(parts) > 0 {
			t.Fatalf("they said %v; %d of 400 files are missing or wrong; left: %v", errs, wrong, parts)
		}
		if asked.Load() != 1 || res[0].Other == res[1].Other || res[0].Files+res[1].Files != 400 {
			t.Fatalf("downloaded %d times: %+v", asked.Load(), res)
		}
	}
}
