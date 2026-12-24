// Package modsamples is the samples the added modules bring. A module
// brings samples as one file among its files, listed as "samples": a zip
// archive of FLAC files, each named for its sample (808bd.flac). They are
// read, never run.
package modsamples

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// Role is what a module's archive of samples is listed as among its files.
const Role = "samples"

// The bounds on an archive: how many samples, and how much one holds once
// it is unpacked.
const (
	maxSamples = 4096
	maxSample  = 32 << 20
)

var goodSample = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}\.flac$`)

// Archive is the samples of one zip archive, by name.
type Archive struct {
	files map[string]*zip.File
	names []string
}

// Read reads an archive of samples. A file in it that is not a sample by
// its name (a folder, a note, a path that leads out) is passed over.
func Read(b []byte) (*Archive, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("its samples are not a zip archive: %v", err)
	}
	a := &Archive{files: map[string]*zip.File{}}
	for _, f := range zr.File {
		if !goodSample.MatchString(f.Name) || f.FileInfo().IsDir() || f.UncompressedSize64 > maxSample {
			continue
		}
		name := strings.TrimSuffix(f.Name, ".flac")
		if _, had := a.files[name]; had {
			continue
		}
		if len(a.names) == maxSamples {
			return nil, fmt.Errorf("its archive holds more than %d samples", maxSamples)
		}
		a.files[name] = f
		a.names = append(a.names, name)
	}
	sort.Strings(a.names)
	return a, nil
}

// Names are the samples the archive has, sorted.
func (a *Archive) Names() []string { return append([]string(nil), a.names...) }

// FLAC is the file of the sample called name.
func (a *Archive) FLAC(name string) ([]byte, error) {
	f := a.files[name]
	if f == nil {
		return nil, fmt.Errorf("there is no sample called %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxSample+1))
	if err == nil && len(b) > maxSample {
		err = fmt.Errorf("the sample %s is too large", name)
	}
	return b, err
}

// Modules is the samples of every module a person has added, as one set:
// the archives are read the first time a sample is asked for, and not
// before. A name two modules have is the first module's, by name.
type Modules struct {
	dir func() string

	once     sync.Once
	archives []*Archive
	notes    []string
}

// FromModules is the samples of the modules in the folder dir gives.
func FromModules(dir func() string) *Modules { return &Modules{dir: dir} }

func (m *Modules) open() {
	m.once.Do(func() {
		for _, f := range modules.List(m.dir()) {
			file, has := f.Files[Role]
			if !has {
				continue
			}
			if f.Err != nil {
				m.notes = append(m.notes, "the "+f.Name+" module: "+f.Err.Error())
				continue
			}
			// read again as its samples are taken: the archive is the one
			// its manifest names, where it gives a sha256
			if _, err := modules.Read(f.Dir); err != nil {
				m.notes = append(m.notes, "the "+f.Name+" module: "+err.Error())
				continue
			}
			b, err := os.ReadFile(filepath.Join(f.Dir, file.Name))
			if err == nil {
				var a *Archive
				if a, err = Read(b); err == nil {
					m.archives = append(m.archives, a)
					continue
				}
			}
			m.notes = append(m.notes, "the "+f.Name+" module: "+err.Error())
		}
	})
}

// Notes are what was wrong with a module's samples when they were read.
func (m *Modules) Notes() []string {
	m.open()
	return append([]string(nil), m.notes...)
}

// Names are the samples the modules have, sorted, each once.
func (m *Modules) Names() []string {
	m.open()
	seen := map[string]bool{}
	var out []string
	for _, a := range m.archives {
		for _, n := range a.names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

// FLAC is the file of the sample called name, from the first module that
// has it.
func (m *Modules) FLAC(name string) ([]byte, error) {
	m.open()
	for _, a := range m.archives {
		if a.files[name] != nil {
			return a.FLAC(name)
		}
	}
	return nil, fmt.Errorf("there is no sample called %s", name)
}
