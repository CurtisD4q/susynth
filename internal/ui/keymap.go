package ui

// altKeys is every key that Alt gives a meaning on the Play page: those
// that are made, and those kept for what is planned, so that two commands
// are never given one key and a planned one is not taken by another first.
// keymap_test.go holds the code to it: a key the code handles is here as
// made, and a key here as planned is not yet handled.
//
// A letter and its capital are two keys: a terminal sends Alt+Shift+j as
// ESC and J. Alt+[ never arrives (ESC [ begins a cursor key), and Alt+m
// in capitals is an old name for the page before.
var altKeys = []altBinding{
	{keys: "\r", does: "run the code"},
	{keys: "123456789", does: "say how a track is muted, stopped and soloed"},
	{keys: "u", does: "mute a track, by number"},
	{keys: "k", does: "stop a track, by number"},
	{keys: "s", does: "solo a track, by number"},
	{keys: "-_", does: "the cursor's chain: its level down"},
	{keys: "=+", does: "the cursor's chain: its level up"},
	{keys: ",<", does: "the cursor's chain: close its filter"},
	{keys: ".>", does: "the cursor's chain: open its filter"},
	{keys: "i", does: "mix in the next set"},
	{keys: "o", does: "fade out the old set"},
	{keys: "l", does: "the log in the right-hand pane"},
	{keys: "r", does: "choose the right-hand pane"},
	{keys: "c", does: "give the right-hand pane the keys"},
	{keys: "v", does: "a new window"},
	{keys: "x", does: "export a MIDI file"},
	{keys: "w", does: "write the live moves into the set"},
	{keys: "jJ", does: "a song's next and previous section, when this one ends"},
	{keys: "}{", does: "a song's next and previous section, at the next bar"},
	{keys: "g", does: "go to a section by name"},
	{keys: "h", does: "hold the section"},
	{keys: "n", does: "perform: the next set"},
	{keys: "p", does: "perform: the set before"},
	{keys: "t", does: "the next theme"},
	{keys: "a", does: "the next audio output"},
	{keys: "m", does: "the pages pop-up", elsewhere: true},
	{keys: "fF]", does: "the next page", elsewhere: true},
	{keys: "bB[M", does: "the page before", elsewhere: true},

	{keys: "e", does: "run the cursor's chain alone", planned: true},
	{keys: "S", does: "solo the cursor's chain", planned: true},
	{keys: "y", does: "write a chord or a scale", planned: true},
	{keys: "U", does: "transpose up", planned: true},
	{keys: "D", does: "transpose down", planned: true},
	{keys: "q", does: "swing and humanise", planned: true},
	{keys: "d", does: "a note's level and length", planned: true},
	{keys: "z", does: "browse sounds and presets", planned: true},
	{keys: "X", does: "export the sound, in a format", planned: true},
	{keys: "P", does: "pack the song and all it needs into one file", planned: true},
	{keys: "A", does: "the arrangement", planned: true},
	{keys: "W", does: "the automation of a control", planned: true},
}

// altBinding is what Alt and any one of keys does.
type altBinding struct {
	keys string
	does string
	// planned: kept for a command that is not made yet.
	planned bool
	// elsewhere: handled before altKey (handleKey, pageStep).
	elsewhere bool
}

// altKeyFor is the binding of Alt and r, if there is one.
func altKeyFor(r rune) (altBinding, bool) {
	for _, b := range altKeys {
		for _, k := range b.keys {
			if k == r {
				return b, true
			}
		}
	}
	return altBinding{}, false
}
