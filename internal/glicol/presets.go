package glicol

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/CurtisD4q/susynth/internal/presets"
	"github.com/CurtisD4q/susynth/internal/songmodel"
)

// The presets that come with Glicol: each a file of plain Glicol, whose
// first line says what it is.
//
//go:embed presets/*.glicol
var presetFiles embed.FS

// shelf reads and writes a preset in Glicol.
var shelf = presets.Shelf{Ext: ".glicol", Mark: "//"}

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
		p := shelf.Read(strings.TrimSuffix(e.Name(), shelf.Ext), string(b), false)
		out = append(out, songmodel.Sound{Name: p.Name, Group: "Presets", Desc: p.About, Example: shelf.Text(p)})
	}
	return out
}
