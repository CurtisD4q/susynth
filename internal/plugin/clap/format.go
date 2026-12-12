package clap

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// Format is CLAP as a plugin.Format.
type Format struct{}

func (Format) Name() string         { return "clap" }
func (Format) Extensions() []string { return []string{".clap"} }

// Dirs are where CLAP's spec says plug-ins live on this system, then the
// folders in CLAP_PATH. With SUSYNTH_SONICPI_PLUGIN_PATH_ONLY set, only those.
func (Format) Dirs() []string {
	home, _ := os.UserHomeDir()
	var out []string
	switch runtime.GOOS {
	case "darwin":
		out = []string{filepath.Join(home, "Library/Audio/Plug-Ins/CLAP"), "/Library/Audio/Plug-Ins/CLAP"}
	case "windows":
		out = []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs/Common/CLAP"), filepath.Join(os.Getenv("COMMONPROGRAMFILES"), "CLAP")}
	default:
		out = []string{filepath.Join(home, ".clap"), "/usr/lib/clap", "/usr/local/lib/clap"}
	}
	if os.Getenv("SUSYNTH_SONICPI_PLUGIN_PATH_ONLY") != "" {
		out = nil // only the folders named in CLAP_PATH: for tests, and for a tidy machine
	}
	for _, d := range filepath.SplitList(os.Getenv("CLAP_PATH")) {
		if d != "" {
			out = append(out, d)
		}
	}
	return out
}

// Scan finds .clap files under dirs (a macOS bundle counts as one) and
// lists the plug-ins in each. A file that will not load is skipped.
func (f Format) Scan(dirs []string) ([]plugin.Info, error) {
	var out []plugin.Info
	seen := map[string]bool{}
	for _, d := range dirs {
		// a folder that is a link to another (as a dotfiles manager makes
		// ~/.clap) is searched where it leads: WalkDir does not follow links
		if real, err := filepath.EvalSymlinks(d); err == nil {
			d = real
		}
		filepath.WalkDir(d, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			// the folder being searched is never itself a plug-in, even
			// though the usual one on Linux is named ~/.clap
			if path == d || !strings.EqualFold(filepath.Ext(path), ".clap") {
				return nil
			}
			if !seen[path] {
				seen[path] = true
				if lib, err := Open(path); err == nil {
					out = append(out, lib.Plugins()...)
				}
			}
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		})
	}
	return out, nil
}

// Load makes the plug-in an Info names.
func (Format) Load(info plugin.Info) (plugin.Instance, error) {
	lib, err := Open(info.Path)
	if err != nil {
		return nil, err
	}
	in, err := lib.New(info.ID)
	if err != nil {
		return nil, err
	}
	return in, nil
}

var _ plugin.Format = Format{}
