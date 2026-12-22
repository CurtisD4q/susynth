package ui

// lineControls says, for every kind of line a set can have, where in the
// editor it is changed without typing it: a panel, a page or a key. One
// that begins "typed:" has no control, and says why it is left to the
// code. A test holds this to the kinds the set's readers know, so a new
// kind of line cannot be added without deciding which it is.
var lineControls = map[string]string{
	// the set (glicol/comments.go)
	"bpm":         "the song panel (Alt+N): Tempo",
	"bpm link":    "typed: it only says the tempo is the Link session's (Settings has Link)",
	"link bpm":    "typed: the tempo a Link session is started at, said once",
	"time":        "the song panel (Alt+N): Time",
	"glicol":      "typed: which engine plays the set is chosen once, by whoever writes it",
	"section":     "the arrangement (Alt+A)",
	"song repeat": "the arrangement (Alt+A): l",
	"sectempo":    "the arrangement (Alt+A): tempo",
	"seckey":      "the arrangement (Alt+A): key",
	"seclevel":    "the arrangement (Alt+A): level",
	"bus":         "typed: a bus is made once, in the code; the chain panel sends to it",
	"sends":       "the chain panel (Alt+C): Send",
	"ducks":       "the chain panel (Alt+C): Ducks under",
	"plug-in":     "the chain panel (Alt+C): Sound and Effects; the Plug-ins page",
	"set":         "a plug-in's controls (the Plug-ins page)",
	"lfo":         "a plug-in's controls: o",
	"move":        "automation (Alt+W), and Alt+w for live moves",
	"level":       "the Mixer: K keeps the mix",
	"gain":        "the chain panel (Alt+C): Level",
	"record":      "the sample panel (Alt+E): r",
	"fit":         "the sample panel (Alt+E): f, + -, g, t",
	"midi":        "the MIDI device (Alt+K): Enter on a pad or fader",
	"midiplay":    "the MIDI device (Alt+K): m",
	"master":      "the Mixer: the master's controls",
	"swing":       "Alt+q",
	"humanise":    "Alt+q",
	"vel":         "a track's steps (Enter in Tracks): + -; Alt+d",
	"len":         "a track's steps (Enter in Tracks): , .; Alt+d",
	"tag":         "typed: a song's title and artist are words",
	"score":       "the kinds below",
	// the score (score/rules.go)
	"chords":  "the song panel (Alt+N): Chords",
	"drummer": "the song panel (Alt+N): Drummer",
	"follows": "the chain panel (Alt+C): Follows",
	"arp":     "the chain panel (Alt+C): Arp",
	"strum":   "the chain panel (Alt+C): Strum",
	"slide":   "the chain panel (Alt+C): Slide; Alt+G; g in a track's steps",
	"pattern": "typed: a pattern is notes, written",
	"in":      "typed: what a part plays in a section is a pattern's name, or notes",
	"about":   "typed: a pattern's levels and lengths are written with it",
	"sings":   "typed: the words a voice sings",
}
