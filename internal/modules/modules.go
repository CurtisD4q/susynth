// Package modules keeps what a person has added to susynth: each module a
// folder in the modules folder, holding a file that says what it is
// (module.json) and the files that file names. A language is a module:
// its code is a WASM file, run inside susynth, or a program of its own that
// runs beside it, so that one is added or taken away without building
// susynth again.
//
// The package reads, checks, adds and removes modules. It runs none: a
// module's files are data here, and nothing in one is run by being
// listed, added or removed.
package modules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// Format is the form of module.json this susynth reads. A module says the
// form it was written for, and one written for a later form is refused:
// what it means is not known here. Form 2 is form 1 with one kind more,
// KindBoth: a module of another kind says 1, and susynths from before form 2
// take it.
const Format = 2

// ManifestFile is the file in a module's folder that says what it is.
const ManifestFile = "module.json"

// MaxManifest and MaxFile are the most a module's manifest and each of
// its files may hold; MaxFiles is the most files it may name.
const (
	MaxManifest = 64 << 10
	MaxFile     = 64 << 20
	MaxFiles    = 16
)

// The kinds of module this susynth knows.
const (
	// KindLanguage is a language: its "reader" file, WebAssembly, reads
	// its sets, shut in.
	KindLanguage = "language"
	// KindEffects brings effects: a helper program for each kind of
	// computer it runs on, which makes their sound beside susynth. A
	// helper is a program like any other and is not shut in: it runs
	// with the rights of whoever runs susynth.
	KindEffects = "effects"
	// KindBoth is a language and effects in one (form 2). Its helper
	// program is both, and runs twice: the language in one process and the
	// effects in another. susynth runs nothing of such a language inside
	// itself, so it has no "reader" file: what else the helper needs is
	// among the module's files, for the helper to read.
	KindBoth = "both"
)

// IsLanguage and HasEffects are whether the module is a language, and
// whether it brings effects.
func (m Manifest) IsLanguage() bool { return m.Kind == KindLanguage || m.Kind == KindBoth }
func (m Manifest) HasEffects() bool { return m.Kind == KindEffects || m.Kind == KindBoth }

// HelperRole is what a module's helper program for a system is listed
// as among its files: helper-linux-amd64.
func HelperRole(goos, goarch string) string { return "helper-" + goos + "-" + goarch }

// isHelper reports whether a file's role is a helper program's.
func isHelper(role string) bool { return strings.HasPrefix(role, "helper-") }

// Helper is the module's helper program for a system: its file, and
// whether it has one.
func (m Module) Helper(goos, goarch string) (string, bool) {
	f, ok := m.Files[HelperRole(goos, goarch)]
	if !ok {
		return "", false
	}
	return filepath.Join(m.Dir, f.Name), true
}

// Runs reports whether the module holds a program that is run as it is,
// and not shut in: a person is told before one is added.
func (m Manifest) Runs() bool {
	for role := range m.Files {
		if isHelper(role) {
			return true
		}
	}
	return false
}

// Manifest is what module.json says.
type Manifest struct {
	Susynth    int      `json:"susynth"`              // the form: Format
	Name       string   `json:"name"`                 // glicol
	Kind       string   `json:"kind"`                 // language, effects or both
	Version    string   `json:"version"`              // the module's own: 1.0.0
	About      string   `json:"about,omitempty"`      // a line for the person
	License    string   `json:"license,omitempty"`    // MIT
	Source     string   `json:"source,omitempty"`     // where it comes from
	Extensions []string `json:"extensions,omitempty"` // a language's file endings: .glicol
	// Voices is that the helper of a module of KindBoth sounds the notes of its
	// language too, when it is started for that (kit/voicehelp).
	Voices bool `json:"voices,omitempty"`
	// Files are the module's files, by what each is for: a language's
	// "reader" reads and edits a set, its "engine" plays one.
	Files map[string]File `json:"files"`
	// Needs is the interface (modwire.Interface) it needs susynth to have; 0:
	// any.
	Needs int `json:"needs,omitempty"`
	// NeedsAlso are words for what was added to that interface since, which it cannot
	// do without (modwire.Knows).
	NeedsAlso []string `json:"needs-also,omitempty"`
	// Unknown are the other words it has, which this susynth does not know,
	// but for those that begin with x-: they are the module's own.
	Unknown []string `json:"-"`
}

// lacks are the words of NeedsAlso that this susynth does not know, the first few.
func (m Manifest) lacks() (words []string) {
	for _, w := range m.NeedsAlso {
		if !slices.Contains(modwire.Knows(), w) && len(words) < 8 {
			words = append(words, w)
		}
	}
	return words
}

// Said is what to tell the person of a manifest that can be used: which words of
// it this susynth does not know. "" where there are none.
func (m Manifest) Said() string {
	if len(m.Unknown) == 0 {
		return ""
	}
	return ManifestFile + " says " + strings.Join(m.Unknown, ", ") + ", which this susynth does not know: a later one may do more with this module"
}

// File is one file of a module: its name in the module's folder, and, if
// the module gives it, the SHA-256 of what it holds, in hex.
type File struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256,omitempty"`
}

// Module is a module in a folder.
type Module struct {
	Manifest
	Dir string // its folder
}

var (
	goodName    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	goodVersion = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,39}$`)
	goodExt     = regexp.MustCompile(`^\.[a-z0-9]{1,15}$`)
	goodFile    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
	goodRole    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	goodSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// engined is the one module whose engine susynth plays: what an engine is asked is
// Glicol's, and no part of the interface that a module of another can go by.
const engined = "glicol"

// GoodName reports whether name can be a module's: a small letter, then
// small letters, digits and -, forty at most, so that it is a folder's
// name anywhere.
func GoodName(name string) bool { return goodName.MatchString(name) }

// Dir is the folder a person's modules are in.
func Dir() string { return filepath.Join(paths.DataDir(), "modules") }

// check says what is wrong with a manifest, read by itself.
func (m Manifest) check() error {
	switch {
	case m.Susynth < 1:
		return errors.New(`it does not say which form it is written in ("susynth": 1)`)
	case m.Susynth > Format:
		return fmt.Errorf("it is written for a later susynth (form %d; this one reads form %d)", m.Susynth, Format)
	case m.Needs < 0:
		return errors.New("the interface it needs is not a number from 1")
	case m.Needs > modwire.Interface:
		return fmt.Errorf("it needs a later susynth (it needs interface %d, and this one has %d)", m.Needs, modwire.Interface)
	case slices.ContainsFunc(m.NeedsAlso, func(w string) bool { return !goodRole.MatchString(w) }):
		return errors.New("what it needs also (needs-also) is not words of small letters, digits and -")
	case len(m.lacks()) > 0:
		return fmt.Errorf("it needs a later susynth (it needs %s, which this one does not know)", strings.Join(m.lacks(), ", "))
	case !GoodName(m.Name):
		return errors.New("its name is not small letters, digits and -, forty at most (such as glicol)")
	case !m.IsLanguage() && !m.HasEffects():
		return fmt.Errorf("it is a %q, and this susynth knows a language, effects, and both", m.Kind)
	case m.Kind == KindBoth && m.Susynth < 2:
		return errors.New(`one that is both a language and effects is of form 2 ("susynth": 2)`)
	case m.Voices && m.Kind != KindBoth:
		return errors.New("only one that is both a language and effects has voices, in its helper program")
	case !goodVersion.MatchString(m.Version):
		return errors.New("it has no version (such as 1.0.0)")
	case len(m.About) > 200 || len(m.License) > 80 || len(m.Source) > 200 || strings.ContainsAny(m.About+m.License+m.Source, "\n\r\x1b"):
		return errors.New("what it says of itself is too long, or is more than a line")
	case len(m.Files) == 0:
		return errors.New("it names no files")
	case len(m.Files) > MaxFiles:
		return fmt.Errorf("it names more than %d files", MaxFiles)
	case m.IsLanguage() && len(m.Extensions) == 0:
		return errors.New("a language says the ending of its files (such as .glicol)")
	case !m.IsLanguage() && len(m.Extensions) != 0:
		return errors.New("only a language has file endings")
	case len(m.Extensions) > 8:
		return errors.New("it names more than 8 file endings")
	}
	for _, e := range m.Extensions {
		if !goodExt.MatchString(e) {
			return fmt.Errorf("%q is not a file ending (one is a dot and letters, such as .glicol)", e)
		}
	}
	switch _, ok := m.Files["reader"]; {
	case !ok && m.Kind == KindLanguage:
		return errors.New(`a language has a "reader" file, which reads its sets`)
	case ok && m.Kind == KindBoth:
		return errors.New(`its helper program reads its sets, and it names a "reader" file too`)
	}
	if m.HasEffects() && !m.Runs() {
		return errors.New(`effects have a helper program for each system they run on ("helper-linux-amd64")`)
	}
	seen := map[string]string{}
	for role, f := range m.Files {
		switch {
		case !goodRole.MatchString(role):
			return fmt.Errorf("%q is not what a file is for", role)
		case !goodFile.MatchString(f.Name) || strings.Contains(f.Name, "..") || strings.EqualFold(f.Name, ManifestFile):
			return fmt.Errorf("%q is not a plain file name", f.Name)
		case f.SHA256 != "" && !goodSum.MatchString(f.SHA256):
			return fmt.Errorf("the sha256 of %s is not 64 small hex digits", f.Name)
		case (role == "engine" || strings.HasPrefix(role, "engine-")) && m.Name != engined:
			return errors.New("it names an engine, and only the Glicol module has one that susynth can play: what an engine is asked is Glicol's own. Another language gives its notes, and the module's voices or susynth's sound them (docs/modules.md)")
		case isHelper(role) && f.SHA256 == "":
			// a program that is run as it is must be the one its module names
			return fmt.Errorf("%s is a program, and its module does not give its sha256", f.Name)
		}
		if other, had := seen[strings.ToLower(f.Name)]; had {
			return fmt.Errorf("%s is named twice (%s and %s)", f.Name, other, role)
		}
		seen[strings.ToLower(f.Name)] = role
	}
	return nil
}

// plain opens name in dir if it is a plain file of at most max bytes: not
// a link, a folder or a device.
func plain(dir, name string, max int64) (*os.File, error) {
	p := filepath.Join(dir, name)
	st, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("it has no %s", name)
		}
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a plain file", name)
	}
	if st.Size() > max {
		return nil, fmt.Errorf("%s is too large", name)
	}
	return os.Open(p)
}

// ReadManifest is what the manifest of the module in dir says, checked by
// itself. Its files are not looked at, which takes time where they are
// large: nothing in one may be run or read on the word of this alone (Read,
// Take).
func ReadManifest(dir string) (Module, error) {
	m := Module{Dir: dir}
	f, err := plain(dir, ManifestFile, MaxManifest)
	if err != nil {
		return m, err
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxManifest+1))
	f.Close()
	if err != nil {
		return m, err
	}
	if err := m.Manifest.read(b); err != nil {
		var syn *json.SyntaxError
		if errors.As(err, &syn) {
			at := min(max(int(syn.Offset), 0), len(b))
			return m, fmt.Errorf("%s is not JSON at line %d: %v", ManifestFile, 1+strings.Count(string(b[:at]), "\n"), err)
		}
		return m, fmt.Errorf("%s is not read: %v", ManifestFile, err)
	}
	return m, m.Manifest.check()
}

// read reads a manifest. A word that is not known is kept (Unknown), so that a later
// one can say more; but not in files, as programs are run on the word of that.
func (m *Manifest) read(b []byte) error {
	if err := json.NewDecoder(bytes.NewReader(b)).Decode(m); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(b)).Decode(&all); err != nil {
		return err
	}
	known := map[string]bool{}
	for i, t := 0, reflect.TypeOf(*m); i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		known[name] = name != "-"
	}
	for _, name := range slices.Sorted(maps.Keys(all)) {
		switch is := strings.ToLower(name); {
		case is == "files":
			dec := json.NewDecoder(bytes.NewReader(all[name]))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&map[string]File{}); err != nil {
				return err
			}
		case !known[is] && !strings.HasPrefix(is, "x-"):
			if name = shown(name); len(m.Unknown) < 8 {
				m.Unknown = append(m.Unknown, name)
			}
		}
	}
	return nil
}

// shown is a word of a manifest as it can be shown.
func shown(s string) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsPrint(c) {
			return c
		}
		return -1
	}, s)
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40]) + "…"
	}
	return strconv.Quote(s)
}

// Needs reports whether the module in dir names a file with this sha256
// now. It is for those who keep something made of a module's files: yes
// also where that cannot be told (its manifest cannot be read), and no
// where there is no module.
func Needs(dir, sum string) bool {
	if _, err := os.Lstat(filepath.Join(dir, ManifestFile)); errors.Is(err, fs.ErrNotExist) {
		return false
	}
	m, err := ReadManifest(dir)
	if err != nil {
		return true
	}
	for role, file := range m.Files {
		if file.SHA256 == sum {
			return true
		}
		if file.SHA256 != "" {
			continue
		}
		b, err := m.Take(role) // its maker leaves the sum out while it is being written
		if err != nil {
			return true
		}
		if h := sha256.Sum256(b); hex.EncodeToString(h[:]) == sum {
			return true
		}
	}
	return false
}

// Read reads the module in dir and checks it: what its manifest says, and
// that each file it names is there, is a plain file, and holds what the
// manifest says it holds where it says.
func Read(dir string) (Module, error) {
	m, err := ReadManifest(dir)
	if err != nil {
		return m, err
	}
	for _, role := range m.roles() {
		file := m.Files[role]
		f, err := plain(dir, file.Name, MaxFile)
		if err != nil {
			return m, err
		}
		h := sha256.New()
		var first [4]byte
		n, _ := io.ReadFull(f, first[:])
		h.Write(first[:n])
		_, err = io.Copy(h, io.LimitReader(f, MaxFile+1))
		f.Close()
		if err != nil {
			return m, err
		}
		// a reader is WebAssembly, which starts with these four bytes:
		// looking runs nothing
		if role == "reader" && string(first[:n]) != "\x00asm" {
			return m, fmt.Errorf("%s is not a WebAssembly file, which a reader is (GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared makes one)", file.Name)
		}
		if file.SHA256 != "" && hex.EncodeToString(h.Sum(nil)) != file.SHA256 {
			return m, fmt.Errorf("%s is not the file its module says it is (its sha256 differs)", file.Name)
		}
	}
	return m, nil
}

// Again reads a module once more, as one of its files is about to be used
// while susynth runs: it may have changed since, or been taken away.
func Again(m Module) (Module, error) {
	if err := m.away(); err != nil {
		return m, err
	}
	return Read(m.Dir)
}

// AgainManifest is Again of the manifest alone, for who then reads one
// file of the module and holds what was read to its sha256.
func AgainManifest(m Module) (Module, error) {
	if err := m.away(); err != nil {
		return m, err
	}
	return ReadManifest(m.Dir)
}

// away is that the module's folder is gone, though it was there.
func (m Module) away() error {
	if _, err := os.Stat(m.Dir); m.Name != "" && errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the %s module has been taken away since susynth started (susynth modules add FOLDER brings it back)", m.Name)
	}
	return nil
}

// Take reads the file role names, whole and once. The bytes it gives are
// the ones held to the module's sha256, where it gives one, so that a file
// changed in the meantime is found whenever it was changed.
func (m Module) Take(role string) ([]byte, error) {
	file, ok := m.Files[role]
	if !ok {
		return nil, fmt.Errorf("it names no %q file", role)
	}
	f, err := plain(m.Dir, file.Name, MaxFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFile {
		return nil, fmt.Errorf("%s is too large", file.Name)
	}
	if sum := sha256.Sum256(b); file.SHA256 != "" && hex.EncodeToString(sum[:]) != file.SHA256 {
		return nil, fmt.Errorf("%s is not the file its module says it is (its sha256 differs)", file.Name)
	}
	return b, nil
}

// roles are what the module's files are for, in order.
func (m Manifest) roles() []string {
	out := make([]string, 0, len(m.Files))
	for r := range m.Files {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// Found is a folder of the modules folder: the module in it, or why it is
// not one.
type Found struct {
	Module
	Err error
}

// List are the modules in dir, in order of name, each with what is wrong
// with it if anything is. A module whose folder has another name than it
// does is wrong: its folder is how it is found and removed. A modules
// folder that is not there has none.
func List(dir string) []Found { return list(dir, Read) }

// Named is List by the modules' manifests alone: what each is, and not
// whether its files are as they should be. It is for finding the module
// that is wanted without reading every file of the others.
func Named(dir string) []Found { return list(dir, ReadManifest) }

func list(dir string, read func(string) (Module, error)) []Found {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Found
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		m, err := read(filepath.Join(dir, e.Name()))
		if err == nil && m.Name != e.Name() {
			err = fmt.Errorf("it is called %s, and its folder %s", m.Name, e.Name())
		}
		if m.Name == "" || err != nil {
			m.Name = e.Name()
		}
		out = append(out, Found{m, err})
	}
	return out
}

// Languages are the modules of dir that are languages with nothing wrong
// in them, and what is wrong where two of them claim one file ending: the
// first by name has it.
func Languages(dir string) (good []Module, clashes []string) {
	owner := map[string]string{}
	for _, f := range List(dir) {
		if f.Err != nil || !f.IsLanguage() {
			continue
		}
		for _, e := range f.Extensions {
			if other, had := owner[e]; had {
				clashes = append(clashes, fmt.Sprintf("%s and %s both read %s files: %s has them", other, f.Name, e, other))
				continue
			}
			owner[e] = f.Name
		}
		good = append(good, f.Module)
	}
	return good, clashes
}
