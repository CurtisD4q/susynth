package glicol

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// CommentMark starts a comment in Glicol: what a set's sound file lines
// are given to be read as the set's own comments.
const CommentMark = "//"

// Glicol's language has no words for a tempo, a plug-in, a bus or a song,
// so a set says them in comments, each on a line of its own. This file is
// the one place that reads them: a new kind of comment is a new Kind and
// its line in commentKinds, and every reader of it asks Set.Said.

// Kind is what a comment says.
type Kind string

// The kinds of comment, each with the file that says how it is written.
const (
	KindBPM        Kind = "bpm"         // text.go
	KindBPMLink    Kind = "bpm link"    // control.go
	KindLinkBPM    Kind = "link bpm"    // control.go
	KindTime       Kind = "time"        // text.go
	KindEngine     Kind = "glicol"      // engine.go
	KindSection    Kind = "section"     // song.go
	KindSongRepeat Kind = "song repeat" // song.go
	KindBus        Kind = "bus"         // mixing.go
	KindSend       Kind = "sends"       // mixing.go
	KindDuck       Kind = "ducks"       // mixing.go
	KindPlug       Kind = "plug-in"     // plugs.go: plays, through
	KindPlugSet    Kind = "set"         // plugs.go
	KindMove       Kind = "move"        // moves.go
	KindRecord     Kind = "record"      // takes.go
	KindFit        Kind = "fit"         // takes.go
	KindMidi       Kind = "midi"        // control.go
	KindMaster     Kind = "master"      // master.go
	KindSwing      Kind = "swing"       // groove.go
	KindHumanise   Kind = "humanise"    // groove.go
	KindVel        Kind = "vel"         // groove.go
	KindLen        Kind = "len"         // groove.go
	KindSecTempo   Kind = "sectempo"    // song.go
	KindMidiPlay   Kind = "midiplay"    // control.go
	KindTag        Kind = "tag"         // master.go
	KindSecKey     Kind = "seckey"      // song.go
	KindSecLevel   Kind = "seclevel"    // song.go
	KindLevel      Kind = "level"       // moves.go
	KindLFO        Kind = "lfo"         // lfo.go
	KindGain       Kind = "gain"        // gain.go
	KindScore      Kind = "score"       // scored.go: chords, follows, arp, strum, pattern, in, sings, drummer
)

// Comment is one whole-line comment.
type Comment struct {
	Line int    // from 1
	Kind Kind   // "" for one that says nothing to the program
	Text string // the comment, after its //
	m    []string
}

// A kind is known by its line's pattern, read as "// " and the comment; or,
// for a kind internal/songmodel reads, by asking it of the comment alone.
type commentKind struct {
	kind Kind
	re   *regexp.Regexp
	find func(text string) []string
}

// says reports whether line, a comment as "// " and its text, is of the
// kind, and what its pattern found in it: the chain it names first, where
// it names one, which readers of every kind go by.
func (k commentKind) says(line string) (m []string, ok bool) {
	if k.re != nil {
		m = k.re.FindStringSubmatch(line)
		return m, m != nil
	}
	if text, ok := commentOf(line); ok {
		m = k.find(text)
	}
	return m, m != nil
}

// spaces are what a line's pattern takes for space (\s), which is what
// may stand about a comment's // and its text.
const spaces = " \t\n\f\r"

// commentOf is what a line says after its //, and whether it is a comment
// with the line to itself.
func commentOf(line string) (text string, ok bool) {
	text, ok = strings.CutPrefix(strings.Trim(line, spaces), CommentMark)
	return strings.Trim(text, spaces), ok
}

var commentKinds = []commentKind{
	{KindBPM, nil, songmodel.BPMFields},
	{KindBPMLink, nil, songmodel.BPMLinkFields},
	{KindLinkBPM, nil, songmodel.LinkBPMFields},
	{KindTime, nil, songmodel.TimeFields},
	{KindEngine, engineLine, nil},
	{KindSection, nil, songmodel.SectionFields},
	{KindSongRepeat, nil, songmodel.SongRepeatFields},
	{KindBus, nil, songmodel.BusFields},
	{KindSend, nil, songmodel.SendFields},
	{KindDuck, nil, songmodel.DuckFields},
	{KindPlug, nil, songmodel.PlugFields},
	{KindPlugSet, nil, songmodel.PlugSetFields},
	{KindMove, nil, songmodel.MoveFields},
	{KindRecord, nil, songmodel.RecordFields},
	{KindFit, nil, songmodel.FitFields},
	{KindMidi, nil, songmodel.MidiFields},
	{KindMaster, nil, songmodel.MasterFields},
	{KindSwing, nil, songmodel.SwingFields},
	{KindHumanise, nil, songmodel.HumaniseFields},
	{KindVel, nil, songmodel.VelFields},
	{KindLen, nil, songmodel.LenFields},
	{KindSecTempo, nil, songmodel.SecTempoFields},
	{KindMidiPlay, nil, songmodel.MidiPlayFields},
	{KindTag, nil, songmodel.TagFields},
	{KindSecKey, nil, songmodel.SecKeyFields},
	{KindSecLevel, nil, songmodel.SecLevelFields},
	{KindLevel, nil, songmodel.LevelFields},
	{KindLFO, nil, songmodel.LFOFields},
	{KindGain, nil, songmodel.GainFields},
}

// readComments reads every whole-line comment of lines: said are those
// that say something, one for each kind a line reads as (a chain called
// bus makes "// bus sends 0.3 to hall" both a send and a bus); words are
// the rest.
//
// A line that says nothing as it is, and names several chains before what
// it says (// c1 c2 c3 sends 0.3 to hall), is read as a line for each of
// them (ungroup): names are the chains and buses it may name.
//
// mark is what the lines' comments start with. Everything past this point
// reads a comment as "// " and its text, whatever the mark was, so another
// language's comments are read here by giving its own.
func readComments(lines []string, mark string, names map[string]bool) (said, words []Comment) {
	for _, l := range score.Comments(lines, mark) {
		i, text := l.No-1, l.Text
		line := CommentMark + " " + text
		if r, ok := score.ReadLine(l); ok && r.Err == "" {
			said = append(said, Comment{Line: l.No, Kind: KindScore, Text: text})
			continue
		}
		is := false
		for _, k := range commentKinds {
			if m, ok := k.says(line); ok {
				said = append(said, Comment{Line: i + 1, Kind: k.kind, Text: text, m: m})
				is = true
			}
		}
		if !is {
			for _, one := range ungroup(line, names) {
				for _, k := range commentKinds {
					if m, ok := k.says(one); ok {
						said = append(said, Comment{Line: i + 1, Kind: k.kind, Text: strings.TrimSpace(strings.TrimPrefix(one, "//")), m: m})
						is = true
					}
				}
			}
		}
		if !is {
			words = append(words, Comment{Line: i + 1, Text: text})
		}
	}
	return said, words
}

// groupLine is a comment that names several chains before what it says of
// each: a chord's chains, which would else each need the line.
var groupLine = regexp.MustCompile(`^\s*//\s*((?:~?[a-z][a-z0-9_]*\s+){2,}?)(sends|ducks|plays|through|vel|len|level|gain|swing|humani[sz]e)\b(.*)$`)

// groupNames are the names a comment gives before what it says of each,
// and the rest of it; none for a line that is not written so.
func groupNames(line string) (group []string, rest string) {
	m := groupLine.FindStringSubmatch(line)
	if m == nil {
		return nil, ""
	}
	return strings.Fields(m[1]), m[2] + m[3]
}

// ungroup is a comment that names several chains as a comment for each
// (// c1 c2 sends 0.3 to hall: // c1 sends 0.3 to hall, // c2 sends 0.3
// to hall), or nil for one that is not such a line. Every name has to be
// one of names: a line of words (// the bass plays loud) is left as it is.
func ungroup(line string, names map[string]bool) []string {
	group, rest := groupNames(line)
	if len(group) < 2 {
		return nil
	}
	for _, n := range group {
		if !names[n] {
			return nil
		}
	}
	out := make([]string, 0, len(group))
	for i, n := range group {
		out = append(out, "// "+n+" "+copyOf(rest, i+1))
	}
	return out
}

// copyOf is what follows a group line's names for its kth chain: a plug-in
// they play or go through is a copy of its own for each chain after the
// first (Kars, Kars#2, Kars#3), as a chord's notes each want one; an SFZ
// instrument and a built-in effect are as written, as every chain has its
// own already.
func copyOf(rest string, k int) string {
	verb, arg, _ := strings.Cut(rest, " ")
	arg = strings.TrimSpace(arg)
	if k < 2 || (verb != "plays" && verb != "through") || arg == "" || strings.HasPrefix(arg, "sfz ") {
		return rest
	}
	if f := strings.Fields(arg); verb == "through" && IsFX(f[0]) {
		return rest
	}
	name, key := arg, ""
	if verb == "through" {
		name, key = splitKey(arg)
	}
	name, preset, hasPreset := strings.Cut(name, " preset ")
	out := verb + " " + strings.TrimSpace(name) + "#" + strconv.Itoa(k)
	if hasPreset {
		out += " preset " + strings.TrimSpace(preset)
	}
	if key != "" {
		out += " sidechain " + key
	}
	return out
}

// groupMistakes say a line that names several chains, all but one of
// which the code has: the one it has not is most likely misspelt, and the
// line says nothing as it is.
func (s *Set) groupMistakes() []Mistake {
	names := s.names()
	var out []Mistake
	for _, c := range s.words {
		group, _ := groupNames("// " + c.Text)
		var missing []string
		for _, n := range group {
			if !names[n] {
				missing = append(missing, n)
			}
		}
		if len(group) >= 3 && len(missing) == 1 || len(group) == 2 && len(missing) == 1 && names[group[0]] && strings.ContainsAny(missing[0], "0123456789_") {
			out = append(out, Mistake{c.Line, "// " + c.Text + " is not read: the code has no chain called " + missing[0]})
		}
	}
	return out
}

// names are the chains and buses a comment may name.
func (s *Set) names() map[string]bool {
	names := map[string]bool{}
	for _, c := range s.Chains {
		names[c.Name] = true
	}
	for _, line := range s.Lines {
		if m := fieldsOf(line, songmodel.BusFields); m != nil {
			names[m[1]] = true
		}
	}
	return names
}

// kindsOf are the kinds text, a comment without its //, reads as.
func kindsOf(text string) []Comment {
	said, _ := readComments([]string{CommentMark + " " + text}, CommentMark, nil)
	return said
}

// understood reports whether text, a comment without its //, says
// something this set can take up: it reads as one of the kinds, and as more
// than the loosest of them would let pass (any "x plays y" reads as a
// plug-in's line, so x has to be a chain).
func (s *Set) understood(text string) bool {
	for _, c := range kindsOf(text) {
		switch c.Kind {
		case KindBPM, KindLinkBPM:
			if _, ok := tempo(c.m[1]); ok {
				return true
			}
		case KindBus:
			if f := strings.Fields(c.m[2]); f[0] == "through" || IsFX(f[0]) {
				return true
			}
		case KindSend, KindDuck, KindPlug:
			if s.has(c.m[1]) {
				return true
			}
		case KindMove:
			if _, ok := readMove(c); ok {
				return true
			}
		case KindMaster:
			if _, why := readMaster(c); why == "" {
				return true
			}
		case KindSwing:
			if _, _, ok := readSwing(c); ok && (c.m[1] == "" || s.has(c.m[1])) {
				return true
			}
		case KindHumanise:
			if _, _, ok := readHumanise(c); ok && (c.m[1] == "" || s.has(c.m[1])) {
				return true
			}
		case KindVel, KindLen:
			if s.has(c.m[1]) {
				return true
			}
		case KindMidiPlay:
			if s.Hears(c.m[1]) {
				return true
			}
		case KindSecTempo, KindSecKey, KindSecLevel:
			if s.Song.Index(c.m[1]) >= 0 {
				return true
			}
		case KindEngine:
			// every word one that such a line can have
			f := strings.Fields(strings.ToLower(c.m[1]))
			if len(f) > 0 && !slices.ContainsFunc(f, func(w string) bool {
				return w != "fixed" && !looksLikeVersion.MatchString(strings.TrimPrefix(w, "v"))
			}) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// The words a comment that says something begins with, and the words that
// come after a chain's name in one.
var (
	firstWords  = []string{"bpm", "bpm:", "time", "link", "glicol:", "section", "song", "bus", "move", "set", "record", "fit", "midi", "master", "swing", "humanise", "humanize"}
	secondWords = []string{"sends", "ducks", "plays", "through", "swing", "humanise", "humanize", "vel", "len", "tempo", "key", "level", "gain", "follows", "arp", "strum", "slide"}
)

// How each kind of comment is written, for one that begins as it and does
// not go on as it.
var (
	nearBPM      = regexp.MustCompile(`^bpm:?\s*[-+.0-9]\S*$`)
	nearLink     = regexp.MustCompile(`^link\s+bpm\b`)
	nearSection  = regexp.MustCompile(`^section\s+\S+\s+\S*[0-9]`)
	nearMove     = regexp.MustCompile(`^move\s+[-+.0-9]`)
	nearSet      = regexp.MustCompile(`^set\s+"`)
	nearTake     = regexp.MustCompile(`^(record|fit)\s+\\`)
	nearMidi     = regexp.MustCompile(`^midi\s+(?:(?:cc|note)\b|\S+\s+[0-9])`)
	nearSwing    = regexp.MustCompile(`^swing\s+[-+.0-9]`)
	nearHumanise = regexp.MustCompile(`^humani[sz]e\s+[-+.0-9]`)
	nearMaster   = regexp.MustCompile(`^master\s+[-+.0-9]`)
	nearEngine   = regexp.MustCompile(`^glicol\s+(?:fixed|v?[0-9]+(?:\.[0-9]+)+)\b`)
)

const (
	howBPM     = "a tempo is a number from 20 to 999: // bpm 120 (or // bpm link)"
	howSection = "a section reads // section NAME 8 bars: CHAINS (or all), its name in small letters"
	howMove    = "a move reads // move BEAT level|filter|mute|mixer NAME VALUE, then over BEATS if it glides (mute: on or off), or // move BEAT snapshot NAME"
	howSet     = "a control is set by // set \"PLUG-IN\" \"CONTROL\" NUMBER"
	howTake    = "// record \\NAME 4 beats (from CHAIN, for a chain's own sound), and // fit \\NAME 4 beats (tones, for a melody)"
	howMidi    = "// midi cc NUMBER or // midi note NUMBER (then channel 1 to 16, if only one), then sets ~chain FROM TO, level CHAIN, filter CHAIN, master, plugin \"PLUG-IN\" \"CONTROL\", next section, previous section, section NAME, hold, or toggles CHAIN · // midi notes play CHAIN"
)

// nearlySaid are the comments that begin as one that says something and
// do not read as one, so say nothing: a word misspelt, in capitals, or
// what follows it not as it should be. A comment that is only words is
// left alone.
func (s *Set) nearlySaid() []Mistake {
	var out []Mistake
	said := func(line int, format string, a ...any) {
		out = append(out, Mistake{line, fmt.Sprintf(format, a...)})
	}
	// those that read as their kind, with a number no set can have
	for _, c := range s.Comments {
		switch c.Kind {
		case KindBPM, KindLinkBPM:
			if _, ok := tempo(c.m[1]); !ok {
				said(c.Line, "// %s: %s", c.Text, howBPM)
			}
		case KindMove:
			if _, ok := readMove(c); !ok {
				said(c.Line, "// %s is not read: %s", c.Text, howMove)
			}
		}
	}
	for _, c := range s.words {
		f := strings.Fields(c.Text)
		if len(f) < 2 {
			continue
		}
		low := strings.ToLower(f[0])
		switch {
		case nearBPM.MatchString(c.Text):
			said(c.Line, "// %s: %s", c.Text, howBPM)
			continue
		case nearLink.MatchString(c.Text):
			said(c.Line, "// %s: // link bpm 128 gives the Link session a tempo, from 20 to 999", c.Text)
			continue
		case len(f) == 2 && f[0] == "bpm" && f[1] != "link" && distance(strings.ToLower(f[1]), "link") <= 1:
			said(c.Line, "// %s is not read: did you mean // bpm link?", c.Text)
			continue
		case len(f) == 2 && f[0] == "song" && f[1] != "repeat" && distance(strings.ToLower(f[1]), "repeat") <= 2:
			said(c.Line, "// %s is not read: did you mean // song repeat?", c.Text)
			continue
		case nearSection.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howSection)
			continue
		case nearMove.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howMove)
			continue
		case nearSet.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howSet)
			continue
		case nearTake.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howTake)
			continue
		case nearMidi.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howMidi)
			continue
		case nearSwing.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howSwing)
			continue
		case nearHumanise.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howHumanise)
			continue
		case s.has(f[0]) && f[1] == "swing" && numbered(f):
			said(c.Line, "// %s is not read: %s", c.Text, howSwing)
			continue
		case s.has(f[0]) && (f[1] == "humanise" || f[1] == "humanize") && numbered(f):
			said(c.Line, "// %s is not read: %s", c.Text, howHumanise)
			continue
		case s.has(f[0]) && f[1] == "gain":
			said(c.Line, "// %s is not read: %s", c.Text, howGain)
			continue
		case s.has(f[0]) && f[1] == "vel" && numbered(f):
			said(c.Line, "// %s is not read: %s", c.Text, howVel)
			continue
		case s.has(f[0]) && f[1] == "len" && numbered(f):
			said(c.Line, "// %s is not read: %s", c.Text, howLen)
			continue
		case nearMaster.MatchString(c.Text):
			said(c.Line, "// %s is not read: %s", c.Text, howMaster)
			continue
		case nearEngine.MatchString(c.Text):
			said(c.Line, "// %s is not read: put a colon after glicol, // glicol: %s", c.Text, strings.Join(f[1:], " "))
			continue
		case s.has(f[0]) && f[1] == "sends":
			said(c.Line, "// %s is not read: a send reads // %s sends 0.3 to BUS", c.Text, f[0])
			continue
		case s.has(f[0]) && f[1] == "ducks":
			said(c.Line, "// %s is not read: a duck reads // %s ducks under CHAIN 0.7 (and release 0.3)", c.Text, f[0])
			continue
		}
		// a first word in capitals or a letter out, that would say
		// something were it right
		if w, ok := s.meant(low, f[0], firstWords, func(w string) string {
			return w + " " + strings.Join(f[1:], " ")
		}); ok {
			said(c.Line, "// %s is not read: did you mean // %s?", c.Text, w)
			continue
		}
		// and the word after a chain's name
		if s.has(f[0]) {
			if w, ok := s.meant(strings.ToLower(f[1]), f[1], secondWords, func(w string) string {
				return f[0] + " " + w + " " + strings.Join(f[2:], " ")
			}); ok {
				said(c.Line, "// %s is not read: did you mean // %s?", c.Text, strings.TrimSpace(w))
			}
		}
	}
	return out
}

// meant finds what a word of a comment was meant to be: low (the word in
// small letters), or one of words a letter away from it, whichever makes
// the comment (as with gives it, the word put right) one that is understood.
func (s *Set) meant(low, was string, words []string, with func(string) string) (string, bool) {
	try := func(w string) (string, bool) {
		text := strings.TrimSpace(with(w))
		return text, w != was && s.understood(text)
	}
	if text, ok := try(low); ok {
		return text, true
	}
	for _, w := range words {
		if d := distance(low, w); d == 1 || (d == 2 && len(w) >= 6) {
			if text, ok := try(w); ok {
				return text, true
			}
		}
	}
	return "", false
}

// numbered reports whether the third word of a comment begins as a number
// does: "pad swing 5x" was meant to say something, "pad swing gently" not.
func numbered(f []string) bool {
	return len(f) > 2 && strings.ContainsAny(f[2][:1], "-+.0123456789")
}
