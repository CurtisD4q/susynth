package glicol

import (
	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// SongLook is what a set says of its song (internal/songmodel gathers it).
type SongLook = songmodel.SongLook

// ChordsText is a chords line: everywhere, or in a section.
func ChordsText(section, chords string) string { return songmodel.ChordsText(section, chords) }

// ChordsOf is what a chords line names, as it is written.
func ChordsOf(r *score.Rule) string { return songmodel.ChordsOf(r) }

// DrummerText is a drummer's line: everywhere, or in a section. was, when
// there is one, gives the drums it names by other names.
func DrummerText(section, style string, busy float64, fill int, was *score.Rule) string {
	return songmodel.DrummerText(section, style, busy, fill, was)
}
