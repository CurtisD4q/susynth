package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/kit/plan"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// composed is what compose -json prints.
type composed struct {
	Plan     string         `json:"plan"`
	Set      string         `json:"set,omitempty"`  // the file written
	Kept     string         `json:"kept,omitempty"` // where the set that was there is now
	Bars     int            `json:"bars"`
	Seconds  float64        `json:"seconds"`
	Chains   []composedPart `json:"chains,omitempty"`
	Problems []plan.Problem `json:"problems"`
	Error    string         `json:"error,omitempty"`
}

type composedPart struct {
	Chain string  `json:"chain"`
	Part  string  `json:"part"`
	Level float64 `json:"level"` // its fader
	DB    float64 `json:"db"`    // where that puts it, where it plays loudest
}

// composeCmd makes the set a plan says. The same plan makes the same set.
func composeCmd(args []string) int {
	fl := flag.NewFlagSet("compose", flag.ExitOnError)
	out := fl.String("o", "", "the set to write (default: the plan's name, .glicol)")
	over := fl.Bool("over", false, "write it though one is there, which is kept beside it as NAME.1.glicol")
	asJSON := fl.Bool("json", false, "say what was made as JSON, for a program to read")
	part := fl.String("part", "", "write this part alone into the set, and leave every other line of it as it is (-over: though the part is there)")
	fl.Parse(args)
	if fl.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: susynth compose [-part NAME] [-o OUT.glicol] [-over] [-json] song.plan")
		return 2
	}
	in := fl.Arg(0)
	rep := composed{Plan: in, Problems: []plan.Problem{}}
	fail := func(err error) int {
		if *asJSON {
			rep.Error = err.Error()
			return printJSON(rep, 1)
		}
		fmt.Fprintln(stderr, "susynth compose:", err)
		return 1
	}
	if *out == "" {
		*out = strings.TrimSuffix(in, filepath.Ext(in)) + ending()
	}
	if filepath.Ext(*out) != ending() {
		return fail(fmt.Errorf(inWords("%s: a set's name ends in {.ext}"), *out))
	}
	path := paths.Expand(*out)
	_, err := os.Stat(path)
	there := err == nil
	if there && !*over && *part == "" {
		return fail(fmt.Errorf("%s is there already, and is not written over: name another with -o, or say -over and it is kept beside the new one", *out))
	}
	text, err := paths.ReadSet(paths.Expand(in))
	if err != nil {
		return fail(err)
	}
	p, made, problems := readPlan(string(text))
	if *part != "" {
		problems = plan.ProblemsOf(problems, *part) // the rest may be unfinished
	}
	rep.Problems, rep.Bars, rep.Seconds = append(rep.Problems, problems...), p.Bars(), p.Seconds()
	if !*asJSON {
		sayProblems(in, problems)
	}
	if plan.Failed(problems) {
		return fail(errors.New("the plan cannot be made as it is"))
	}
	var code string
	var parts map[string]*plan.Part
	writer, err := setWriter()
	if err != nil {
		return fail(err)
	}
	if *part == "" {
		code, parts, err = writer.FromPlan(made, p)
	} else {
		was := ""
		if there {
			var ok bool
			if was, ok = readSet(path); !ok {
				return fail(fmt.Errorf("%s was not read", *out))
			}
		}
		if code, parts, err = writer.AddPart(was, made, p, *part, *over); err != nil && !*over && strings.Contains(err.Error(), "already") {
			err = fmt.Errorf("%w (-over)", err)
		}
	}
	if err != nil {
		return fail(err)
	}
	if err := lacksOf(parts); err != nil {
		return fail(err)
	}
	code, without := withoutEffects(code)
	if without != "" {
		if *part == "" {
			// balance -w is not enough: a part whose name says no job stays as it is
			without += ". Its levels are set without them: with the module added, make the set again with susynth compose -over"
		}
		rep.Problems = append(rep.Problems, plan.Problem{Kind: "note", What: without})
		if !*asJSON {
			sayProblems(in, rep.Problems[len(rep.Problems)-1:])
		}
	}
	if wrong := mistakesOf(code); len(wrong) > 0 {
		m := wrong[0]
		if *part != "" { // it may have been there
			return fail(fmt.Errorf("the set would have a mistake on its line %d: %s", m.Line, m.Text))
		}
		return fail(fmt.Errorf("line %d of the set is wrong, which is a fault here and not the plan's: %s", m.Line, m.Text))
	}
	levels, err := planLevels(path, code, p, parts)
	if err != nil {
		return fail(err)
	}
	lines, chains, _ := faders(levels, parts)
	rep.Chains = chains
	if *part == "" {
		code = withLevels(code, lines)
	} else {
		code = aboveChain(code, levels[0].name, lines)
	}
	if there && (*part == "" || *over) {
		if rep.Kept, err = keepBeside(path); err != nil {
			return fail(err)
		}
	}
	if err := safefile.Write(path, []byte(code), 0o644); err != nil {
		return fail(err)
	}
	rep.Set = *out
	if *asJSON {
		return printJSON(rep, 0)
	}
	if rep.Kept != "" {
		fmt.Fprintln(stdout, "the set that was there is", rep.Kept)
	}
	sec := int(p.Seconds() + 0.5)
	if *part != "" {
		fmt.Fprintf(stdout, "wrote %s into %s\n", *part, *out)
	} else {
		fmt.Fprintf(stdout, "wrote %s: %d bars, %d:%02d\n", *out, p.Bars(), sec/60, sec%60)
	}
	for _, c := range rep.Chains {
		fmt.Fprintf(stdout, "  %-14s %5.1f dB\n", c.Chain, c.DB)
	}
	fmt.Fprintf(stdout, "listen: susynth hear %s\n", *out)
	return 0
}

// faders are the lines that put chains where they should stand, where that
// is, and how much louder each is made, as a ratio.
func faders(levels []stand, parts map[string]*plan.Part) (lines []string, chains []composedPart, by map[string]float64) {
	by = map[string]float64{}
	var gains []string
	for _, l := range levels {
		db, more := l.at+20*math.Log10(l.level), 0.0
		if gain := 20 * math.Log10(l.level); gain > 0 { // its fader left at 1, for hands
			more = math.Round(min(gain, songmodel.GainLimit)*10) / 10
			gains = append(gains, fmt.Sprintf(inWords("{//} %s gain +%g dB"), l.name, more))
			db, l.level = l.at+more, 1
		}
		lv := math.Round(l.level*1000) / 1000
		by[l.name] = lv * math.Pow(10, more/20)
		lines = append(lines, fmt.Sprintf(inWords("{//} %s level %s"), l.name, strconv.FormatFloat(lv, 'f', -1, 64)))
		chains = append(chains, composedPart{l.name, parts[l.name].Name, lv, math.Round(db*10) / 10})
	}
	return append(lines, gains...), chains, by
}

// aboveChain puts lines under the rest of what is said of a chain, just
// over its code.
func aboveChain(code, name string, lines []string) string {
	at := strings.LastIndex(code, "\n"+name+": ")
	return code[:at+1] + strings.Join(lines, "\n") + code[at:]
}

var sectionLevel = regexp.MustCompile(`(?m)^// [a-z][a-z0-9_]* level [+-][0-9.]+ dB\n`)

// planLevels finds each chain's fader: where its job sits in a mix, and the
// plan's own word on it. The sections' levels are left out as it listens,
// or a part of a quiet section alone would be brought up to undo them.
func planLevels(path, code string, p *plan.Plan, parts map[string]*plan.Part) ([]stand, error) {
	secs := min(math.Ceil(p.Seconds()), 3600)
	out, _, err := standing(path, sectionLevel.ReplaceAllString(code, ""), secs, func(chain string) (float64, bool) {
		o := parts[chain]
		if o == nil {
			return 0, false
		}
		db, ok := roleOf(o.Job)
		return db + o.Level, ok
	})
	if err != nil {
		return nil, err
	}
	for chain, o := range parts {
		if !slices.ContainsFunc(out, func(s stand) bool { return s.name == chain }) {
			return nil, fmt.Errorf(inWords("part %s ({part} %s) makes no sound with what the plan gives it: look at its sound and its range"), o.Name, chain)
		}
	}
	return out, nil
}

// keepBeside moves the file at path to the first free NAME.N, its ending kept.
func keepBeside(path string) (string, error) {
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for n := 1; n < 10000; n++ {
		to := fmt.Sprintf("%s.%d%s", stem, n, ext)
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return filepath.Base(to), os.Rename(path, to)
		}
	}
	return "", errors.New("there are 9999 of that name kept already")
}
