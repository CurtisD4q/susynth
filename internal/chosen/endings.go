package chosen

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// What the files of a set are called. Two sets that are two files never
// have one name, nor one file kept beside them, whatever they are called:
//
//   - A set in the main language is called by its file's name without the
//     ending: night.glicol is "night", and its state is night.state. Where
//     what is left could be another set's file, it is called by the whole
//     name: door.knock.glicol, with a language there whose ending is .knock.
//   - One in another language is called by the whole name: door.knock, with
//     door.knock.state.
//   - A file with no set's ending can be opened by its path, and is read in
//     the main language: night.txt is "./night.txt", with
//     night.txt.file.state, for "night.txt" is the set in night.txt.glicol.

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

// SetName is what the set in file is called.
func SetName(file string) string {
	base := filepath.Base(file)
	if !IsSet(base) {
		return "./" + base
	}
	if short, ok := strings.CutSuffix(base, Ending); ok && short != "" && !IsSet(short) {
		return short
	}
	return base
}

// SetFile is the name of the file of the set called name, with no folder.
func SetFile(name string) string {
	if own, ok := strings.CutPrefix(name, "./"); ok {
		return own
	}
	if IsSet(name) {
		return name
	}
	return name + Ending
}

// noEnding ends the Stem of a file that has no set's ending.
const noEnding = ".file"

// Stem is what the names of the files kept beside the set in file begin
// with, in its folder: its state's is this with .state after it.
func Stem(file string) string {
	if filepath.Ext(file) == Ending {
		if short := strings.TrimSuffix(file, Ending); !anothers(short) {
			return short
		}
		return file
	}
	if IsSet(file) {
		return file
	}
	return file + noEnding
}

// anothers says whether stem is, or could be, another file's than that of
// the main language's set with stem for its name: a file in another
// language, one with no set's ending, or one that is there, whose language
// may have been taken away.
func anothers(stem string) bool {
	switch ext := filepath.Ext(stem); {
	case ext == Ending:
		return anothers(strings.TrimSuffix(stem, Ending))
	case ext == noEnding, IsSet(stem), stem == "", os.IsPathSeparator(stem[len(stem)-1]): // the last: a file called .glicol
		return true
	case ext != "":
		st, err := os.Stat(stem)
		return err == nil && st.Mode().IsRegular()
	}
	return false
}

// OfStem is the file whose Stem is stem.
func OfStem(stem string) string {
	if !anothers(stem) {
		return stem + Ending
	}
	return strings.TrimSuffix(stem, noEnding)
}

// SetsIn are the names of the set files in the folder dir, in their order. A
// folder that is called as a set would be (songs.knock) is none.
func SetsIn(dir string) []string {
	var names []string
	in, _ := os.ReadDir(dir)
	for _, e := range in {
		if !IsSet(e.Name()) || e.IsDir() {
			continue
		}
		if st, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && st.IsDir() { // a link to one
			continue
		}
		names = append(names, e.Name())
	}
	return names
}

// Find is the file in dir of the set called name. A name kept from before a
// language was added may now be another's: where there is no such set, and
// there is one in the main language, it is that.
func Find(dir, name string) string {
	file := filepath.Join(dir, SetFile(name))
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(file + Ending); err == nil {
			return file + Ending
		}
	}
	return file
}

// Numbered is the file of another set beside the one in file: night-2.glicol,
// door-2.knock.
func Numbered(file string, n int) string {
	ext := EndingOf(file)
	return strings.TrimSuffix(file, ext) + "-" + strconv.Itoa(n) + ext
}
