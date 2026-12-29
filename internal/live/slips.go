package live

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/near"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// slips are the lines of a set that are susynth's own, and not its language's, and that
// do nothing, or less than they say: they name a part or a bus there is not, ask for what
// cannot be, are a letter out, or say what does not reach a language that gives notes.
// They are said by susynth, for such a language need not know of these lines. (Glicol
// takes them up itself, and says them itself.)
func slips(l lang.Reader, s *songmodel.Set, code string) []lang.Mistake {
	d := l.Describe()
	if d.Kind != lang.Notes {
		return nil
	}
	var out []lang.Mistake
	say := func(line int, format string, a ...any) {
		out = append(out, lang.Mistake{Line: line, Text: fmt.Sprintf(format, a...), Warning: true})
	}
	all := func(ms []lang.Mistake) {
		for _, m := range ms {
			say(m.Line, "%s", m.Text)
		}
	}
	missing := func(part string) string {
		if s.Hears(part) {
			return ""
		}
		if s.Missing != nil {
			return s.Missing(part)
		}
		return "the code has no " + s.In.Part + " called " + part
	}
	heard := func(line int, part string) bool {
		why := missing(part)
		if why != "" {
			say(line, "%s", why)
		}
		return why == ""
	}

	buses := map[string]bool{}
	for _, b := range s.Buses {
		buses[b.Name] = true
		switch {
		case s.Hears(b.Name):
			say(b.Line, "bus %s: a %s has that name already; give the bus another", b.Name, s.In.Part)
		case b.Bad != "" && b.Bad == b.FX:
			also := "; for a plug-in: " + s.In.Mark + " bus " + b.Name + " through NAME"
			if songmodel.EffectNames != nil {
				if meant := near.To(b.FX, songmodel.EffectNames()); meant != "" {
					also = " (did you mean " + meant + "?)"
				}
			}
			say(b.Line, "bus %s: there is no effect called %s%s", b.Name, b.Bad, also)
		case b.Bad != "":
			say(b.Line, "bus %s: %s needs a number after it", b.Name, b.Bad)
		case b.Key != "" && missing(b.Key) != "":
			say(b.Line, "bus %s: %s", b.Name, missing(b.Key))
		}
	}
	for _, x := range s.Sends {
		if heard(x.Line, x.Part) && !buses[x.Bus] {
			say(x.Line, "%s sends to %s, but no bus is called that: %s bus %s reverb makes one", x.Part, x.Bus, s.In.Mark, x.Bus)
		}
	}
	for _, x := range s.Ducks {
		if heard(x.Line, x.Part) && heard(x.Line, x.Key) && x.Part == x.Key {
			say(x.Line, "%s cannot duck under itself: name another %s", x.Part, s.In.Part)
		}
	}
	for _, x := range s.Plugs {
		switch {
		case !x.Effect || !x.Builtin: // with a part there is not it may be someone's own words
			if x.Key != "" && s.Hears(x.Part) && missing(x.Key) != "" {
				say(x.Line, "%s: %s", x.Name, missing(x.Key))
			}
		case !heard(x.Line, x.Part):
		case x.Bad != "":
			say(x.Line, "%s: %s needs a number after it", x.Name, x.Bad)
		case x.Key != "" && missing(x.Key) != "":
			say(x.Line, "%s: %s", x.Name, missing(x.Key))
		}
	}
	for _, m := range s.Moves {
		if (m.Kind == "level" || m.Kind == "filter" || m.Kind == "mute") && !buses[m.Name] {
			heard(m.Line, m.Name)
		}
	}
	all(songmodel.GainMistakes(s.Model.Of(songmodel.KindGain), s.In, func(part string) bool { return buses[part] || s.Hears(part) }))
	all(songmodel.SongMistakes(s.Song, s.Model.Of(songmodel.KindSecTempo, songmodel.KindSecLevel, songmodel.KindSecKey), s.In, missing,
		func(songmodel.Section) string { return "" }))
	all(songmodel.TimeMistakes(s.Model.Of(songmodel.KindTime), s.In))
	_, wrong := songmodel.Master(s.Model.Of(songmodel.KindMaster), s.In.Mark)
	all(wrong)
	all(songmodel.LFOMistakes(s.Model.Of(songmodel.KindLFO), wordsOf(s), s.In))
	for _, m := range s.MidiMaps {
		if why := s.MidiMistake(m); why != "" && m.Do != "sets" {
			say(m.Line, "%s", why)
		}
	}

	// what the notes of such a language are not given
	for _, c := range s.Comments {
		if what := unheard(s, c); what != "" {
			say(c.Line, "%s %s does nothing here: %s, and %s gives its notes itself, where they are written", s.In.Mark, c.Text, what, d.Titled())
		}
		switch c.Kind {
		case songmodel.KindBPM, songmodel.KindLinkBPM:
			if _, ok := songmodel.ReadBPM(c.Fields[1]); !ok {
				say(c.Line, "%s %s: a tempo is from 20 to 999", s.In.Mark, c.Text)
			}
		case songmodel.KindMove:
			if _, ok := songmodel.ReadMove(score.Line{No: c.Line, Text: c.Text}); !ok {
				say(c.Line, "not read: write %s move 16 level %s 0.5 over 8 (or filter, mute, mixer, snapshot for level)", s.In.Mark, s.In.Part)
			}
		}
	}
	own := l.Read(code).Tempo // which comes before susynth's bpm line
	for _, c := range s.Comments {
		switch {
		case c.Kind == songmodel.KindBPM && own > 0:
			if at, ok := songmodel.ReadBPM(c.Fields[1]); ok && at != own {
				say(c.Line, "%s %s does nothing here: the code itself is at %g, and that is what is played", s.In.Mark, c.Text, own)
			}
		case c.Kind == songmodel.KindSecTempo && s.Song.Index(c.Fields[1]) >= 0:
			say(c.Line, "%s %s does nothing here: a section has the tempo of the set, in a language that gives its notes itself", s.In.Mark, c.Text)
		}
	}
	for _, w := range s.Words {
		if why := nearly(s, w.Text); why != "" {
			say(w.Line, "%s %s is not read: %s", s.In.Mark, w.Text, why)
		}
	}
	return out
}

func wordsOf(s *songmodel.Set) (out []score.Line) {
	for _, w := range s.Words {
		out = append(out, score.Line{No: w.Line, Text: w.Text})
	}
	return out
}

// unheard is what a comment is for, where that is something the notes of a language are
// not given by susynth: Glicol's are written anew with it. "" for any other, and for one
// that names no part of the set and so may be someone's own words.
func unheard(s *songmodel.Set, c songmodel.Said) string {
	ofPart := func(name string) bool { _, ok := s.Part(name); return name == "" || ok }
	switch c.Kind {
	case songmodel.KindSwing, songmodel.KindHumanise:
		if ofPart(c.Fields[1]) {
			return "it moves notes in time"
		}
	case songmodel.KindVel, songmodel.KindLen:
		if ofPart(c.Fields[1]) {
			return "it says how hard notes are, or how long"
		}
	case songmodel.KindSecKey:
		if s.Song.Index(c.Fields[1]) >= 0 {
			return "it moves notes to another key"
		}
	case songmodel.KindRecord, songmodel.KindFit:
		return "it makes a sample for Glicol's sampler"
	case songmodel.KindMidi:
		if strings.Contains(c.Text, " sets ") {
			return "it turns a number of a node of Glicol's"
		}
	case songmodel.KindScore:
		r, ok := score.ReadLine(score.Line{No: c.Line, Text: c.Text})
		if ok && r.Err == "" && (r.Kind == score.KindPattern || r.Kind == score.KindAbout || !slices.ContainsFunc(r.Names, func(n string) bool { return !ofPart(n) })) {
			return "it writes notes, or changes them"
		}
	}
	return ""
}

// The words that susynth's own lines begin with, and those that come after a part's name.
var (
	firstWords = []string{"bpm", "time", "link", "section", "song", "bus", "move", "set", "midi", "master"}
	afterPart  = []string{"sends", "ducks", "plays", "through", "level", "gain"}
	ofSection  = []string{"level"}
)

// begun are the lines that begin as one of susynth's with a number in its place, and do not go
// on as it, each with how it is written.
var begun = []struct {
	as  *regexp.Regexp
	how string
}{
	{regexp.MustCompile(`^bpm:?\s*[-+.0-9]\S*$`), "a tempo is from 20 to 999, MARK bpm 120"},
	{regexp.MustCompile(`^section\s+\S+\s+\S*[0-9]`), "write MARK section verse 8 bars: all (or the names of its PARTs), its name in small letters"},
	{regexp.MustCompile(`^move\s+[-+.0-9]`), "write MARK move 16 level PART 0.5 over 8"},
	{regexp.MustCompile(`^master\s+[-+.0-9]`), "write MARK master -14 LUFS"},
}

// nearly is why a comment that says nothing was most likely meant to be one of susynth's
// lines; "" for one that is only words. It is such a line with one word put right.
func nearly(s *songmodel.Set, text string) string {
	in := func(how string) string { return strings.NewReplacer("MARK", s.In.Mark, "PART", s.In.Part).Replace(how) }
	for _, b := range begun {
		if b.as.MatchString(text) {
			return in(b.how)
		}
	}
	f := strings.Fields(text)
	if len(f) < 2 {
		return ""
	}
	if s.Hears(f[0]) {
		number := len(f) > 2 && numbered.MatchString(f[2])
		switch f[1] {
		case "swing", "humanise", "humanize", "vel", "len", "slide", "strum":
			if number {
				return "such a line does nothing in a language that gives its notes itself"
			}
		case "follows":
			if len(f) == 3 {
				return "such a line does nothing in a language that gives its notes itself"
			}
		case "sends":
			return in("write MARK " + f[0] + " sends 0.3 to BUS")
		case "ducks":
			return in("write MARK " + f[0] + " ducks under PART 0.7")
		}
	}
	with := func(i int, words []string) string {
		w := near.To(f[i], words) // the word itself, in capitals, is the nearest there is
		if w == "" || w == f[i] {
			return ""
		}
		g := slices.Clone(f)
		g[i] = w
		if is := strings.Join(g, " "); reads(s, is) {
			return "did you mean " + s.In.Mark + " " + is + "?"
		}
		return ""
	}
	if why := with(0, firstWords); why != "" {
		return why
	}
	if s.Hears(f[0]) {
		return with(1, afterPart)
	}
	if s.Song.Index(f[0]) >= 0 {
		return with(1, ofSection)
	}
	return ""
}

// reads reports whether a comment's text is a line that susynth takes up in this set.
func reads(s *songmodel.Set, text string) bool {
	for _, k := range songmodel.Kinds() {
		f := k.Find(text)
		if f == nil {
			continue
		}
		switch k.Kind {
		case songmodel.KindBPM, songmodel.KindLinkBPM:
			_, ok := songmodel.ReadBPM(f[1])
			return ok
		case songmodel.KindBus:
			on := strings.Fields(f[2])[0]
			return on == "through" || songmodel.EffectNames != nil && slices.Contains(songmodel.EffectNames(), on)
		case songmodel.KindSend, songmodel.KindDuck, songmodel.KindPlug, songmodel.KindLevel, songmodel.KindGain:
			return s.Hears(f[1])
		case songmodel.KindSecTempo, songmodel.KindSecLevel:
			return s.Song.Index(f[1]) >= 0
		case songmodel.KindMove:
			_, ok := songmodel.ReadMove(score.Line{Text: text})
			return ok
		}
		return true
	}
	return false
}
