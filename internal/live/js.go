package live

import (
	"context"
	"fmt"
	"regexp"
	"slices"

	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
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

// Scripted is code as its JavaScript writes it, for whoever asks which chains
// there are. lost is what was said last of the first script that wrote nothing where
// something was wrong: what chains it was to write is not known. (The last, for a script
// that fails says no more after it.) "" is that each was run, whatever else was said: one
// that found no sample by a name, say.
func Scripted(l runner.Runner, code string) (out, lost string) {
	out, said, back, _ := l.Expand(code, sampleNames())
	moved, ran := back.(lang.Moved)
	line := 0 // of the script that lost is of
	for _, n := range said {
		if !n.Warn || lost != "" && n.Line != line {
			continue
		}
		if !ran { // none was run
			return out, n.Text
		}
		if slices.ContainsFunc(moved.Pieces, func(p lang.MovedPiece) bool { return p.In0.Line == n.Line && p.Out0 == p.Out1 }) {
			line, lost = n.Line, fmt.Sprintf("line %d: %s", n.Line, n.Text)
		}
	}
	return out, lost
}

// script is one of a set's scripts, as glicol.org finds them.
var script = regexp.MustCompile(`(?s)##.*?#`)

// Unscripted is code without the text of its scripts, for whoever asks what a set names while it is not known
// what they write: a name in a script's own text may be a piece of one that it puts together.
func Unscripted(l runner.Runner, code string) string {
	if l == nil || !runner.HasPrograms(l, code) {
		return code
	}
	return script.ReplaceAllString(code, "")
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
	x := in.scripted(context.Background(), code)
	return x.code, x.notes, x.back, x.wants
}

// scripted is a set with its JavaScript run: asWritten is the set, code what that made of it, and the
// rest what came of it (withJS).
type scripted struct {
	asWritten, code string
	notes           []Note
	back            runner.Places
	wants           []runner.Want
}

// scripted runs a set's JavaScript, until ctx ends at the latest: what came of it is then of no use.
func (in language) scripted(ctx context.Context, code string) scripted {
	out, said, back, wants := runner.ExpandUntil(ctx, in.Runner, code, sampleNames())
	var notes []Note
	for _, n := range said {
		text := n.Text
		if n.Warn && n.Line > 0 {
			text = fmt.Sprintf("line %d: %s", n.Line, n.Text)
		}
		notes = append(notes, Note{Kind: "log", Warn: n.Warn, Text: text})
	}
	return scripted{code, out, notes, back, wants}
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
