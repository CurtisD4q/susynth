package lang

// What follows is where a part's notes are written, for a sequencer to
// light each as it plays.

// Span is a stretch of one line of the code: its line, from 1, and its
// first and past-last columns in characters (runes), from 0.
type Span struct {
	Line int    `json:"line"`
	From int    `json:"from"`
	To   int    `json:"to"`
	Text string `json:"text"` // what the code says there
}

// Step is one note a part plays in its bar: where in the bar (0 up to 1),
// the MIDI note it names (0 for one the language picks as it plays) and where it is written.
type Step struct {
	At   float64 `json:"at"`
	Note int     `json:"note"`
	Span Span    `json:"span"`
	// Level is how hard the set says the note is played, above 0 and up
	// to 1, and Beats how long it says it is held. 0: the set does not
	// say, and the note is as its chain makes it.
	Level float64 `json:"level"`
	Beats float64 `json:"beats"`
	Word  string  `json:"word"`  // what it sings (lead sings ah oo)
	From  int     `json:"from"`  // the note it slides from; 0: it does not
	Glide float64 `json:"glide"` // the beats that takes
}

// Steps is what lights up when a heard part's notes play: the steps of
// the one run of notes that gives them, how fast it goes round (Speed), and
// the part's name, for a note no step can be found for.
type Steps struct {
	Name  Span    `json:"name"`
	Speed float64 `json:"speed"`
	Steps []Step  `json:"steps"` // nil when the part has none, or more than one could play
	// Fresh numbers what plays these notes, where the language makes it
	// anew: another number is other voices, which begin when they are
	// taken in.
	Fresh int `json:"fresh"`
}

// Find is the step a note played at phase (0 up to 1, through the
// part's bar) is, if one is there: within tol of the bar and naming that note
// (or one the language picks as it plays, whose note cannot be known here).
func (s Steps) Find(phase float64, note int, tol float64) (Step, bool) {
	var best Step
	near, found := tol, false
	for _, st := range s.Steps {
		d := phase - st.At
		if d > 0.5 {
			d--
		} else if d < -0.5 {
			d++
		}
		if d < 0 {
			d = -d
		}
		if d <= near && (st.Note == 0 || st.Note == note) && (!found || d < near) {
			best, near, found = st, d, true
		}
	}
	return best, found
}
