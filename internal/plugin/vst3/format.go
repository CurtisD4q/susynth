package vst3

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// Format is VST3 as a plugin.Format.
type Format struct{}

func (Format) Name() string         { return "vst3" }
func (Format) Extensions() []string { return []string{".vst3"} }

// Dirs are where VST3 plug-ins live on Linux (~/.vst3, /usr/lib/vst3,
// /usr/local/lib/vst3), then the folders in VST3_PATH.
func (Format) Dirs() []string {
	if !Supported {
		return nil
	}
	home, _ := os.UserHomeDir()
	out := []string{filepath.Join(home, ".vst3"), "/usr/lib/vst3", "/usr/local/lib/vst3"}
	if os.Getenv("SUSYNTH_SONICPI_PLUGIN_PATH_ONLY") != "" {
		out = nil // only the folders named in VST3_PATH
	}
	for _, d := range filepath.SplitList(os.Getenv("VST3_PATH")) {
		if d != "" {
			out = append(out, d)
		}
	}
	return out
}

// Scan finds .vst3 bundles (folders) and single files under dirs and lists
// the plug-ins in each. One that will not load is skipped.
func (f Format) Scan(dirs []string) ([]plugin.Info, error) {
	var out []plugin.Info
	seen := map[string]bool{}
	for _, d := range dirs {
		// a folder that is a link to another (as a dotfiles manager makes
		// ~/.vst3) is searched where it leads: WalkDir does not follow links
		if real, err := filepath.EvalSymlinks(d); err == nil {
			d = real
		}
		filepath.WalkDir(d, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			// the folder being searched is never itself a plug-in, even
			// though the usual one is named ~/.vst3
			if path == d || !strings.EqualFold(filepath.Ext(path), ".vst3") {
				return nil
			}
			if !seen[path] {
				seen[path] = true
				if lib, err := Open(path); err == nil {
					out = append(out, lib.Plugins()...)
					if len(lib.Plugins()) == 0 {
						lib.Close()
					}
				}
			}
			if e.IsDir() {
				return fs.SkipDir // a bundle: do not look inside it for more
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
