// Package presets holds sounds ready to put into a set: a small library
// that comes with the program, and the person's own, each a few lines of
// Glicol in a file. A preset is plain Glicol, as a set is: what it adds to
// a set plays on glicol.org as it plays here.
package presets

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/susynth/susynth-glicol/internal/paths"
)

//go:embed sounds/*.glicol
var sounds embed.FS

// Ext ends a preset's file name.
const Ext = ".glicol"

// MaxSize is the most a preset's file may hold: a preset is a sound, a
// few chains, and a file far larger is something else.
const MaxSize = 64 << 10

// Preset is one sound.
type Preset struct {
	Name  string // bass-acid
	About string // its first comment: what it is
	Code  string // the chains, and the comments about them
	Own   bool   // the person's, in their presets folder
}

// Kind is what a built-in preset is, from its name: bass, lead, pad…
func (p Preset) Kind() string {
	k, _, _ := strings.Cut(p.Name, "-")
	return k
}

// Text is the preset as its file has it and as it goes into a set: what
// it is, as a comment, and its code.
func (p Preset) Text() string {
	if p.About == "" {
		return p.Code
	}
	return "// " + p.About + "\n" + p.Code
}

var goodName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// GoodName reports whether name can be a preset's: small letters, digits,
// - and _, forty at most, so that it is a file name anywhere.
func GoodName(name string) bool { return goodName.MatchString(name) }

// Dir is the folder of the person's own presets.
func Dir() string { return filepath.Join(paths.DataDir(), "presets") }

// parse parts a file's text into what it says it is and its code.
func parse(name, text string, own bool) Preset {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	p := Preset{Name: name, Own: own}
	if len(lines) > 0 {
		if about, ok := strings.CutPrefix(strings.TrimSpace(lines[0]), "//"); ok && !saysOfAChain(about) {
			p.About = strings.TrimSpace(about)
			lines = lines[1:]
		}
	}
	p.Code = strings.Trim(strings.Join(lines, "\n"), "\n")
	return p
}

// saysOfAChain reports whether a first comment is one a set reads (// lead
// plays…, // lead vel…) and not a line about the preset.
func saysOfAChain(about string) bool {
	f := strings.Fields(about)
	if len(f) < 2 {
		return false
	}
	switch f[1] {
	case "plays", "through", "vel", "len", "sends", "ducks", "swing", "humanise", "humanize":
		return true
	}
	return false
}

// Builtin are the presets that come with the program, in order of name.
func Builtin() []Preset {
	ents, _ := fs.ReadDir(sounds, "sounds")
	var out []Preset
	for _, e := range ents {
		b, err := sounds.ReadFile("sounds/" + e.Name())
		if err != nil {
			continue
		}
		out = append(out, parse(strings.TrimSuffix(e.Name(), Ext), string(b), false))
	}
	return out
}

// Own are the presets in dir, in order of name. A file that is not a
// plain file, is too large or has a name a preset cannot have is passed
// over; a folder that is not there has none.
func Own(dir string) []Preset {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Preset
	for _, e := range ents {
		name, ok := strings.CutSuffix(e.Name(), Ext)
		if !ok || !GoodName(name) || !e.Type().IsRegular() {
			continue
		}
		if in, err := e.Info(); err != nil || in.Size() > MaxSize {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		out = append(out, parse(name, string(b), true))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ErrExists is Save's answer when dir has a preset of that name already.
var ErrExists = errors.New("there is a preset of that name already")

// Save writes p into dir, making the folder if need be, and gives the
// file. A preset of the same name is left as it is (ErrExists) unless
// replace says to write over it.
func Save(dir string, p Preset, replace bool) (string, error) {
	if !GoodName(p.Name) {
		return "", fmt.Errorf("a preset's name is small letters, digits, - and _ (my-bass), forty at most")
	}
	if strings.TrimSpace(p.Code) == "" {
		return "", errors.New("there is nothing to save")
	}
	text := p.Text() + "\n"
	if len(text) > MaxSize {
		return "", errors.New("that is too much for a preset")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file := filepath.Join(dir, p.Name+Ext)
	if _, err := os.Lstat(file); err == nil {
		if !replace {
			return file, ErrExists
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return file, safefile.WriteString(file, text, 0o644)
}

// Delete takes the preset called name out of dir.
func Delete(dir, name string) error {
	if !GoodName(name) {
		return errors.New("no such preset")
	}
	return os.Remove(filepath.Join(dir, name+Ext))
}
