package glicol

import "strings"

// OwnSound is what a chain's sound is called while Glicol's own nodes make
// it, and nothing has yet said what it plays.
const OwnSound = "glicol"

// Drum is the drum or sample a voice strikes (the node after a seq: bd, sn
// and hh, and sp:NAME for the sample NAME), as the roll and MIDI files name
// it, and what the Tracks pane says a track that played it last played. A
// voice that plays pitches (sawsynth) is neither: "" and "".
//
// This is Glicol's answer to a question the engine asks of every language:
// the engine itself knows no voice by name.
func Drum(voice string) (drum, shown string) {
	switch voice {
	case "bd", "sn", "hh":
		return voice, voice
	}
	if s, ok := strings.CutPrefix(voice, "sp:"); ok && s != "" {
		return s, "@sp." + s
	}
	return "", ""
}
