// Package paths finds susynth's config and data folders and expands
// "~" and "$VAR" in user-supplied paths.
package paths

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const app = "susynth"

// was is the name the program had before it was renamed. A folder it made
// under that name is moved to the new one the first time it is asked for,
// so that a person's sets, recordings and settings are where they left
// them; and its environment variables are still read.
const was = app + "-glicol"

// env is the folder an environment variable names: SUSYNTH_NAME, or the
// variable of the name the program had before.
func env(name string) string {
	if d := os.Getenv("SUSYNTH_" + name); d != "" {
		return d
	}
	return os.Getenv("SUSYNTH_GLICOL_" + name)
}

// under is the program's folder under base. One left under the old name
// is moved to the new name when there is none there yet; if it cannot be
// moved, it is used where it is.
func under(base string) string {
	dir := filepath.Join(base, app)
	if _, err := os.Lstat(dir); err == nil || !os.IsNotExist(err) {
		return dir
	}
	old := filepath.Join(base, was)
	if st, err := os.Stat(old); err != nil || !st.IsDir() {
		return dir
	}
	if err := os.Rename(old, dir); err != nil {
		return old
	}
	return dir
}

// Expand replaces a leading ~ and any $VAR / ${VAR} in p.
func Expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return os.ExpandEnv(p)
}

// ConfigDir is where config.json lives (created on demand).
func ConfigDir() string {
	if d := env("CONFIG"); d != "" {
		return Expand(d)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = Expand("~/.config")
	}
	return under(base)
}

// DataDir is where sets and recordings live.
func DataDir() string {
	if d := env("DATA"); d != "" {
		return Expand(d)
	}
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return under(x)
	}
	return under(Expand("~/.local/share"))
}

// RecoveryDir is where copies of unsaved work are kept for whoever has a data folder
// of their own (SUSYNTH_DATA): in it, so that two who keep their things apart are not
// offered each other's. "" where none is said: they are then where a program's state is.
func RecoveryDir() string {
	d := env("DATA")
	if d == "" {
		return ""
	}
	if a, err := filepath.Abs(Expand(d)); err == nil {
		return filepath.Join(a, "recovery")
	}
	return ""
}

// SetsDir holds saved sets (.glicol files).
func SetsDir() string { return filepath.Join(DataDir(), "sets") }

// MaxSet is the largest file read as a set or a plan: far more than any is,
// and small enough that a wrong path cannot stall the editor or fill the
// memory.
const MaxSet = 1 << 20

// ReadSet reads a set or a plan as SetText has it, or says that the file is too big to be one.
func ReadSet(file string) ([]byte, error) {
	f, err := Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxSet+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxSet {
		return nil, fmt.Errorf("%s is over %d MB: too big to be a set or a plan", filepath.Base(file), MaxSet>>20)
	}
	return []byte(SetText(string(b))), nil
}

// Open opens a file that a person names, to be read. A pipe is opened where
// the shell made it (check <(…), /dev/stdin); one that is a file's name is
// refused, as opening it waits for whoever writes to it.
func Open(file string) (*os.File, error) {
	if fi, err := os.Stat(file); err == nil && fi.Mode()&os.ModeNamedPipe != 0 && !fromShell(filepath.Clean(file)) {
		return nil, fmt.Errorf("%s is not a file", filepath.Base(file))
	}
	return os.Open(file)
}

func fromShell(file string) bool {
	return file == "/dev/stdin" || strings.HasPrefix(file, "/dev/fd/") || strings.HasPrefix(file, "/proc/self/fd/")
}

// RecordingsDir holds recorded WAV files.
func RecordingsDir() string { return filepath.Join(DataDir(), "recordings") }

// Ensure creates dir (and parents) and returns it.
func Ensure(dir string) (string, error) {
	return dir, os.MkdirAll(dir, 0o755)
}

// SamplesDir holds user WAV samples (one sub-folder per bank).
func SamplesDir() string { return filepath.Join(DataDir(), "samples") }

// SetlistFile is the performance set list, one set name per line.
func SetlistFile() string { return filepath.Join(ConfigDir(), "setlist.txt") }

// CacheDir holds Glicol's engine compiled to machine code, so later starts
// are quick.
func CacheDir() string {
	if d := env("CACHE"); d != "" {
		return Expand(d)
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = Expand("~/.cache")
	}
	return filepath.Join(base, app, "glicol")
}
