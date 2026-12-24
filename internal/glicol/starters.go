package glicol

import (
	"embed"
	"io/fs"
	"sort"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// The sets Glicol comes with: one for each of a few kinds of music, each
// a whole song to play, read and change (lang.Starter).
//
//go:embed starters/*.glicol
var starterFiles embed.FS

// startersVersion counts the times the starter sets were added to: a
// sets folder is given them once for each.
const startersVersion = 1

// Starters are Glicol's starter sets, in order of name: each its file's
// name, what its first comment says of it, and its code.
func (asLang) Starters() (int, []lang.Entry) {
	ents, _ := fs.ReadDir(starterFiles, "starters")
	var out []lang.Entry
	for _, e := range ents {
		b, err := starterFiles.ReadFile("starters/" + e.Name())
		if err != nil {
			continue
		}
		about, _, _ := strings.Cut(string(b), "\n")
		about = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(about), CommentMark))
		out = append(out, lang.Entry{Name: e.Name(), Group: "Templates", Desc: about, Example: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return startersVersion, out
}
