package chosen

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// NotHere is why the set in file cannot be read: no language that is added has
// its ending. It says which module plays such sets and how to add it, where
// susynth knows of one. nil where a language has the ending, and for a file whose
// ending is nobody's where there is a main language: that is read as one of its
// (ReadAs says so).
func NotHere(file string) error {
	if For(file) != nil {
		return nil
	}
	base, ext := filepath.Base(file), filepath.Ext(file)
	for _, k := range modules.KnownModules() {
		if !slices.Contains(k.Extensions, ext) || ext == Ending && Why() == nil {
			continue
		}
		for _, f := range modules.List(modules.Dir()) {
			switch {
			case f.Name != k.Name:
			case f.Err != nil:
				return fmt.Errorf("%s is a %s set, and the %s module, which plays those, cannot be used: %w", base, k.Title, k.Name, f.Err)
			default:
				return fmt.Errorf("%s is a %s set, and the %s module you have (%s) does not play those: a later one does. %s", base, k.Title, k.Name, f.Version, k.Line("add -replace"))
			}
		}
		return fmt.Errorf("%s is a %s set, and the %s module, which plays %s sets, is not added. %s", base, k.Title, k.Name, ext, k.Line("add"))
	}
	if Why() == nil {
		return nil
	}
	var ends []string
	for _, l := range All() {
		ends = append(ends, l.Extensions...)
	}
	switch {
	case len(ends) == 0:
		return Why()
	case ext == "":
		return fmt.Errorf("%s has no ending, which says what language a set is in: here that can be %s", base, strings.Join(ends, " "))
	}
	return fmt.Errorf("%s: no language here has %s sets: there are %s", base, ext, strings.Join(ends, " "))
}

// ReadAs says that a file is read as a set in the main language although its
// ending is no language's; "" where that is not so.
func ReadAs(file string) string {
	ext := filepath.Ext(file)
	if ext == "" || ext == Ending || For(file) != nil || NotHere(file) != nil {
		return ""
	}
	return "no language here has " + ext + " sets: it is read as " + Reader().Describe().Titled()
}
