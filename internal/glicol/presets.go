package glicol

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// The presets that come with Glicol: each a file of plain Glicol, whose
// first line says what it is.
//
//go:embed presets/*.glicol
var presetFiles embed.FS

// presetExt ends a preset's file name.
const presetExt = ".glicol"

// Presets are the presets that come with Glicol, in order of name: each
// one's example is what goes into a set.
func (asLang) Presets() []songmodel.Sound {
	ents, _ := fs.ReadDir(presetFiles, "presets")
	var out []songmodel.Sound
	for _, e := range ents {
		b, err := presetFiles.ReadFile("presets/" + e.Name())
		if err != nil {
			continue
		}
		p := songmodel.ReadPreset(CommentMark, strings.TrimSuffix(e.Name(), presetExt), string(b), false)
		out = append(out, songmodel.Sound{Name: p.Name, Group: "Presets", Desc: p.About, Example: p.Text(CommentMark)})
	}
	return out
}
