package live

import (
	"fmt"
	"slices"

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

// Written is code as its JavaScript writes it, where that writes parts or
// sections the code as it stands does not have: for whoever looks at a set's
// parts and its song without playing it as it is. For any other set it is the
// code as it was given, and back is nil. The samples it asks for from the web are
// fetched first, as for a run. notes with an "err" or an "ask" say why not.
func Written(l runner.Runner, code string) (played string, notes []Note, back runner.Places) {
	in := language{Runner: l}
	out, notes, back, wants := in.withJS(code)
	was, now := in.songOf(code), in.songOf(out)
	if back == nil || slices.Equal(was.HeardParts(), now.HeardParts()) && len(was.Song.Sections) == len(now.Song.Sections) {
		return code, nil, nil
	}
	need, first, stop := wanted(wants)
	if notes = append(notes, first...); stop {
		return code, notes, nil
	}
	if len(need) > 0 {
		ns, ok := fetchAll(need)
		if notes = append(notes, ns...); !ok {
			return code, notes, nil
		}
		out, _, back, _ = in.withJS(code)
	}
	return out, notes, back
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
