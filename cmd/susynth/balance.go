package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
)

// balance sets each chain's level for the job its name says it has: it
// renders the set with nothing mastered, reads how loud each track was
// where it played (as render -levels does), and says the // NAME level
// line that brings it to its job's level. -w writes the lines into the set.

// roleLevels are the levels parts sit at in a mix, in dB (rms where the
// part plays, before the master), by the name a chain is given. They are
// where the songs made with susynth came to rest.
var roleLevels = map[string]float64{
	"kick": -17, "bd": -17, "snare": -24, "sd": -24, "clap": -25, "ghost": -34, "hat": -31, "hh": -31, "ch": -31,
	"open": -34, "openhat": -34, "oh": -34, "ride": -33, "shaker": -35, "perc": -33, "rim": -30, "cow": -32, "cowbell": -32, "tom": -28,
	"crash": -32, "drums": -21, "kit": -21, "fill": -26,
	"bass": -18, "sub": -22, "acid": -21, "low": -24,
	"pluck": -24, "keys": -25, "piano": -24, "ep": -25, "rhodes": -25, "tune": -24, "lead": -23, "solo": -24,
	"melody": -23, "arp": -26, "chop": -25, "stab": -28, "bell": -32, "organ": -28, "guitar": -24,
	"counter": -27, "strings": -27, "cello": -26, "chords": -25, "chord": -25, "voice": -25, "vox": -25,
	"pad": -28, "drone": -30, "wash": -40, "air": -40, "wind": -38, "vinyl": -42, "hiss": -44, "rain": -40,
	"riser": -38, "noise": -40, "fx": -34,
}

var voiceName = regexp.MustCompile(`^(.*?)_?\d+$`)

// roleOf is the level for a chain's name: the name itself, or the name
// without the number it ends in (keys2, pad_3: one voice of several, which
// sits 6 dB under the part), or the job its name begins or ends with
// (bass_verse, deep_bass).
func roleOf(name string) (float64, bool) {
	if l, ok := roleLevels[name]; ok {
		return l, true
	}
	if m := voiceName.FindStringSubmatch(name); m != nil {
		if l, ok := roleOf(m[1]); ok {
			return l - 6, true
		}
	}
	for _, part := range strings.Split(name, "_") {
		if l, ok := roleLevels[part]; ok {
			return l, true
		}
	}
	return 0, false
}

func balance(args []string) int {
	fs := flag.NewFlagSet("balance", flag.ExitOnError)
	write := fs.Bool("w", false, "write the level lines into the set")
	secs := fs.Float64("seconds", 0, "seconds to listen to (default: a song once through; 16 for a set with no sections)")
	fs.Parse(args)
	if fs.NArg() != 1 || *secs < 0 || *secs > 3600 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	// its JavaScript may write its chains, and its sections
	played, notes, _ := live.Written(playing, code)
	if printNotes(in, notes) > 0 {
		return 1
	}
	if *secs == 0 {
		set := songOf(played)
		bpm, ok := tempoOf(played)
		if !ok {
			bpm = 120
		}
		if *secs = math.Ceil(set.Song.Seconds(bpm)); *secs <= 0 {
			*secs = 16
		}
		*secs = min(*secs, 3600)
	}
	out, none, err := standing(in, played, *secs, roleOf)
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	if len(out) == 0 {
		fmt.Fprintln(stdout, inWords("no {part} has a name that says its job (kick, bass, keys, pad, lead...), so there is nothing to set; susynth guide lists the names"))
		return 0
	}
	down := keepUnder(out)
	fmt.Fprintf(stdout, "%-12s %8s %8s   %s\n", inWords("{part}"), "is at", "job at", "line")
	var lines []string
	for _, r := range out {
		line := fmt.Sprintf(inWords("{//} %s level %s"), r.name, strconv.FormatFloat(math.Round(r.level*1000)/1000, 'f', -1, 64))
		lines = append(lines, line)
		fmt.Fprintf(stdout, "%-12s %5.0f dB %5.0f dB   %s\n", r.name, r.at, r.target, line)
	}
	if down > 0 {
		fmt.Fprintf(stdout, inWords("every {part} is %.1f dB under its job's level: a fader goes no higher than 1.5, and this keeps them in balance (a {//} master line brings the song back up)\n"), down)
	}
	if len(none) > 0 {
		slices.Sort(none)
		fmt.Fprintf(stdout, "left as they are, their names say no job: %s\n", strings.Join(none, ", "))
	}
	if !*write {
		fmt.Fprintln(stdout, "-w writes these lines into the set")
		return 0
	}
	if err := safefile.Write(in, []byte(withLevels(code, lines)), 0o644); err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %d level lines into %s\n", len(lines), in)
	return 0
}

// stand is where a chain is, and where its fader has to be to be where
// its job is.
type stand struct {
	name       string
	at, target float64 // dB
	level      float64
}

// keepUnder brings every fader down until none is past what a fader has,
// which keeps them in balance, and says by how many dB.
func keepUnder(out []stand) float64 {
	most := 0.0
	for _, r := range out {
		most = max(most, r.level)
	}
	if most <= 1.5 {
		return 0
	}
	for i := range out {
		out[i].level *= 1.5 / most
	}
	return 20 * math.Log10(most/1.5)
}

// standing plays the set of code and finds the level of each of its chains
// that has a target; none are those that have not.
func standing(in, code string, secs float64, target func(chain string) (float64, bool)) (out []stand, none []string, err error) {
	set := songOf(code)
	tmp, err := os.CreateTemp("", "susynth-balance-*.wav")
	if err != nil {
		return nil, nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	e := engine.New()
	e.KeepLevels()
	_, plugs, errs, err := renderTo(e, in, code, tmp.Name(), secs, nil)
	if err != nil {
		return nil, nil, err
	}
	if errs > 0 {
		return nil, nil, fmt.Errorf("it does not play, so it cannot be balanced")
	}
	for _, p := range plugs {
		if p.Warn {
			fmt.Fprintln(stderr, "warning: plug-in "+p.Text)
		}
	}
	_, rows := levelTable(e, int64(secs*engine.SampleRate))
	now := map[string]float64{} // where each fader stands
	for _, m := range set.Moves {
		if m.Kind == "level" && m.Beat == 0 {
			now[m.Name] = m.Value
		}
	}
	buses := map[string]bool{}
	for _, b := range set.Buses {
		buses[b.Name] = true
	}
	for _, r := range rows {
		if buses[r.track] {
			continue
		}
		at := math.NaN()
		for _, v := range r.db {
			if !math.IsNaN(v) && (math.IsNaN(at) || v > at) {
				at = v
			}
		}
		if math.IsNaN(at) {
			continue // it never played
		}
		want, ok := target(r.track)
		if !ok {
			none = append(none, r.track)
			continue
		}
		cur, ok := now[r.track]
		if !ok {
			cur = 1
		}
		if cur <= 0 {
			continue // turned right down: left so
		}
		lv := cur * math.Pow(10, (want-at)/20)
		out = append(out, stand{r.track, at, want, lv})
	}
	return out, none, nil
}

var (
	levelOf     = regexp.MustCompile(`^\s*//\s*(~?[a-z][a-z0-9_]*)\s+level\s+[0-9.]+\s*$`)
	moveLevelOf = regexp.MustCompile(`^\s*//\s*move\s+0\s+level\s+(~?[a-z][a-z0-9_]*)\s+[0-9.]+\s*$`)
	firstChain  = regexp.MustCompile(`^\s*~?[a-z][a-z0-9_]*\s*:`)
)

// withLevels is code with lines as its level lines: the ones it had for
// the same chains (// NAME level, or // move 0 level NAME, which a later
// line would undo) are taken out, and the new ones stand together above
// its first chain.
func withLevels(code string, lines []string) string {
	named := map[string]bool{}
	for _, l := range lines {
		if m := levelOf.FindStringSubmatch(l); m != nil {
			named[m[1]] = true
		}
	}
	var out []string
	put := false
	for _, l := range strings.Split(code, "\n") {
		if m := levelOf.FindStringSubmatch(l); m != nil && named[m[1]] {
			continue
		}
		if m := moveLevelOf.FindStringSubmatch(l); m != nil && named[m[1]] {
			continue
		}
		if !put && firstChain.MatchString(l) {
			out = append(out, lines...)
			put = true
		}
		out = append(out, l)
	}
	if !put {
		out = append(out, lines...)
	}
	return strings.Join(out, "\n")
}
