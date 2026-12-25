package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/plugin"
)

// checkPlugins tries each plug-in on a short phrase, as it comes, and says
// what it did: an effect against the same phrase with no effect, an
// instrument against silence. A plug-in that works here works in a set;
// one that changes nothing needs its controls set; one that is silent or
// broken is best left out.
func checkPlugins(names []string) int {
	s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true, Log: func(string, bool) {}})
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	found, _ := s.Scan()
	s.Close()
	seen := map[string]bool{}
	var list []plugin.Info
	for _, f := range found { // one of each name: a set names a plug-in, not its format
		if seen[f.Name] {
			continue
		}
		if len(names) > 0 && !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, f.Name) }) {
			continue
		}
		seen[f.Name] = true
		list = append(list, f)
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "no plug-ins to check (susynth plugins lists the ones found)")
		return 1
	}
	dir, err := os.MkdirTemp("", "susynth-plugcheck-")
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	const phrase = "a: seq 48 55 60 63 67 _ _ _ >> sawsynth 0.01 0.15 >> mul 0.3\n"
	try := func(line string) (level, peak float64, rep string, notLoaded, broken, silent bool) {
		set := filepath.Join(dir, "probe"+chosen.Ending)
		code := "// bpm 120\n" + line + phrase
		if os.WriteFile(set, []byte(code), 0o644) != nil {
			return math.NaN(), math.NaN(), "", true, false, false
		}
		e := engine.New()
		e.KeepLevels()
		const secs = 4
		_, plugs, errs, err := renderTo(e, set, code, filepath.Join(dir, "probe.wav"), secs, nil)
		if err != nil || errs > 0 {
			return math.NaN(), math.NaN(), "", true, false, false
		}
		level, peak = math.NaN(), math.NaN()
		if _, rows := levelTable(e, secs*engine.SampleRate); len(rows) > 0 {
			level, peak = rows[0].db[0], rows[0].peak
		}
		for _, p := range plugs {
			notLoaded, broken, silent, rep = p.NotLoaded, p.Broken, p.Silent, p.Text
		}
		return
	}
	// ends are set lines for each of an effect's controls at the bottom of
	// its range, and at the top (its bypass left alone): for one that
	// changed nothing as it came, whether its controls change anything
	ends := func(name string) (bottom, top string) {
		hs, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true, Log: func(string, bool) {}})
		if err != nil {
			return "", ""
		}
		defer hs.Close()
		hs.WantFX(name)
		if hs.Status(name) != plugin.Ready {
			return "", ""
		}
		var lo, hi strings.Builder
		for _, p := range hs.Params(name) {
			if p.Flags&plugin.FlagBypass != 0 || p.Max <= p.Min || strings.ContainsAny(p.Name, "\"") {
				continue
			}
			fmt.Fprintf(&lo, "// set %q %q %g\n", name, p.Name, p.Min)
			fmt.Fprintf(&hi, "// set %q %q %g\n", name, p.Name, p.Max)
		}
		return lo.String(), hi.String()
	}
	dry, dryPeak, _, _, _, _ := try("")
	fmt.Fprintf(stdout, "%d plug-ins, each on a 4 second phrase as it comes (an effect against the phrase with no effect: %.0f dB, peak %.0f)\n", len(list), dry, dryPeak)
	counts := map[string]int{}
	verdicts := loadVerdicts() // what an earlier check found is kept, and this one's added
	for _, f := range list {
		verb := "plays"
		if f.Kind == plugin.Effect {
			verb = "through"
		}
		level, peak, rep, notLoaded, broken, silent := try("// a " + verb + " " + f.Name + "\n")
		var verdict, more string
		switch {
		case notLoaded:
			verdict = "does not load"
			if _, why, ok := strings.Cut(rep, "did not load: "); ok {
				more = strings.SplitN(why, ";", 2)[0]
			}
		case broken:
			verdict, more = "BROKEN", inWords("it makes samples that are not sound; they are made silent, and so is its {part}")
		case silent || math.IsNaN(level):
			verdict = "silent"
			if f.Kind == plugin.Effect {
				more = "nothing comes out of it as it is set (it may want a second input, or a control set)"
			} else {
				more = "it plays no sound as it is set (it may want a sample or a preset)"
			}
		case f.Kind == plugin.Effect && math.Abs(level-dry) < 0.5 && math.Abs(peak-dryPeak) < 0.5:
			verdict, more = "no change", "as it comes it leaves the sound as it was: set its controls (susynth plugins \""+f.Name+"\")"
			if lo, hi := ends(f.Name); hi != "" {
				same := func(sets string) bool {
					l, pk, _, _, _, _ := try("// a " + verb + " " + f.Name + "\n" + sets)
					return math.Abs(l-dry) < 0.5 && math.Abs(pk-dryPeak) < 0.5
				}
				if same(lo) && same(hi) {
					verdict, more = "does nothing", "the sound goes through unchanged with every control at the bottom and at the top: a meter or display, or a plug-in that does not work at 48 kHz; use another"
				}
			}
		default:
			verdict = "works"
			ref := dry
			if d := level - ref; math.Abs(d) >= 6 {
				more = fmt.Sprintf(inWords("%+.0f dB against the plain phrase: turn its {part}'s level %s"), d, map[bool]string{true: "down", false: "up"}[d > 0])
			}
		}
		counts[verdict]++
		kind := "instrument"
		if f.Kind == plugin.Effect {
			kind = "effect"
		}
		lv := "    ·"
		if !math.IsNaN(level) {
			lv = fmt.Sprintf("%5.0f", level)
		}
		fmt.Fprintf(stdout, "  %-12s %-34s %-10s %s dB  %s\n", verdict, f.Name, kind, lv, more)
		verdicts[strings.ToLower(f.Name)] = plugVerdict{Name: f.Name, Verdict: verdict, Kind: kind, More: more}
	}
	if err := saveVerdicts(verdicts); err != nil {
		fmt.Fprintln(stderr, "susynth: what was found was not kept:", err)
	}
	fmt.Fprintf(stdout, "%d work, %d change nothing until a control is set, %d do nothing, %d silent, %d broken, %d do not load\n",
		counts["works"], counts["no change"], counts["does nothing"], counts["silent"], counts["BROKEN"], counts["does not load"])
	return 0
}
