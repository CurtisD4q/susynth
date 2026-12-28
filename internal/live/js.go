package live

import (
	"fmt"

	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// WithJS runs the JavaScript that code written for glicol.org carries
// between ## and # as glicol.org runs it (Runner.Expand), and gives the
// code with each one's value in its place, what it said, and where the
// places in the code it gives were written (nil when there was no
// JavaScript). setBPM becomes a // bpm line at the end, which is the tempo
// the program reads.
func WithJS(l runner.Runner, code string) (string, []Note, runner.Places) {
	code, notes, back, _ := language{Runner: l}.withJS(code)
	return code, notes, back
}

// withJS is WithJS, and the samples the JavaScript asked for from the web.
func (in language) withJS(code string) (string, []Note, runner.Places, []runner.Want) {
	out, said, back, wants := in.Expand(code, sampleNames())
	var notes []Note
	for _, n := range said {
		text := n.Text
		if n.Warn && n.Line > 0 {
			text = fmt.Sprintf("line %d: %s", n.Line, n.Text)
		}
		notes = append(notes, Note{Kind: "log", Warn: n.Warn, Text: text})
	}
	return out, notes, back, wants
}

// lineBack is the line a line of the running code was written on: back
// says, when the code's JavaScript moved its lines.
func lineBack(back runner.Places, line int) int {
	if back == nil {
		return line
	}
	return back.Line(line)
}

// sampleNames are the samples s() picks from: the modules', then your banks.
func sampleNames() []string {
	names := ownSamples()
	for _, b := range synth.Banks() {
		names = append(names, b.Name)
	}
	return names
}
