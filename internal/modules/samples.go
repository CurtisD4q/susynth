package modules

import (
	"archive/zip"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// SampleSet is the samples that a module brings for the sets of its own language.
type SampleSet struct {
	Module     string
	Extensions []string
	Names      []string // in order, each once
}

// SampleSets are the samples of the modules in a folder: a language's file whose role ends in "samples", a
// zip of sounds, each called what a set calls it. They are looked up by name and not read: a file that
// cannot be opened lists none.
func SampleSets(dir string) []SampleSet {
	var all []SampleSet
	for _, f := range Named(dir) {
		if f.Err != nil || !f.IsLanguage() {
			continue
		}
		s := SampleSet{Module: f.Name, Extensions: f.Extensions}
		for role, file := range f.Files {
			if strings.HasSuffix(role, "samples") {
				s.Names = append(s.Names, soundsIn(filepath.Join(f.Dir, file.Name))...)
			}
		}
		slices.Sort(s.Names)
		if s.Names = slices.Compact(s.Names); len(s.Names) > 0 {
			all = append(all, s)
		}
	}
	return all
}

// soundsIn are the names of the sounds in a zip, without their endings.
func soundsIn(file string) (names []string) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil
	}
	defer z.Close()
	for _, f := range z.File {
		name := path.Base(f.Name)
		switch ext := path.Ext(name); strings.ToLower(ext) {
		case ".wav", ".flac":
			if name = strings.TrimSuffix(name, ext); name != "" && !strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) {
				names = append(names, name)
			}
		}
	}
	return names
}
