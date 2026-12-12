//go:build linux && (amd64 || arm64)

package vst3

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// presetDirs are where VST3 says a plug-in's .vstpreset files are kept:
// <place>/<vendor>/<plug-in>/, in the user's folder and the system's.
func presetDirs(info plugin.Info) []string {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, ".vst3", "presets"))
	}
	roots = append(roots, "/usr/share/vst3/presets", "/usr/local/share/vst3/presets")
	for _, d := range filepath.SplitList(os.Getenv("VST3_PRESET_PATH")) {
		if d != "" {
			roots = append(roots, d)
		}
	}
	var out []string
	for _, r := range roots {
		out = append(out, filepath.Join(r, info.Vendor, info.Name))
	}
	return out
}

// Presets lists the plug-in's .vstpreset files in the usual folders.
func (in *Instance) Presets() []plugin.Preset {
	var out []plugin.Preset
	for _, d := range presetDirs(in.info) {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.EqualFold(filepath.Ext(p), ".vstpreset") && len(out) < 20000 {
				out = append(out, plugin.Preset{Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Location: p})
			}
			return nil
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// LoadPreset gives the plug-in the sound saved in a .vstpreset file.
func (in *Instance) LoadPreset(p plugin.Preset) error {
	if !strings.EqualFold(filepath.Ext(p.Location), ".vstpreset") {
		return fmt.Errorf("a VST3 plug-in loads .vstpreset files (%s is not one)", filepath.Base(p.Location))
	}
	fi, err := os.Stat(p.Location)
	if err != nil {
		return err
	}
	if fi.Size() > 256<<20 {
		return fmt.Errorf("%s is too big to be a preset", filepath.Base(p.Location))
	}
	b, err := os.ReadFile(p.Location)
	if err != nil {
		return err
	}
	st, err := PresetState(b, in.info.ID)
	if err != nil {
		return err
	}
	return in.LoadState(st)
}

var _ plugin.Presetter = (*Instance)(nil)
