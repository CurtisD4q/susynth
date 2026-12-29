package lang

import "strings"

// An engine says what played each note by a name of its own (a Note's
// Voice). Which of those names are drums, and what each is called, is the
// language's to say: the program knows no voice by name. It is said once,
// as data, because it is needed for every note, on the thread that
// renders, where a language cannot be asked.

// DrumNames says which voices are drums or samples, and no pitch.
type DrumNames struct {
	// Names are the voices that are a drum by their own name (bd): the
	// drum is called that, and shown as that.
	Names []string `json:"names"`
	// Prefixes are the voices that are a drum by what follows a prefix
	// (sp:808bd is the sample 808bd).
	Prefixes []DrumPrefix `json:"prefixes"`
}

// DrumPrefix is a prefix that makes a voice a drum: the drum is what
// follows it, and is shown as Shown and that ("@sp." and 808bd).
type DrumPrefix struct {
	Prefix string `json:"prefix"`
	Shown  string `json:"shown"`
}

// DrumNamer is a language that says which of its engine's voices are
// drums.
type DrumNamer interface {
	DrumNames() DrumNames
}

// Drum is the drum or sample a voice strikes, as the roll and MIDI files
// name it, and what a track that played it is said to have played. A
// voice that plays pitches is neither: "" and "".
func (d DrumNames) Drum(voice string) (drum, shown string) {
	for _, n := range d.Names {
		if n == voice && n != "" {
			return voice, voice
		}
	}
	for _, p := range d.Prefixes {
		if s, ok := strings.CutPrefix(voice, p.Prefix); ok && s != "" && p.Prefix != "" {
			return s, p.Shown + s
		}
	}
	return "", ""
}
