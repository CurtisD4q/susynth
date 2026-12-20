//go:build linux && (amd64 || arm64)

package vst3

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"github.com/susynth/susynth-glicol/internal/plugin"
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

// cProgramListInfo is Steinberg::Vst::ProgramListInfo.
type cProgramListInfo struct {
	id    int32
	name  [128]uint16
	count int32
}

// programPrefix begins the location of one of a plug-in's own programs.
const programPrefix = "program:"

// programs are the sounds a plug-in keeps inside itself (a synth's banks,
// such as Dexed's cartridge), as its IUnitInfo lists them, when it has a
// control that picks one: each is a preset at program:INDEX. The list is
// the one with as many programs as that control has steps.
func (in *Instance) programs() []plugin.Preset {
	if !in.hasProg || in.ctrl == 0 {
		return nil
	}
	u := query(in.ctrl, &iidUnitInfo)
	if u == 0 {
		return nil
	}
	defer release(u)
	const fnListCount, fnListInfo, fnProgramName = 5, 6, 7
	lists := int(call(u, fnListCount))
	for i := 0; i < lists && i < 64; i++ {
		var li cProgramListInfo
		if call(u, fnListInfo, uintptr(i), uintptr(unsafe.Pointer(&li))) != resultOK || li.count <= 0 || li.count > 1<<16 {
			continue
		}
		if in.progSteps > 0 && int(li.count) != in.progSteps+1 {
			continue
		}
		out := make([]plugin.Preset, 0, li.count)
		for j := int32(0); j < li.count; j++ {
			var name [128]uint16
			n := ""
			if call(u, fnProgramName, uintptr(uint32(li.id)), uintptr(j), uintptr(unsafe.Pointer(&name))) == resultOK {
				n = strings.TrimSpace(str16(name[:]))
			}
			if n == "" {
				n = fmt.Sprintf("Program %d", j+1)
			}
			out = append(out, plugin.Preset{Name: n, Location: fmt.Sprintf("%s%d", programPrefix, j)})
		}
		if in.progSteps == 0 {
			in.progSteps = len(out) - 1
		}
		return out
	}
	return nil
}

// Presets lists the plug-in's own programs, then its .vstpreset files in
// the usual folders.
func (in *Instance) Presets() []plugin.Preset {
	progs := in.programs()
	out := progs
	for _, d := range presetDirs(in.info) {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.EqualFold(filepath.Ext(p), ".vstpreset") && len(out) < 20000 {
				out = append(out, plugin.Preset{Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Location: p})
			}
			return nil
		})
	}
	files := out[len(progs):]
	sort.SliceStable(files, func(i, j int) bool { return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name) })
	return out
}

// LoadPreset gives the plug-in the sound saved in a .vstpreset file, or
// picks one of its own programs.
func (in *Instance) LoadPreset(p plugin.Preset) error {
	if n, ok := strings.CutPrefix(p.Location, programPrefix); ok {
		i, err := strconv.Atoi(n)
		if err != nil || !in.hasProg || i < 0 || (in.progSteps > 0 && i > in.progSteps) {
			return fmt.Errorf("%s has no program %s", in.info.Name, n)
		}
		v := 0.0
		if in.progSteps > 0 {
			v = float64(i) / float64(in.progSteps)
		}
		in.SetParam(in.prog, v, 0)
		return nil
	}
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
