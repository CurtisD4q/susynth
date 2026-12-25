// Package modules keeps what a person has added to susynth: each module a
// folder in the modules folder, holding a file that says what it is
// (module.json) and the files that file names. A language is a module:
// its code is a WASM file, run inside susynth, so that one is added or
// taken away without building susynth again.
//
// The package reads, checks, adds and removes modules. It runs none: a
// module's files are data here, and nothing in one is run by being
// listed, added or removed.
package modules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CurtisD4q/susynth/internal/paths"
)

// Format is the form of module.json this susynth reads. A module says the
// form it was written for, and one written for a later form is refused:
// what it means is not known here.
const Format = 1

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
)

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
	Kind       string   `json:"kind"`                 // language
	Version    string   `json:"version"`              // the module's own: 1.0.0
	About      string   `json:"about,omitempty"`      // a line for the person
	License    string   `json:"license,omitempty"`    // MIT
	Source     string   `json:"source,omitempty"`     // where it comes from
	Extensions []string `json:"extensions,omitempty"` // a language's file endings: .glicol
	// Files are the module's files, by what each is for: a language's
	// "reader" reads and edits a set, its "engine" plays one.
	Files map[string]File `json:"files"`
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
	case !GoodName(m.Name):
		return errors.New("its name is not small letters, digits and -, forty at most (such as glicol)")
	case m.Kind != KindLanguage && m.Kind != KindEffects:
		return fmt.Errorf("it is a %q, and this susynth knows a language and effects", m.Kind)
	case !goodVersion.MatchString(m.Version):
		return errors.New("it has no version (such as 1.0.0)")
	case len(m.About) > 200 || len(m.License) > 80 || len(m.Source) > 200 || strings.ContainsAny(m.About+m.License+m.Source, "\n\r\x1b"):
		return errors.New("what it says of itself is too long, or is more than a line")
	case len(m.Files) == 0:
		return errors.New("it names no files")
	case len(m.Files) > MaxFiles:
		return fmt.Errorf("it names more than %d files", MaxFiles)
	case m.Kind == KindLanguage && len(m.Extensions) == 0:
		return errors.New("a language says the ending of its files (such as .glicol)")
	case m.Kind != KindLanguage && len(m.Extensions) != 0:
		return errors.New("only a language has file endings")
	case len(m.Extensions) > 8:
		return errors.New("it names more than 8 file endings")
	}
	for _, e := range m.Extensions {
		if !goodExt.MatchString(e) {
			return fmt.Errorf("%q is not a file ending (one is a dot and letters, such as .glicol)", e)
		}
	}
	if _, ok := m.Files["reader"]; !ok && m.Kind == KindLanguage {
		return errors.New(`a language has a "reader" file, which reads its sets`)
	}
	if m.Kind == KindEffects && !m.Runs() {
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
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m.Manifest); err != nil {
		var syn *json.SyntaxError
		if errors.As(err, &syn) {
			at := min(max(int(syn.Offset), 0), len(b))
			return m, fmt.Errorf("%s is not JSON at line %d: %v", ManifestFile, 1+strings.Count(string(b[:at]), "\n"), err)
		}
		return m, fmt.Errorf("%s is not read: %v", ManifestFile, err)
	}
	return m, m.Manifest.check()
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
		if f.Err != nil || f.Kind != KindLanguage {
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

// ErrExists is Add's answer when the modules folder has a module of that
// name already.
var ErrExists = errors.New("there is a module of that name already")

// Add copies the module in the folder src into the modules folder dir,
// making dir if need be: its manifest and the files that names, and
// nothing else that is in src. The module is checked before anything is
// written and again as it lies in dir, and is put in place whole or not at
// all. A module of the same name is left as it is (ErrExists) unless
// replace says to put this one in its place.
func Add(dir, src string, replace bool) (Module, error) {
	if st, err := os.Stat(src); err == nil && !st.IsDir() {
		return Module{Dir: src}, fmt.Errorf("it is a file: give the folder that holds %s", ManifestFile)
	}
	m, err := Read(src)
	if err != nil {
		return m, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return m, err
	}
	dst := filepath.Join(dir, m.Name)
	if _, err := os.Lstat(dst); err == nil {
		if !replace {
			return m, ErrExists
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return m, err
	}
	tmp, err := os.MkdirTemp(dir, ".adding-")
	if err != nil {
		return m, err
	}
	defer os.RemoveAll(tmp)
	names := []string{ManifestFile}
	for _, role := range m.roles() {
		names = append(names, m.Files[role].Name)
	}
	for _, name := range names {
		max := int64(MaxFile)
		if name == ManifestFile {
			max = MaxManifest
		}
		if err := copyPlain(src, tmp, name, max); err != nil {
			return m, err
		}
	}
	for role, f := range m.Files {
		if isHelper(role) { // a program is run, and must be able to be
			if err := os.Chmod(filepath.Join(tmp, f.Name), 0o755); err != nil {
				return m, err
			}
		}
	}
	// what was copied is what was checked: a file changed between the two
	// is found here, where its sha256 is given
	got, err := Read(tmp)
	if err != nil {
		return m, err
	}
	if got.Name != m.Name {
		return m, errors.New("the module changed as it was being added")
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return m, err
	}
	old := ""
	if _, err := os.Lstat(dst); err == nil {
		old = filepath.Join(dir, ".replaced-"+m.Name)
		os.RemoveAll(old)
		if err := os.Rename(dst, old); err != nil {
			return m, err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		if old != "" {
			os.Rename(old, dst)
		}
		return m, err
	}
	if old != "" {
		os.RemoveAll(old)
	}
	got.Dir = dst
	return got, nil
}

// copyPlain copies the plain file name from one folder into another.
func copyPlain(from, to, name string, max int64) error {
	in, err := plain(from, name, max)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(to, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, max+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > max {
		err = fmt.Errorf("%s is too large", name)
	}
	return err
}

// Remove takes the module called name out of the modules folder dir: its
// folder and all in it. A folder of that name that is a link is not
// followed: the link goes, and what it led to stays.
func Remove(dir, name string) error {
	if !GoodName(name) {
		return errors.New("no such module")
	}
	p := filepath.Join(dir, name)
	st, err := os.Lstat(p)
	if err != nil || (!st.IsDir() && st.Mode()&fs.ModeSymlink == 0) {
		return errors.New("no such module")
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		return os.Remove(p)
	}
	return os.RemoveAll(p)
}
