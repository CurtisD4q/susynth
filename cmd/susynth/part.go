package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/hear"
	"github.com/CurtisD4q/susynth/internal/loudness"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/kit/plan"
)

// partCmd is a whole turn of making a song: what a part is goes into the
// plan, the part into the set at its level, and what it did there is said.
// Nothing is written unless all of it can be.
func partCmd(args []string) int {
	fl := flag.NewFlagSet("part", flag.ExitOnError)
	fl.Parse(args)
	if fl.NArg() < 2 || fl.NArg() > 3 {
		fmt.Fprintln(stderr, "usage: susynth part song.plan NAME [LINES.txt]    (- reads the lines from standard input)")
		return 2
	}
	piece := ""
	var err error
	if from := fl.Arg(2); from == "-" {
		var b []byte
		b, err = io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		piece = paths.SetText(string(b))
	} else if from != "" {
		var b []byte
		b, err = paths.ReadSet(paths.Expand(from))
		piece = string(b)
	}
	if err == nil {
		err = turn(fl.Arg(0), fl.Arg(1), piece)
	}
	if err != nil {
		fmt.Fprintln(stderr, "susynth part:", err)
		return 1
	}
	return 0
}

// byHand are lines about a chain that no plan writes: they stay with a
// part that is written again.
var byHand = regexp.MustCompile(`^\s*//\s*(?:(~?[a-z][a-z0-9_]*)\s+ducks\s|move\s+\S+\s+\S+\s+(~?[a-z][a-z0-9_]*)\s)`)

func turn(in, name, piece string) error {
	file := paths.Expand(in)
	text, err := paths.ReadSet(file)
	if err != nil {
		return err
	}
	merged, asked, err := plan.Merge(string(text), name, piece)
	if err != nil {
		return err
	}
	if strings.TrimSpace(piece) == "" {
		merged = string(text)
	}
	p, made, problems := readPlan(merged)
	problems = plan.ProblemsOf(problems, name)
	_, _, before := readPlan(string(text))
	problems = slices.DeleteFunc(problems, func(x plan.Problem) bool { // said the last time
		return x.Kind != "error" && piece != "" && slices.ContainsFunc(before, func(y plan.Problem) bool { return y.What == x.What })
	})
	sayProblems(in, problems)
	if plan.Failed(problems) {
		return errors.New("nothing is written: put that right and say it again")
	}
	out := strings.TrimSuffix(in, filepath.Ext(in)) + ending()
	path := paths.Expand(out)
	was := ""
	if _, err := os.Stat(path); err == nil {
		var ok bool
		if was, ok = readSet(path); !ok {
			return fmt.Errorf("%s was not read", out)
		}
	} else {
		loadSamples()
	}
	writer, err := setWriter()
	if err != nil {
		return err
	}
	code, parts, err := writer.AddPart(was, made, p, name, true)
	if err != nil {
		return err
	}
	code, without := withoutEffects(code)
	if without != "" {
		sayProblems(in, []plan.Problem{{Kind: "note", What: without}})
	}
	for _, l := range strings.Split(was, "\n") {
		if m := byHand.FindStringSubmatch(l); m != nil && parts[m[1]+m[2]] != nil && !strings.Contains(code, l+"\n") {
			if with := aboveChain(code, m[1]+m[2], []string{l}); len(mistakesOf(with)) == 0 {
				code = with
			} else {
				fmt.Fprintf(stdout, "taken out, as it no longer holds: %s\n", strings.TrimSpace(l))
			}
		}
	}
	if err := lacksOf(parts); err != nil {
		return err
	}
	if wrong := mistakesOf(code); len(wrong) > 0 {
		return fmt.Errorf("the set would have a mistake on its line %d: %s", wrong[0].Line, wrong[0].Text)
	}
	code, chains, h, err := adding(path, code, p, parts)
	if err != nil {
		return err
	}
	if was != "" && was != code {
		if err := safefile.Write(strings.TrimSuffix(path, ending())+".before"+ending(), []byte(was), 0o644); err != nil {
			return err
		}
	}
	if merged != string(text) {
		if err := safefile.Write(file, []byte(merged), 0o644); err != nil {
			return err
		}
	}
	if err := safefile.Write(path, []byte(code), 0o644); err != nil {
		return err
	}
	var at []string
	for _, c := range chains {
		at = append(at, fmt.Sprintf("%s %.1f dB", c.Chain, c.DB))
	}
	fmt.Fprintf(stdout, "wrote %s into the plan and the set (%s)\n", name, strings.Join(at, ", "))
	for _, l := range asked {
		fmt.Fprintf(stdout, "changed, and it was not a guess: %s\n", l)
	}
	said := remember(out, "", code, h)
	mine := map[string]bool{}
	for c := range parts {
		mine[c] = true
	}
	fmt.Fprint(stdout, hearText(newsOf(said, mine), true))
	set := songOf(code)
	var left []string
	for _, o := range p.Parts {
		if !slices.ContainsFunc(set.HeardParts(), func(c string) bool { return c == o.Name || strings.HasPrefix(c, o.Name+"_") }) {
			left = append(left, o.Name)
		}
	}
	if len(left) > 0 {
		fmt.Fprintln(stdout, "still to write:", strings.Join(left, " "))
	} else {
		fmt.Fprintln(stdout, "every part is written: hear it all once more, check it and render it")
	}
	return nil
}

// newsOf leaves out findings that were there before and are not about the
// parts in mine, and says how many.
func newsOf(h heardSet, mine map[string]bool) heardSet {
	if h.Since == nil {
		return h
	}
	fresh := map[string]bool{}
	for _, f := range h.Since.Added {
		fresh[f.Key()] = true
	}
	n := len(h.Findings)
	h.Findings = slices.DeleteFunc(slices.Clone(h.Findings), func(f hear.Finding) bool {
		return !fresh[f.Key()] && !slices.ContainsFunc(f.Parts, func(c string) bool { return mine[c] })
	})
	h.known = n - len(h.Findings)
	return h
}

// adding finds the level of the parts just written into a set, and what
// the set sounds like with them there. They are played by themselves, in
// the sections they are in, and added to what was heard of the rest: a
// part does not change how another sounds, but for one that ducks, so it is
// marked as near. A set whose sections are not apart is played twice.
func adding(path, code string, p *plan.Plan, parts map[string]*plan.Part) (string, []composedPart, heard, error) {
	fail := func(err error) (string, []composedPart, heard, error) { return "", nil, heard{}, err }
	set := songOf(code)
	n := len(set.Song.Sections)
	mine, rest := map[string]bool{}, map[string]bool{}
	for _, c := range set.HeardParts() {
		if parts[c] != nil {
			mine[c] = true
		} else {
			rest[c] = true
		}
	}
	codes := make([]string, 2*n) // the part's, then the rest's
	apart := apart(set)
	for i := 0; i < n && apart; i++ {
		silent := set.Song.Silenced(i, songOf(code).HeardParts())
		plays := func(who map[string]bool) bool {
			for c := range who {
				if !silent[c] {
					return true
				}
			}
			return false
		}
		if plays(mine) {
			codes[i], apart = onlyOf(set, i, mine)
		}
		if plays(rest) && apart {
			codes[n+i], apart = onlyOf(set, i, rest)
		}
	}
	if !apart {
		levels, err := planLevels(path, code, p, parts)
		if err != nil {
			return fail(err)
		}
		lines, chains, _ := faders(levels, parts)
		code = aboveChain(code, levels[0].name, lines)
		h, err := listen(path, code, false, true, nil)
		if err != nil {
			return fail(err)
		}
		return code, chains, h, nil
	}
	all, err := playAll(path, code, codes, true)
	if err != nil {
		return fail(err)
	}
	// where each stands where it is loudest, a section's own level left out
	var levels []stand
	for _, c := range set.HeardParts() {
		if !mine[c] {
			continue
		}
		at := math.Inf(-1)
		for i := range n {
			if v, ok := all[i].Levels[c]; ok {
				at = max(at, v-set.Song.Sections[i].Level)
			}
		}
		if math.IsInf(at, -1) {
			return fail(fmt.Errorf(inWords("part %s ({part} %s) makes no sound with what the plan gives it: look at its sound and its range"), parts[c].Name, c))
		}
		if db, ok := roleOf(parts[c].Job); ok {
			want := db + parts[c].Level
			levels = append(levels, stand{c, at, want, math.Pow(10, (want-at)/20)})
		}
	}
	if len(levels) == 0 {
		return fail(errors.New("the part's job has no level in a mix"))
	}
	lines, chains, by := faders(levels, parts)
	code = aboveChain(code, levels[0].name, lines)
	now := songOf(code)
	mark := around(path, code)
	sum := make([]heard, n)
	for i := range n {
		sum[i] = both(all[n+i], all[i], by)
		if len(sum[i].Song.Sections) == 0 { // nothing plays in it yet
			sum[i] = nobody(now, i)
			continue
		}
		if codes[i] != "" {
			sum[i].Near = true
			if f := sectionFile(mark, only(now, i)); !isThere(f) {
				keepHeard(f, sum[i])
			}
		}
	}
	return code, chains, together(now, code, sum), nil
}

func isThere(path string) bool { _, err := os.Stat(path); return err == nil }

// both is a section with parts added that were played by themselves, each
// louder by its ratio.
func both(rest, more heard, by map[string]float64) heard {
	if len(more.Song.Sections) == 0 {
		return rest
	}
	whole := 1.0 // for what they share: the loudest one's
	loud := math.Inf(-1)
	for c, g := range by {
		if v, ok := more.Levels[c]; ok && v+20*math.Log10(g) > loud {
			loud, whole = v+20*math.Log10(g), g
		}
	}
	out := more
	out.Song.Parts = nil
	out.Levels, out.Struck = map[string]float64{}, map[string]bool{}
	was := map[string]int{}
	for _, p := range rest.Song.Parts {
		p.Bands = slices.Clone(p.Bands)
		was[p.Name] = len(out.Song.Parts)
		out.Song.Parts = append(out.Song.Parts, p)
	}
	for c, v := range rest.Levels {
		out.Levels[c] = v
	}
	for _, m := range []map[string]bool{rest.Struck, more.Struck} {
		for c := range m {
			out.Struck[c] = true
		}
	}
	for _, p := range more.Song.Parts {
		g, own := by[p.Name]
		if !own {
			g = whole
		}
		bands := slices.Clone(p.Bands)
		for i := range bands {
			for k := range bands[i] {
				bands[i][k] *= g * g
			}
		}
		if at, there := was[p.Name]; there { // a bus they share: its sounds add up
			old := out.Song.Parts[at].Bands
			for i := range old {
				if i < len(bands) {
					for k := range old[i] {
						old[i][k] += bands[i][k]
					}
				}
			}
			continue
		}
		p.Bands = bands
		out.Song.Parts = append(out.Song.Parts, p)
		if v, ok := more.Levels[p.Name]; ok {
			out.Levels[p.Name] = v + 20*math.Log10(g)
		}
	}
	e := math.Pow(10, more.LUFS/10) * whole * whole
	if len(rest.Song.Sections) > 0 {
		e += math.Pow(10, rest.LUFS/10)
	}
	out.LUFS = max(loudness.Silence, 10*math.Log10(e))
	return out
}
