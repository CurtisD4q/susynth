package glicol

import (
	"slices"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// OwnSound is what a chain's sound is called while Glicol's own nodes make
// it, and nothing has yet said what it plays.
const OwnSound = "glicol"

// drumNames are the voices of Glicol's engine that are drums or samples
// (the node after a seq: bd, sn and hh, and sp:NAME for the sample NAME).
// A voice that plays pitches (sawsynth) is none.
//
// This is Glicol's answer to a question the engine asks of every language:
// the engine itself knows no voice by name (lang.DrumNamer).
var drumNames = lang.DrumNames{
	Names:    []string{"bd", "sn", "hh"},
	Prefixes: []lang.DrumPrefix{{Prefix: "sp:", Shown: "@sp."}},
}

func (asLang) DrumNames() lang.DrumNames {
	return lang.DrumNames{Names: slices.Clone(drumNames.Names), Prefixes: slices.Clone(drumNames.Prefixes)}
}

// Drum is the drum or sample a voice strikes, as the roll and MIDI files
// name it, and what the Tracks pane says a track that played it last
// played; "" and "" for a voice that plays pitches.
func Drum(voice string) (drum, shown string) { return drumNames.Drum(voice) }
