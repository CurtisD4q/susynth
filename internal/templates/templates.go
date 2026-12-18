// Package templates holds the sets a new sets folder starts with: one for
// each of a few kinds of music, each a whole song to play, read and change.
package templates

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/CurtisD4q/min-base/safefile"
)

//go:embed sets/*.glicol
var sets embed.FS

// Version counts the times the templates were added to: a sets folder is
// given them once for each (config.Templates says which it has had), so
// one the person deleted or changed stays as they left it.
const Version = 1

// Names are the templates' file names (template-house.glicol), in order.
func Names() []string {
	ents, _ := fs.ReadDir(sets, "sets")
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

// Read is a template's code.
func Read(name string) (string, error) {
	b, err := sets.ReadFile("sets/" + name)
	return string(b), err
}

// Install writes the templates into the sets folder, making it if need be,
// and says which it wrote. A file that is there already is left alone.
func Install(dir string) (added []string, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for _, name := range Names() {
		p := filepath.Join(dir, name)
		if _, serr := os.Lstat(p); serr == nil {
			continue
		} else if !errors.Is(serr, fs.ErrNotExist) {
			return added, serr
		}
		code, rerr := Read(name)
		if rerr != nil {
			return added, rerr
		}
		if werr := safefile.WriteString(p, code, 0o644); werr != nil {
			return added, werr
		}
		added = append(added, name)
	}
	return added, nil
}
