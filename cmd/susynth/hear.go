package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/hear"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// heardSet is what hear -json prints.
type heardSet struct {
	Set     string      `json:"set"`
	Seconds float64     `json:"seconds"`
	LUFS    *float64    `json:"lufs"`           // nil: silence
	Near    bool        `json:"near,omitempty"` // put together from what was heard before: good to a dB or so
	Since   *hear.Since `json:"since,omitempty"`
	hear.Report
	known int // findings left out, as they were there before
}

// hearCmd listens to a set, and says what is in it in facts.
func hearCmd(args []string) int {
	fl := flag.NewFlagSet("hear", flag.ExitOnError)
	asJSON := fl.Bool("json", false, "say it as JSON, for a program to read")
	all := fl.Bool("all", false, "say everything found, not only the first ten")
	whole := fl.Bool("whole", false, "play it from start to end, though each section could be heard by itself and those that have not changed remembered")
	only := fl.String("section", "", "listen to this section alone, which is quicker")
	fl.Parse(args)
	if fl.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: susynth hear [-json] [-all] [-whole] [-section NAME] set.glicol")
		return 2
	}
	in := fl.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	// its JavaScript may write its chains, and its sections
	code, notes, back := live.Written(playing, code)
	if printNotes(in, notes) > 0 {
		return 1
	}
	if *only != "" {
		alone, err := oneSection(code, *only)
		if err != nil {
			fmt.Fprintln(stderr, "susynth hear:", err)
			return 1
		}
		code = alone
	}
	var at lineAt
	if back != nil {
		at = back.Line
	}
	out, err := hearing(in, code, *only, *whole, at)
	if err != nil {
		fmt.Fprintln(stderr, "susynth hear:", err)
		return 1
	}
	if back != nil {
		for i := range out.Findings {
			if l := out.Findings[i].Line; l > 0 {
				out.Findings[i].Line = back.Line(l)
			}
		}
	}
	if *asJSON {
		return printJSON(out, 0)
	}
	fmt.Fprint(stdout, hearText(out, *all))
	return 0
}

// oneSection is code as a song of one of its sections: the lines of the
// others are left empty, so every line keeps its number.
func oneSection(code, name string) (string, error) {
	set := songOf(code)
	if set.Song.Index(name) < 0 {
		var all []string
		for _, s := range set.Song.Sections {
			all = append(all, s.Name)
		}
		if len(all) == 0 {
			return "", fmt.Errorf("the set has no sections")
		}
		return "", fmt.Errorf("there is no section %s: there are %s", name, strings.Join(all, ", "))
	}
	lines := slices.Clone(set.Lines)
	for _, s := range set.Song.Sections {
		if s.Name != name {
			lines[s.Line-1] = ""
			for _, l := range []int{s.TempoLine, s.KeyLine, s.LevelLine} {
				if l > 0 {
					lines[l-1] = ""
				}
			}
		}
	}
	return strings.Join(lines, "\n"), nil
}

// memoryOf is where the last hearing of a set is kept.
func memoryOf(set, section string) string {
	p, err := filepath.Abs(paths.Expand(set))
	if err != nil {
		p = set
	}
	return filepath.Join(paths.CacheDir(), "hear", fmt.Sprintf("%x.json", sha256.Sum256([]byte(p+"\n"+section)))[:24]+".json")
}

// playThrough plays the set of code from start to end and measures it.
func playThrough(w io.Writer, in, code string) (out heard, err error) {
	set := songOf(code)
	bpm, ok := tempoOf(code)
	if !ok {
		bpm = live.DefaultBPM
	}
	secs := math.Ceil(set.Song.Seconds(bpm)*10) / 10
	bar := set.Bar()
	if secs <= 0 { // no sections: eight bars of it
		secs = 8 * bar * 60 / bpm
	}
	secs = min(secs, 3600)
	e := engine.New()
	e.KeepBands()
	var notes []engine.ChainNote
	var at []int64
	rep, plugs, errs, err := renderSaying(w, e, in, code, "", secs, nil, live.Before(secs, func(from int64, ns []engine.ChainNote) {
		for _, n := range ns {
			notes, at = append(notes, n), append(at, from+int64(n.Frame))
		}
	}))
	if err != nil {
		return out, err
	}
	if errs > 0 {
		return out, fmt.Errorf("the set does not play yet: put right what is said above")
	}
	for _, p := range plugs {
		if p.Warn {
			fmt.Fprintln(w, "warning: plug-in "+p.Text)
		}
	}
	s := hear.Song{BPM: bpm, Bar: bar, Bin: float64(engine.LevelBin) / engine.SampleRate}
	beat, sec := 0.0, 0.0
	for _, x := range set.Song.Sections {
		tempo := x.Tempo
		if tempo == 0 {
			tempo = bpm
		}
		long := float64(x.Bars) * bar
		h := hear.Section{Name: x.Name, From: beat, To: beat + long, Start: sec, End: sec + long*60/tempo}
		h.Chords = chordsIn(set, x.Name, beat, beat+long, bar)
		s.Sections = append(s.Sections, h)
		beat, sec = h.To, h.End
	}
	if len(s.Sections) == 0 {
		h := hear.Section{Name: "whole", To: secs * bpm / 60, End: secs}
		h.Chords = chordsIn(set, "", 0, h.To, bar)
		s.Sections = append(s.Sections, h)
	}
	// where a sample is, in beats: by the section it is in
	beatAt := func(sample int64) (float64, int) {
		t := float64(sample+engine.OnTheLine) / engine.SampleRate
		for i, x := range s.Sections {
			if t < x.End || i == len(s.Sections)-1 {
				return x.From + (t-x.Start)/(x.End-x.Start)*(x.To-x.From), i
			}
		}
		return 0, 0
	}
	bands := e.LevelBands()
	out.Struck = map[string]bool{}
	for _, name := range set.HeardParts() {
		p := hear.Part{Name: name, Bands: bands[name], Line: lineOfChain(set, name), Lines: map[string]int{}}
		for _, d := range set.Ducks {
			if d.Part == name {
				p.Ducks = append(p.Ducks, d.Key)
			}
		}
		pitch, moves, struck := 0, false, false
		type sung struct {
			i     int
			voice string
		}
		var last []sung
		for i, n := range notes {
			if n.Chain != name {
				continue
			}
			b, k := beatAt(at[i])
			if len(set.Song.Sections) > 0 && set.Song.Silenced(k, songOf(code).HeardParts())[name] {
				continue
			}
			tempo := (s.Sections[k].To - s.Sections[k].From) / (s.Sections[k].End - s.Sections[k].Start) // beats a second
			long := n.Gate
			if long == 0 { // it dies away: the last of it is not what is heard
				long = 0.6 * n.Length
			}
			if long == 0 {
				long = 0.2
			}
			x := hear.Note{At: b, Len: long * tempo, Pitch: int(math.Round(n.Note))}
			for _, l := range last { // one voice sings one note at a time
				if l.voice == n.Voice {
					if o := &p.Notes[l.i]; x.At > o.At+1e-3 && o.At+o.Len > x.At {
						o.Len = x.At - o.At
					}
				}
			}
			last = slices.DeleteFunc(last, func(l sung) bool { return l.voice == n.Voice && p.Notes[l.i].At < x.At-1e-3 })
			last = append(last, sung{len(p.Notes), n.Voice})
			p.Notes = append(p.Notes, x)
			moves = moves || pitch != 0 && pitch != x.Pitch
			pitch = x.Pitch
			struck = struck || strings.HasPrefix(n.Voice, "sp:") || n.Voice == "bd" || n.Voice == "sn" || n.Voice == "hh"
		}
		p.Drum = struck && !moves || drumName(name)
		if struck {
			out.Struck[name] = true
		}
		for _, x := range set.Song.Sections {
			if l := lineOfNotes(set, name, x.Name); l > 0 {
				p.Lines[x.Name] = l
			}
		}
		s.Parts = append(s.Parts, p)
	}
	for _, b := range set.Buses {
		s.Parts = append(s.Parts, hear.Part{Name: b.Name, Bus: true, Bands: bands[b.Name]})
	}
	out.Song, out.Seconds, out.LUFS, out.Levels = s, secs, rep.LUFS, map[string]float64{}
	_, rows := levelTable(e, int64(secs*engine.SampleRate))
	for _, r := range rows {
		for _, v := range r.db {
			if was, ok := out.Levels[r.track]; !math.IsNaN(v) && (!ok || v > was) {
				out.Levels[r.track] = v
			}
		}
	}
	return out, nil
}

func drumName(name string) bool {
	r, _ := score.ReadLine(score.Line{Text: "drummer rock"})
	role, _ := r.Drum(name)
	return role != ""
}

// chordsIn are the chords a set names for a section, round and round.
func chordsIn(set *songmodel.Set, name string, from, to, bar float64) []hear.Chord {
	var rule *score.Rule
	for i := range set.Score.Rules {
		r := &set.Score.Rules[i]
		if r.Kind != score.KindChords || r.Err != "" || len(r.Chords) == 0 {
			continue
		}
		if len(r.Sections) == 0 && (rule == nil || len(rule.Sections) == 0) || slices.Contains(r.Sections, name) {
			rule = r
		}
	}
	if rule == nil {
		return nil
	}
	var out []hear.Chord
	for at := from; at < to-1e-6; {
		for _, c := range rule.Chords {
			out = append(out, hear.Chord{From: at, To: at + c.Beats*bar, Name: c.Chord.Name, Notes: c.Chord.Notes})
			at += c.Beats * bar
		}
	}
	return out
}

func lineOfChain(set *songmodel.Set, name string) int {
	for _, c := range set.Parts {
		if c.Name == name {
			return c.First
		}
	}
	return 0
}

// lineOfNotes is the line that has what a chain plays in a section: its
// pattern's, or the line that gives it notes.
func lineOfNotes(set *songmodel.Set, chain, section string) int {
	line := 0
	for _, r := range set.Score.Rules {
		if r.Kind != score.KindIn || r.Err != "" || !slices.Contains(r.Names, chain) || len(r.Sections) > 0 && !slices.Contains(r.Sections, section) {
			continue
		}
		line = r.Line
		for _, p := range set.Score.Rules {
			if p.Kind == score.KindPattern && r.Use != "" && p.Names[0] == r.Use {
				line = p.Line
			}
		}
	}
	return line
}

// aboutChain is every line of a set that says something of a chain: its
// code, and the comments that name it or a pattern of its own.
func aboutChain(set *songmodel.Set, name string) string {
	uses := map[string]bool{name: true}
	for _, r := range set.Score.Rules {
		if r.Kind == score.KindIn && slices.Contains(r.Names, name) && r.Use != "" {
			uses[r.Use] = true
		}
	}
	var out []string
	on := false
	for _, l := range set.Lines {
		t := strings.TrimSpace(l)
		if text, ok := strings.CutPrefix(t, mark()); ok {
			if strings.HasPrefix(strings.TrimSpace(text), "section ") {
				continue // where it plays is the song's business
			}
			for _, w := range nameWord.FindAllString(text, -1) {
				if uses[w] {
					out = append(out, t)
					break
				}
			}
			continue
		}
		if m := firstChain.FindString(l); m != "" {
			on = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m), ":")) == name
		}
		if on && t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}

var nameWord = regexp.MustCompile(`[a-z][a-z0-9_]*`)

// hearText is a hearing in words.
func hearText(h heardSet, all bool) string {
	var b strings.Builder
	loud := "silent"
	if h.LUFS != nil {
		loud = fmt.Sprintf("%.1f LUFS", *h.LUFS)
		if h.Near {
			loud = "about " + loud
		}
	}
	fmt.Fprintf(&b, "%s: %d:%02d, %s\n", h.Set, int(h.Seconds)/60, int(h.Seconds)%60, loud)
	if s := h.Since; s != nil {
		var w []string
		for _, x := range []struct {
			what string
			who  []string
		}{{"new", s.New}, {"changed", s.Changed}, {"gone", s.Gone}} {
			if len(x.who) > 0 {
				w = append(w, x.what+": "+strings.Join(x.who, " "))
			}
		}
		if len(w) == 0 {
			w = []string{"no part has changed"}
		}
		fmt.Fprintf(&b, "since last time: %s; %d found that were not there, %d no longer\n", strings.Join(w, ", "), len(s.Added), s.Fixed)
	}
	wide := 8
	for _, s := range h.Sections {
		wide = max(wide, len(s.Name)+1)
	}
	fmt.Fprintf(&b, "\n%-*s %5s %9s %8s   %5s %7s %7s %6s %5s   %s\n", wide, "section", "bars", "notes/bar", "level", "<120", "120-500", "500-2k", "2k-8k", ">8k", "parts")
	for _, s := range h.Sections {
		if len(s.Parts) == 0 {
			fmt.Fprintf(&b, "%-*s %5g         -   nothing plays in it yet\n", wide, s.Name, s.Bars)
			continue
		}
		fmt.Fprintf(&b, "%-*s %5g %9g %5.0f dB   ", wide, s.Name, s.Bars, s.Notes, s.DB)
		for k, w := range [synth.BandCount]int{4, 6, 6, 5, 4} {
			fmt.Fprintf(&b, "%*.0f%% ", w, 100*s.Bands[k])
		}
		fmt.Fprintf(&b, "  %s\n", strings.Join(s.Parts, " "))
	}
	if len(h.Findings) == 0 {
		if h.known > 0 {
			fmt.Fprintf(&b, "\nnothing new to know (%d from before: hear says them)\n", h.known)
		} else {
			b.WriteString("\nnothing clashes, hides or goes round unchanged\n")
		}
		return b.String()
	}
	b.WriteString("\nworth knowing (each may be meant):\n")
	fresh := map[string]bool{}
	if h.Since != nil {
		for _, f := range h.Since.Added {
			fresh[f.Key()] = true
		}
	}
	fs := slices.Clone(h.Findings)
	sort.SliceStable(fs, func(i, j int) bool { return fresh[fs[i].Key()] && !fresh[fs[j].Key()] })
	for i, f := range fs {
		if i == 10 && !all {
			fmt.Fprintf(&b, "  and %d more (-all says them)\n", len(fs)-10)
			break
		}
		mark := " "
		if fresh[f.Key()] {
			mark = "+"
		}
		where := ""
		if f.Section != "" {
			where = "in " + strings.Join(strings.Fields(f.Section), ", ") + ": "
		}
		line := ""
		if f.Line > 0 {
			line = fmt.Sprintf(" [line %d]", f.Line)
		}
		fmt.Fprintf(&b, "%s %-8s %s%s%s\n", mark, f.Kind, where, f.What, line)
	}
	if h.known > 0 {
		fmt.Fprintf(&b, "  and %d from before, not about this (hear says them)\n", h.known)
	}
	return b.String()
}
