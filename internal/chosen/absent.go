package chosen

import (
	"fmt"
	"os"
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
		if !has(k.Extensions, ext) || strings.EqualFold(ext, Ending) && Why() == nil {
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
		return fmt.Errorf("%s is a %s set, and the %s module, which plays %s sets, is not added. %s", base, k.Title, k.Name, strings.ToLower(ext), k.Line("add"))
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
	case modules.Had(modules.Dir(), ext) != "":
		return fmt.Errorf("%s: no language here has %s sets: the %s module had them, and was taken away. There is %s", base, ext, modules.Had(modules.Dir(), ext), strings.Join(ends, " "))
	case len(ends) == 1:
		return fmt.Errorf("%s: no language here has %s sets: there is %s", base, ext, ends[0])
	}
	return fmt.Errorf("%s: no language here has %s sets: there are %s", base, ext, strings.Join(ends, " "))
}

// ToCheck are the files in the folder dir that are sets of a language that is here,
// however the letters of their ending are written, and those that are sets of one
// that susynth knows of and that is not here.
func ToCheck(dir string) (sets, notHere []string) {
	in, _ := os.ReadDir(dir)
	for _, e := range in {
		file := filepath.Join(dir, e.Name())
		if st, err := os.Stat(file); err != nil && e.IsDir() || err == nil && st.IsDir() {
			continue
		}
		ext := filepath.Ext(file)
		switch {
		case IsSet(file), For(file) != nil:
			sets = append(sets, file)
		case ext != "" && slices.ContainsFunc(modules.KnownModules(), func(k modules.Known) bool { return has(k.Extensions, ext) }):
			notHere = append(notHere, file)
		}
	}
	return sets, notHere
}

// ReadAs says that a file is read as a set in the main language although its
// ending is no language's; "" where that is not so.
func ReadAs(file string) string {
	ext := filepath.Ext(file)
	if ext == "" || strings.EqualFold(ext, Ending) || For(file) != nil || NotHere(file) != nil {
		return ""
	}
	return "no language here has " + ext + " sets: it is read as " + Reader().Describe().Titled()
}
