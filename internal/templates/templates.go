// Package templates puts a language's starter sets into a new sets
// folder: one for each of a few kinds of music, each a whole song to
// play, read and change. The sets are the language's to give
// (lang.Starter); this package holds none.
package templates

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// MaxSize is the most one starter set may hold.
const MaxSize = 1 << 20

// goodName is a set's file name: nothing that leaves the sets folder.
var goodName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

// Install writes the sets into the sets folder dir, making it if need
// be, and says which it wrote. A file that is there already is left
// alone. A set whose name is not a plain file's, or that is larger than a
// set is, is an error, and none after it is written.
func Install(dir string, sets []lang.Entry) (added []string, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for _, set := range sets {
		if !goodName.MatchString(set.Name) || len(set.Example) > MaxSize {
			return added, fmt.Errorf("%q is not a set to add: its name is not a plain file's, or it is too large", set.Name)
		}
		p := filepath.Join(dir, set.Name)
		if _, serr := os.Lstat(p); serr == nil {
			continue
		} else if !errors.Is(serr, fs.ErrNotExist) {
			return added, serr
		}
		if werr := safefile.WriteString(p, set.Example, 0o644); werr != nil {
			return added, werr
		}
		added = append(added, set.Name)
	}
	return added, nil
}
