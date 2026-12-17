package live

import (
	"fmt"

	"github.com/susynth/susynth-glicol/internal/glicoljs"
	"github.com/susynth/susynth-glicol/internal/synth"
)

// WithJS runs the JavaScript that code written for glicol.org carries
// between ## and # as glicol.org runs it (package glicoljs), and gives the
// code with each one's value in its place, what it said, and where the
// places in the code it gives were written (nil when there was no
// JavaScript). setBPM becomes a // bpm line at the end, which is the tempo
// the program reads.
func WithJS(code string) (string, []Note, *glicoljs.Map) {
	if !glicoljs.Has(code) {
		return code, nil, nil
	}
	res := glicoljs.Run(code, sampleNames())
	var notes []Note
	for _, n := range res.Notes {
		text := n.Text
		if n.Warn {
			text = fmt.Sprintf("line %d: %s", n.Line, n.Text)
		}
		notes = append(notes, Note{Kind: "log", Warn: n.Warn, Text: text})
	}
	if res.Amp > 0 {
		notes = append(notes, Note{Kind: "log", Warn: true, Text: "trackAmp is not used here: each track's level is its fader in the Mixer"})
	}
	return res.Code, notes, res.Map
}

// sampleNames are the samples s() picks from: Glicol's, then your banks.
func sampleNames() []string {
	names := synth.BuiltinSamples()
	for _, b := range synth.Banks() {
		names = append(names, b.Name)
	}
	return names
}
