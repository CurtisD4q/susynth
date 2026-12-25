package chosen

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// What the files of a set are called. A set in the main language is called
// by its file's name without the ending: night.glicol is the set "night".
// One in another language is called by the whole name, door.knock, so that
// two sets with one name in two languages are two sets: in a list, in the
// settings, and in what is kept beside them (door.state is door.glicol's,
// door.knock.state is door.knock's).

// Ending is the ending of the main language's sets, with its dot. It is
// the one a set has when nothing says another, and it is known without
// that language's module.
const Ending = ".glicol"

// Endings are the endings that sets have here, each with its dot: the
// main language's, and those of the others by name.
func Endings() []string {
	ends := []string{Ending}
	for _, l := range All() {
		for _, e := range l.Extensions {
			if e != "" && !slices.Contains(ends, e) {
				ends = append(ends, e)
			}
		}
	}
	return ends
}

// EndingOf is the ending of file, where it is one that sets have; "" where
// it is not.
func EndingOf(file string) string {
	ext := filepath.Ext(file)
	if ext == Ending || ext != "" && For(file) != nil {
		return ext
	}
	return ""
}

// IsSet says whether file has a set's ending.
func IsSet(file string) bool { return EndingOf(file) != "" }

// SetName is what the set in file is called, and SetFile the name of the
// file of the set called name, with no folder.
func SetName(file string) string { return strings.TrimSuffix(filepath.Base(file), Ending) }

func SetFile(name string) string {
	if IsSet(name) {
		return name
	}
	return name + Ending
}

// Stem is what the names of the files kept beside the set in file begin
// with, in its folder: its state's is this with .state after it.
func Stem(file string) string {
	ext := filepath.Ext(file)
	if ext != Ending && IsSet(file) {
		return file
	}
	return strings.TrimSuffix(file, ext)
}

// OfStem is the file whose Stem is stem.
func OfStem(stem string) string {
	return filepath.Join(filepath.Dir(stem), SetFile(filepath.Base(stem)))
}

// Numbered is the name of another set beside the one called name:
// night-2, door-2.knock.
func Numbered(name string, n int) string {
	ext := EndingOf(name)
	return strings.TrimSuffix(name, ext) + "-" + strconv.Itoa(n) + ext
}
