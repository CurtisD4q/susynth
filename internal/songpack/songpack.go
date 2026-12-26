// Package songpack puts a song and what it needs into one file, to send
// or to keep: the set, its state (songstate) and the sample files it plays
// from the samples folder. A pack is a zip file, song.glicolpack, with a
// list of what it holds (pack.json) and of what it cannot hold: plug-ins,
// and instruments installed by name.
package songpack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/chosen"
)

// Ext ends a pack's name.
const Ext = ".glicolpack"

// Version is the form of pack this program writes; one of a later form is
// not opened.
const Version = 1

// What a pack may hold: a pack comes from someone else, so it is held to
// what a song could need.
const (
	maxFile  = 32 << 20  // bytes in one file, as the samples folder allows
	maxTotal = 512 << 20 // bytes in all
	maxFiles = 2000
	maxText  = 4 << 20 // bytes of a set, a state or the list
)

const (
	listName   = "pack.json"
	samplesDir = "samples/"
	libraryDir = "library/"
)

// Manifest is the list a pack carries.
type Manifest struct {
	Version int       `json:"version"`
	Set     string    `json:"set"` // its file's name, without .glicol where it has that
	Made    time.Time `json:"made"`
	Files   []File    `json:"files"`
	Needs   Needs     `json:"needs"`
}

// File is one file of a pack.
type File struct {
	Name   string `json:"name"` // its path in the pack
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Needs is what the song uses that the pack does not hold, for whoever
// opens it to have: plug-ins, SFZ instruments, samples that could not be
// found when it was packed, and recordings the set makes as it plays.
type Needs struct {
	Plugins    []string `json:"plugins,omitempty"`
	SFZ        []string `json:"sfz,omitempty"`
	Missing    []string `json:"missing_samples,omitempty"`
	Recordings []string `json:"recordings,omitempty"`
}

// Empty reports whether nothing is needed.
func (n Needs) Empty() bool {
	return len(n.Plugins)+len(n.SFZ)+len(n.Missing)+len(n.Recordings) == 0
}

// Song is what goes into a pack.
type Song struct {
	Name  string // the set's name (chosen.SetName)
	Text  string // the set
	State []byte // its state file, nil for none
	// Sound is its sound file (song.sound), nil for none, and Library the
	// library files that names, by their names in the library.
	Sound   []byte
	Library map[string][]byte
	// SamplesDir is the samples folder, and Samples the files in it to
	// carry, by their paths; each is kept under the name it has there.
	SamplesDir string
	Samples    []string
	Needs      Needs
}

var setName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]{0,60}$`)

// Write writes the song's pack to file, whole or not at all.
func Write(file string, s Song) (Manifest, error) {
	m := Manifest{Version: Version, Made: time.Now().UTC().Truncate(time.Second), Needs: s.Needs}
	set := chosen.SetFile(s.Name)
	// in a pack there is one set, so its other files need not tell it from another
	m.Set = strings.TrimSuffix(set, chosen.Ending)
	if !setName.MatchString(m.Set) || strings.Contains(m.Set, "..") {
		return m, fmt.Errorf("%q is not a name a set can have", s.Name)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	total := int64(0)
	add := func(name string, data []byte) error {
		if len(m.Files) >= maxFiles {
			return fmt.Errorf("more than %d files: too many for a pack", maxFiles)
		}
		if total += int64(len(data)); len(data) > maxFile || total > maxTotal {
			return fmt.Errorf("%s makes the pack too big (a file may be %d MB, a pack %d MB)", name, maxFile>>20, maxTotal>>20)
		}
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		m.Files = append(m.Files, File{Name: name, Bytes: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
		return nil
	}
	if err := add(set, []byte(s.Text)); err != nil {
		return m, err
	}
	if s.State != nil {
		if err := add(m.Set+".state", s.State); err != nil {
			return m, err
		}
	}
	if s.Sound != nil {
		if err := add(m.Set+".sound", s.Sound); err != nil {
			return m, err
		}
	}
	libs := make([]string, 0, len(s.Library))
	for name := range s.Library {
		libs = append(libs, name)
	}
	slices.Sort(libs)
	for _, name := range libs {
		if _, ok := libraryRel(libraryDir + name); !ok {
			return m, fmt.Errorf("%s is not a name a pack can carry a library file under (presets/NAME or states/NAME)", name)
		}
		if err := add(libraryDir+name, s.Library[name]); err != nil {
			return m, err
		}
	}
	samples := slices.Clone(s.Samples)
	slices.Sort(samples)
	for _, p := range slices.Compact(samples) {
		rel, err := filepath.Rel(s.SamplesDir, p)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return m, fmt.Errorf("%s is not in the samples folder %s", p, s.SamplesDir)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return m, err
		}
		if err := add(samplesDir+filepath.ToSlash(rel), data); err != nil {
			return m, err
		}
	}
	list, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return m, err
	}
	w, err := z.Create(listName)
	if err == nil {
		_, err = w.Write(append(list, '\n'))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		return m, err
	}
	return m, safefile.Write(file, buf.Bytes(), 0o644)
}

// Pack is a pack that has been opened and found to be one.
type Pack struct {
	Manifest Manifest
	files    map[string][]byte
	set      string // which of them is the set
}

var (
	bankName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _#-]{0,40}$`)
	sampleFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._#-]{0,80}\.(wav|wave|flac|aif|aiff|ogg|mp3|url)$`)
)

// sampleRel checks the name a sample file has in a pack, and gives its
// path under a samples folder: one file, or one file in one folder.
func sampleRel(name string) (string, bool) {
	rel, ok := strings.CutPrefix(name, samplesDir)
	if !ok {
		return "", false
	}
	parts := strings.Split(rel, "/")
	switch {
	case len(parts) == 1 && sampleFile.MatchString(strings.ToLower(parts[0])):
	case len(parts) == 2 && bankName.MatchString(parts[0]) && sampleFile.MatchString(strings.ToLower(parts[1])):
	default:
		return "", false
	}
	return filepath.Join(parts...), true
}

// noSound reports whether a file under samples/ is the address of one, as
// packs once held them (kick.url). A pack may still have them; they are not
// unpacked.
func noSound(rel string) bool { return strings.EqualFold(filepath.Ext(rel), ".url") }

// SampleFiles are the sample files the pack holds, by their paths under a
// samples folder.
func (p *Pack) SampleFiles() []string {
	var out []string
	for name := range p.files {
		if rel, ok := sampleRel(name); ok && !noSound(rel) {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out
}

var libraryPart = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._#()+-]{0,80}$`)

// libraryRel checks the name a library file has in a pack, and gives its
// path under a library folder: a file under presets/ or states/, at most
// one folder down.
func libraryRel(name string) (string, bool) {
	rel, ok := strings.CutPrefix(name, libraryDir)
	if !ok {
		return "", false
	}
	parts := strings.Split(rel, "/")
	if len(parts) < 2 || len(parts) > 3 || (parts[0] != "presets" && parts[0] != "states") {
		return "", false
	}
	for _, part := range parts[1:] {
		if !libraryPart.MatchString(part) || strings.Contains(part, "..") {
			return "", false
		}
	}
	return filepath.Join(parts...), true
}

// Open reads a pack and checks it: every file is one a pack holds (a set,
// its state, the list, sample files under samples/), none is too big, and
// each is what the list says it is.
func Open(file string) (*Pack, error) {
	st, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxTotal {
		return nil, fmt.Errorf("%s is not a pack: it is not a file of up to %d MB", file, maxTotal>>20)
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, fmt.Errorf("%s is not a pack: %w", file, err)
	}
	defer z.Close()
	if len(z.File) > maxFiles+1 {
		return nil, fmt.Errorf("%s holds more than %d files: too many for a pack", file, maxFiles)
	}
	p := &Pack{files: map[string][]byte{}}
	total := int64(0)
	for _, f := range z.File {
		name := f.Name
		limit := int64(maxFile)
		_, isSample := sampleRel(name)
		_, isLib := libraryRel(name)
		switch {
		case name != path.Clean(name) || strings.Contains(name, `\`) || f.FileInfo().IsDir() || !f.Mode().IsRegular():
			return nil, fmt.Errorf("%s is not a pack: %q is not a plain file's name", file, name)
		case isSample, isLib:
		case name == listName, !strings.Contains(name, "/") && (chosen.IsSet(name) || strings.HasSuffix(name, ".state") || strings.HasSuffix(name, ".sound")):
			limit = maxText
		default:
			if name == setOf(z) {
				return nil, fmt.Errorf("%s holds the set %s, in a language that has not been added", file, name)
			}
			return nil, fmt.Errorf("%s holds %q, which is nothing a song's pack holds", file, name)
		}
		if _, twice := p.files[name]; twice {
			return nil, fmt.Errorf("%s is not a pack: it has %q twice", file, name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", file, name, err)
		}
		data, err := io.ReadAll(io.LimitReader(r, limit+1))
		r.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", file, name, err)
		}
		if total += int64(len(data)); int64(len(data)) > limit || total > maxTotal {
			return nil, fmt.Errorf("%s: %s is too big for a pack", file, name)
		}
		p.files[name] = data
	}
	list, ok := p.files[listName]
	if !ok {
		return nil, fmt.Errorf("%s is not a pack: it has no %s", file, listName)
	}
	if err := json.Unmarshal(list, &p.Manifest); err != nil {
		return nil, fmt.Errorf("%s is not a pack: its %s does not read: %w", file, listName, err)
	}
	m := p.Manifest
	switch {
	case m.Version < 1:
		return nil, fmt.Errorf("%s is not a pack: its list names no version", file)
	case m.Version > Version:
		return nil, fmt.Errorf("%s was packed by a later susynth (its form is %d, this program opens up to %d)", file, m.Version, Version)
	case !setName.MatchString(m.Set) || strings.Contains(m.Set, ".."):
		return nil, fmt.Errorf("%s is not a pack: %q is not a name a set can have", file, m.Set)
	}
	set := m.Set + chosen.Ending
	if _, ok := p.files[set]; !ok && chosen.IsSet(m.Set) {
		set = m.Set // in another language
	}
	p.set = set
	if _, ok := p.files[set]; !ok {
		return nil, fmt.Errorf("%s is not a pack: its set %s is not in it", file, set)
	}
	listed := map[string]bool{listName: true}
	for _, f := range m.Files {
		data, ok := p.files[f.Name]
		sum := sha256.Sum256(data)
		if !ok || hex.EncodeToString(sum[:]) != f.SHA256 {
			return nil, fmt.Errorf("%s is damaged: %s is not the file its list names", file, f.Name)
		}
		listed[f.Name] = true
	}
	for name := range p.files {
		if !listed[name] || (name != listName && !strings.HasPrefix(name, samplesDir) && !strings.HasPrefix(name, libraryDir) && name != set && name != m.Set+".state" && name != m.Set+".sound") {
			return nil, fmt.Errorf("%s holds %q, which its list does not name", file, name)
		}
	}
	return p, nil
}

// setOf is what the list of a pack that is not opened says its set is
// called; "" when it does not say.
func setOf(z *zip.ReadCloser) string {
	f, err := z.Open(listName)
	if err != nil {
		return ""
	}
	defer f.Close()
	var m Manifest
	if json.NewDecoder(io.LimitReader(f, maxText)).Decode(&m) != nil || !setName.MatchString(m.Set) {
		return ""
	}
	return m.Set
}

// SetFile is what the file of the pack's set is called.
func (p *Pack) SetFile() string { return p.set }

// Unpacked is what unpacking a pack did.
type Unpacked struct {
	Set     string   // the name the set has in the sets folder
	SetPath string   // and its file
	State   bool     // its state came with it, and was put beside it
	Renamed bool     // another set had its name, and was left as it was
	Added   []string // the sample files put in the samples folder
	Had     []string // those that were there already, the same
	Kept    []string // those there already and not the same: yours were kept
	Sound   bool     // its sound file came with it, and was put beside it
}

// Unpack puts a pack's set and state in setsDir and its sample files in
// samplesDir. Nothing that is there is written over: a set whose name is
// taken by another gets a number after its name, and a sample file that is
// there already and differs is left as it is, and listed.
func (p *Pack) Unpack(setsDir, samplesDir string) (Unpacked, error) {
	m := p.Manifest
	text := p.files[p.set]
	state, hasState := p.files[m.Set+".state"]
	file := p.set
	u := Unpacked{Set: chosen.SetName(file), State: hasState}
	if err := os.MkdirAll(setsDir, 0o755); err != nil {
		return u, err
	}
	for n := 2; ; n++ {
		u.SetPath = filepath.Join(setsDir, file)
		have, err := os.ReadFile(u.SetPath)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err == nil && bytes.Equal(have, text) {
			break // the same set, unpacked before
		}
		if n > 999 {
			return u, fmt.Errorf("the sets folder has too many sets called %s", m.Set)
		}
		file = chosen.Numbered(p.set, n)
		u.Set, u.Renamed = chosen.SetName(file), true
	}
	// the samples first: a set is not left in the folder without them
	for name, data := range p.files {
		rel, ok := sampleRel(name)
		if !ok || noSound(rel) {
			continue
		}
		dst := filepath.Join(samplesDir, rel)
		have, err := os.ReadFile(dst)
		switch {
		case err == nil && bytes.Equal(have, data):
			u.Had = append(u.Had, rel)
			continue
		case err == nil:
			u.Kept = append(u.Kept, rel)
			continue
		case !errors.Is(err, os.ErrNotExist):
			return u, err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return u, err
		}
		if err := safefile.Write(dst, data, 0o644); err != nil {
			return u, err
		}
		u.Added = append(u.Added, rel)
	}
	slices.Sort(u.Added)
	slices.Sort(u.Had)
	slices.Sort(u.Kept)
	if err := safefile.Write(u.SetPath, text, 0o644); err != nil {
		return u, err
	}
	if hasState {
		statePath := chosen.Stem(u.SetPath) + ".state"
		// a state that is there is the person's own, saved since: it stays
		if _, err := os.Stat(statePath); errors.Is(err, os.ErrNotExist) {
			if err := safefile.Write(statePath, state, 0o644); err != nil {
				return u, err
			}
		} else {
			u.State = false
		}
	}
	if sound, ok := p.files[m.Set+".sound"]; ok {
		soundPath := chosen.Stem(u.SetPath) + ".sound"
		if _, err := os.Stat(soundPath); errors.Is(err, os.ErrNotExist) { // one that is there stays
			if err := safefile.Write(soundPath, sound, 0o644); err != nil {
				return u, err
			}
			u.Sound = true
		}
	}
	return u, nil
}

// UnpackLibrary puts the pack's library files (presets, plug-in states)
// in the library folder dir. One that is there already and differs is
// left as it is, and listed in kept.
func (p *Pack) UnpackLibrary(dir string) (added, kept []string, err error) {
	for name, data := range p.files {
		rel, ok := libraryRel(name)
		if !ok {
			continue
		}
		dst := filepath.Join(dir, rel)
		have, rerr := os.ReadFile(dst)
		switch {
		case rerr == nil && bytes.Equal(have, data):
			continue
		case rerr == nil:
			kept = append(kept, filepath.ToSlash(rel))
			continue
		case !errors.Is(rerr, os.ErrNotExist):
			return added, kept, rerr
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return added, kept, err
		}
		if err := safefile.Write(dst, data, 0o644); err != nil {
			return added, kept, err
		}
		added = append(added, filepath.ToSlash(rel))
	}
	slices.Sort(added)
	slices.Sort(kept)
	return added, kept, nil
}
