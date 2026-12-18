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
)

// Manifest is the list a pack carries.
type Manifest struct {
	Version int       `json:"version"`
	Set     string    `json:"set"` // the set's name, without .glicol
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
	Name  string // the set's name, without .glicol
	Text  string // the set
	State []byte // its state file, nil for none
	// SamplesDir is the samples folder, and Samples the files in it to
	// carry, by their paths; each is kept under the name it has there.
	SamplesDir string
	Samples    []string
	Needs      Needs
}

var setName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]{0,60}$`)

// Write writes the song's pack to file, whole or not at all.
func Write(file string, s Song) (Manifest, error) {
	m := Manifest{Version: Version, Set: s.Name, Made: time.Now().UTC().Truncate(time.Second), Needs: s.Needs}
	if !setName.MatchString(s.Name) || strings.Contains(s.Name, "..") {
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
	if err := add(s.Name+".glicol", []byte(s.Text)); err != nil {
		return m, err
	}
	if s.State != nil {
		if err := add(s.Name+".state", s.State); err != nil {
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
		return nil, fmt.Errorf("%s is not a pack: %v", file, err)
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
		switch {
		case name != path.Clean(name) || strings.Contains(name, `\`) || f.FileInfo().IsDir() || !f.Mode().IsRegular():
			return nil, fmt.Errorf("%s is not a pack: %q is not a plain file's name", file, name)
		case isSample:
		case name == listName, !strings.Contains(name, "/") && (strings.HasSuffix(name, ".glicol") || strings.HasSuffix(name, ".state")):
			limit = maxText
		default:
			return nil, fmt.Errorf("%s holds %q, which is nothing a song's pack holds", file, name)
		}
		if _, twice := p.files[name]; twice {
			return nil, fmt.Errorf("%s is not a pack: it has %q twice", file, name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %v", file, name, err)
		}
		data, err := io.ReadAll(io.LimitReader(r, limit+1))
		r.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %v", file, name, err)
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
		return nil, fmt.Errorf("%s is not a pack: its %s does not read: %v", file, listName, err)
	}
	m := p.Manifest
	switch {
	case m.Version < 1:
		return nil, fmt.Errorf("%s is not a pack: its list names no version", file)
	case m.Version > Version:
		return nil, fmt.Errorf("%s was packed by a later susynth-glicol (its form is %d, this program opens up to %d)", file, m.Version, Version)
	case !setName.MatchString(m.Set) || strings.Contains(m.Set, ".."):
		return nil, fmt.Errorf("%s is not a pack: %q is not a name a set can have", file, m.Set)
	}
	if _, ok := p.files[m.Set+".glicol"]; !ok {
		return nil, fmt.Errorf("%s is not a pack: its set %s.glicol is not in it", file, m.Set)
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
		if !listed[name] || (name != listName && !strings.HasPrefix(name, samplesDir) && name != m.Set+".glicol" && name != m.Set+".state") {
			return nil, fmt.Errorf("%s holds %q, which its list does not name", file, name)
		}
	}
	return p, nil
}

// Unpacked is what unpacking a pack did.
type Unpacked struct {
	Set     string   // the name the set has in the sets folder
	SetPath string   // and its file
	State   bool     // its state came with it, and was put beside it
	Renamed bool     // another set had its name, and was left as it was
	Added   []string // the sample files put in the samples folder
	Had     []string // those that were there already, the same
	Kept    []string // those there already and not the same: yours were kept
}

// Unpack puts a pack's set and state in setsDir and its sample files in
// samplesDir. Nothing that is there is written over: a set whose name is
// taken by another gets a number after its name, and a sample file that is
// there already and differs is left as it is, and listed.
func (p *Pack) Unpack(setsDir, samplesDir string) (Unpacked, error) {
	m := p.Manifest
	text := p.files[m.Set+".glicol"]
	state, hasState := p.files[m.Set+".state"]
	u := Unpacked{Set: m.Set, State: hasState}
	if err := os.MkdirAll(setsDir, 0o755); err != nil {
		return u, err
	}
	for n := 2; ; n++ {
		u.SetPath = filepath.Join(setsDir, u.Set+".glicol")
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
		u.Set, u.Renamed = fmt.Sprintf("%s-%d", m.Set, n), true
	}
	// the samples first: a set is not left in the folder without them
	for name, data := range p.files {
		rel, ok := sampleRel(name)
		if !ok {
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
		statePath := strings.TrimSuffix(u.SetPath, ".glicol") + ".state"
		// a state that is there is the person's own, saved since: it stays
		if _, err := os.Stat(statePath); errors.Is(err, os.ErrNotExist) {
			if err := safefile.Write(statePath, state, 0o644); err != nil {
				return u, err
			}
		} else {
			u.State = false
		}
	}
	return u, nil
}
