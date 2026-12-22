package glicol

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A set from a score file (score.Doc): its lines as comments, and a chain
// for each part to give them a sound. The chain's own note is never the
// music: it says which note a drum is struck by, and that the chain is
// there.

// sound is how a part is played where nothing says better: nodes after
// its seq.
type sound struct{ synth, after string }

// soundOf is a sound for General MIDI's instrument program (from 0; -1:
// not said), in Glicol's own synths, and the sampled instrument that is
// one, if there is.
func soundOf(program int) (s sound, sfz string) {
	switch {
	case program == 4 || program == 5:
		return sound{"trisynth 0.005 0.8", "mul 0.25"}, "rhodes"
	case program >= 0 && program < 8:
		return sound{"trisynth 0.003 0.6", "mul 0.25"}, "piano"
	case program == 32:
		return sound{"trisynth 0.005 0.4", "mul 0.4"}, "bass"
	case program > 32 && program < 40:
		return sound{"sawsynth 0.005 0.3", "lpf 600.0 1.0 >> mul 0.9"}, ""
	case program >= 40 && program < 56, program >= 88 && program < 96:
		return sound{"sawsynth 0.15 0.9", "lpf 1800.0 1.0 >> mul 0.15"}, ""
	case program >= 56 && program < 80:
		return sound{"sawsynth 0.03 0.4", "lpf 2200.0 1.0 >> mul 0.18"}, ""
	case program >= 80 && program < 88:
		return sound{"squsynth 0.005 0.3", "lpf 3000.0 1.0 >> mul 0.15"}, ""
	}
	return sound{"trisynth 0.005 0.4", "mul 0.25"}, ""
}

// drumSound is a drum by its General MIDI note.
func drumSound(gm int) sound {
	switch gm {
	case 35, 36:
		return sound{"bd 0.2", "mul 0.6"}
	case 37, 38, 39, 40:
		return sound{"sn 0.12", "mul 0.4"}
	case 42, 44:
		return sound{"hh 0.03", "mul 0.5"}
	case 46:
		return sound{"hh 0.15", "mul 0.3"}
	case 49, 51, 52, 53, 55, 57, 59:
		return sound{"hh 0.4", "mul 0.2"}
	}
	return sound{"trisynth 0.001 0.08", "mul 0.25"}
}

// FromDoc is d as a set, called title. has reports whether a sampled
// instrument is there to play a part; where it is not, Glicol's own synth
// does.
func FromDoc(d score.Doc, title string, has func(sfz string) bool) string {
	var b strings.Builder
	if title != "" {
		fmt.Fprintf(&b, "// title %s\n", title)
	}
	fmt.Fprintf(&b, "// bpm %s\n// glicol: fixed\n", strconv.FormatFloat(d.BPM, 'f', -1, 64))
	if d.Num != 4 || d.Den != 4 {
		fmt.Fprintf(&b, "// time %d/%d\n", d.Num, d.Den)
	}
	var chains []string
	own := middles(d)
	for _, p := range d.Parts {
		var s sound
		sfz := ""
		note := own[p.Name]
		if p.Drum > 0 {
			s = drumSound(p.Drum)
			if !strings.HasPrefix(s.synth, "trisynth") {
				note = 60
			}
		} else {
			s, sfz = soundOf(p.Program)
		}
		if sfz != "" && has(sfz) {
			fmt.Fprintf(&b, "// %s plays sfz %s\n", p.Name, sfz)
		}
		chains = append(chains, fmt.Sprintf("%s: seq %d >> %s >> %s", p.Name, note, s.synth, s.after))
	}
	for _, l := range d.Lines {
		b.WriteString(CommentMark + " " + l + "\n")
	}
	b.WriteString("\n" + strings.Join(chains, "\n") + "\n")
	return b.String()
}

// middles is each part's middle note.
func middles(d score.Doc) map[string]int {
	out := map[string]int{}
	song, err := d.Song()
	for _, p := range d.Parts {
		out[p.Name] = 60
	}
	if err != nil {
		return out
	}
	for _, p := range song.Parts {
		var n []int
		for _, x := range p.Notes {
			n = append(n, x.Pitch)
		}
		if sort.Ints(n); len(n) > 0 {
			out[p.Name] = n[len(n)/2]
		}
	}
	return out
}
