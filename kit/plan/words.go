package plan

import (
	_ "embed"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

//go:embed words.txt
var wordsText string

// Word is one entry of the dictionary.
type Word struct {
	Kind  string `json:"kind"` // sound, word, mood or style
	Name  string `json:"name"`
	Means string `json:"means"` // what it stands for, as the file has it
	Like  string `json:"like"`  // what it sounds like, in plain words
}

// Setting is one thing about a sound that can be set.
type Setting struct {
	Name     string  `json:"name"`
	Unit     string  `json:"unit"`
	Min, Max float64 `json:"-"`
	Does     string  `json:"does"`
}

// Settings are every setting a sound has. Its unit is always written: an
// attack of 5 could be milliseconds or seconds.
var Settings = []Setting{
	{"attack", "ms", 0.1, 8000, "how long a note takes to begin (ms or s); 5 ms if it does not say"},
	{"decay", "ms", 10, 20000, "how long it takes to die away (ms or s)"},
	{"low cut", "Hz", 20, 8000, "takes away what is below"},
	{"high cut", "Hz", 40, 20000, "takes away what is above"},
	{"resonance", "%", 0, 100, "how much the high cut rings"},
	{"drive", "%", 0, 100, "distortion"},
	{"detune", "cents", 0, 50, "two copies this far apart, left and right"},
	{"reverb", "%", 0, 100, "how much of it is sent to the reverb; it needs a room"},
	{"room", "%", 0, 100, "how big the reverb's room is"},
	{"echo", "%", 0, 100, "how loud its repeats are; it needs an echo time"},
	{"echo time", "beats", 0.125, 4, "the time between repeats (3/4 beats)"},
	{"pan", "%", -100, 100, "left (-100) to right (100)"},
}

var dictionary = readWords(wordsText)

func readWords(text string) []Word {
	var out []Word
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l == "" || l[0] == '#' {
			continue
		}
		head, like, _ := strings.Cut(l, " | ")
		name, means, _ := strings.Cut(head, " = ")
		kind, name, _ := strings.Cut(name, " ")
		out = append(out, Word{kind, name, means, like})
	}
	return out
}

// Words are the dictionary's entries of a kind; all of them for "".
func Words(kind string) []Word {
	var out []Word
	for _, w := range dictionary {
		if kind == "" || w.Kind == kind {
			out = append(out, w)
		}
	}
	return out
}

// Find is what the dictionary has for a name, which can be a word and a
// mood at once (dark, dreamy).
func Find(name string) []Word {
	var out []Word
	for _, w := range dictionary {
		if w.Name == strings.ToLower(strings.TrimSpace(name)) {
			out = append(out, w)
		}
	}
	return out
}

func find(kind, name string) (Word, bool) {
	for _, w := range Find(name) {
		if w.Kind == kind {
			return w, true
		}
	}
	return Word{}, false
}

// Sound is what plays a part: where its notes come from, and the settings
// said for it, by the words it was described with or by number.
type Sound struct {
	Source string             `json:"source"`           // synth, sample, drum, voice, plugin or instrument
	Name   string             `json:"name"`             // which one; a drum's is the word the plan has for it (808 kick)
	Preset string             `json:"preset,omitempty"` // a plug-in's
	Set    map[string]float64 `json:"set,omitempty"`    // ms, Hz, %, cents and beats, by setting
	Words  []string           `json:"words,omitempty"`
}

// readSound reads "saw, warm, attack 5 ms": one sound, then words and
// settings in any order. A number wins over a word; two words that set the
// same thing differently are a mistake, as nobody could say which was meant.
func readSound(text string) (Sound, *Problem) {
	s := Sound{Set: map[string]float64{}}
	by := map[string]string{} // the setting, and the word that set it
	numbers := map[string]float64{}
	for _, item := range splitItems(text) {
		low := strings.ToLower(item)
		if set, v, p := readSetting(item); p != nil {
			return s, p
		} else if set != "" {
			if _, twice := numbers[set]; twice {
				return s, bad("say it once", "the sound has two settings for %s", set)
			}
			numbers[set] = v
			continue
		}
		src, isSource, p := readSource(item)
		if p != nil {
			return s, p
		}
		if isSource {
			if s.Source != "" {
				return s, bad("keep one, and make the other a part of its own", "a part has one sound, and this names two: %s and %s", s.Name, src.Name)
			}
			s.Source, s.Name, s.Preset = src.Source, src.Name, src.Preset
			continue
		}
		w, ok := find("word", low)
		if !ok {
			return s, unknownSound(item)
		}
		s.Words = append(s.Words, w.Name)
		for _, m := range splitItems(w.Means) {
			set, v, _ := readSetting(m)
			if other, clash := by[set]; clash && s.Set[set] != v {
				return s, bad(fmt.Sprintf("keep one of them, or say the number: %s %s", set, said(set, v)), "%s and %s both set the %s, to %s and %s", other, w.Name, set, said(set, s.Set[set]), said(set, v))
			}
			s.Set[set], by[set] = v, w.Name
		}
	}
	for set, v := range numbers {
		s.Set[set] = v
	}
	if lo, hi := s.Set["low cut"], s.Set["high cut"]; hi > 0 && lo >= hi {
		return s, bad("put the high cut above the low cut", "the low cut (%s) is not under the high cut (%s), so nothing would be left", said("low cut", lo), said("high cut", hi))
	}
	if s.Set["reverb"] > 0 && s.Set["room"] == 0 {
		return s, bad("room 20% (small), 50% or 90% (a hall)", "it has reverb, and does not say how big the room is")
	}
	if s.Set["echo"] > 0 && s.Set["echo time"] == 0 {
		return s, bad("echo time 3/4 beats", "it has an echo, and does not say how long after the note")
	}
	if s.Source == "" {
		return s, bad("begin with one of: "+names("sound"), "the sound says how it is, not what makes it")
	}
	return s, nil
}

// readSource reads what makes a sound: a sound of the dictionary, or a
// plug-in, a sample or an instrument by its name.
func readSource(item string) (Sound, bool, *Problem) {
	kind, rest, _ := strings.Cut(item, " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(kind) {
	case "plugin", "sample", "instrument":
		name, preset := rest, ""
		if strings.EqualFold(kind, "plugin") {
			name, preset, _ = strings.Cut(rest, " preset ")
		}
		name, preset = strings.Trim(strings.TrimSpace(name), `"`), strings.Trim(strings.TrimSpace(preset), `"`)
		name = strings.TrimPrefix(name, `\`)
		if name == "" || strings.ContainsAny(name+preset, `"#`) {
			return Sound{}, false, bad(`plugin "Surge XT" preset "Brass", sample mykick or instrument piano`, "%s needs one name", kind)
		}
		return Sound{Source: strings.ToLower(kind), Name: name, Preset: preset}, true, nil
	}
	if w, ok := find("sound", item); ok {
		src, name, _ := strings.Cut(w.Means, " ")
		return Sound{Source: src, Name: name}, true, nil
	}
	return Sound{}, false, nil
}

// readSetting reads "attack 5 ms"; "" for an item that is no setting.
func readSetting(item string) (string, float64, *Problem) {
	var s *Setting
	low := strings.ToLower(item)
	for i := range Settings {
		n := Settings[i].Name
		if (low == n || strings.HasPrefix(low, n+" ")) && (s == nil || len(n) > len(s.Name)) {
			s = &Settings[i]
		}
	}
	if s == nil {
		return "", 0, nil
	}
	fix := fmt.Sprintf("%s %s", s.Name, said(s.Name, max(s.Min, min(s.Max, map[string]float64{"ms": 200, "Hz": 1000, "%": 30, "cents": 10, "beats": 0.75}[s.Unit]))))
	rest := strings.TrimSpace(low[len(s.Name):])
	end := 0
	for end < len(rest) && strings.IndexByte("0123456789.-/", rest[end]) >= 0 {
		end++
	}
	v, ok := number(rest[:end])
	unit := strings.TrimSpace(rest[end:])
	if !ok {
		return "", 0, bad(fix, "%s has no number", s.Name)
	}
	switch want := strings.ToLower(s.Unit); {
	case unit == "":
		return "", 0, bad(fix, "%s %s does not say its unit", s.Name, rest)
	case unit == want, want == "beats" && unit == "beat", want == "cents" && unit == "cent":
	case want == "ms" && unit == "s", want == "hz" && unit == "khz":
		v *= 1000
	default:
		return "", 0, bad(fix, "%s is in %s, not %s", s.Name, s.Unit, unit)
	}
	if v < s.Min || v > s.Max {
		return "", 0, bad("keep it in that range", "%s goes from %s to %s", s.Name, said(s.Name, s.Min), said(s.Name, s.Max))
	}
	return s.Name, v, nil
}

// said is a setting's value as a plan writes it.
func said(set string, v float64) string {
	for _, s := range Settings {
		if s.Name != set {
			continue
		}
		n := strconv.FormatFloat(v, 'g', 6, 64)
		if s.Unit == "%" {
			return n + "%"
		}
		return n + " " + s.Unit
	}
	return ""
}

func names(kind string) string {
	var out []string
	for _, w := range Words(kind) {
		out = append(out, w.Name)
	}
	return strings.Join(out, ", ")
}

func unknownSound(item string) *Problem {
	var all []string
	for _, w := range dictionary {
		if w.Kind == "sound" || w.Kind == "word" {
			all = append(all, w.Name)
		}
	}
	for _, s := range Settings {
		all = append(all, s.Name)
	}
	fix := "susynth plan words lists every word; or say it in numbers, as in high cut 900 Hz"
	if n := closest(item, all); n != "" {
		fix = "did you mean " + n + "?"
	} else if ws := Find(item); len(ws) > 0 {
		fix = fmt.Sprintf("%s is a %s, not a sound: say what it does to this part (%s)", item, ws[0].Kind, ws[0].Like)
	}
	return bad(fix, "%q is not a word for a sound", item)
}

// closest is the name nearest to w, if one is near enough to be a slip.
func closest(w string, all []string) string {
	w = strings.ToLower(w)
	sort.Strings(all)
	best, bd := "", 3
	if len(w) < 5 {
		bd = 2
	}
	for _, n := range all {
		if d := distance(w, strings.ToLower(n)); d < bd {
			best, bd = n, d
		}
	}
	return best
}

func distance(a, b string) int {
	if len(a)-len(b) > 3 || len(b)-len(a) > 3 {
		return 9
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := range len(a) {
		cur := make([]int, len(b)+1)
		cur[0] = i + 1
		for j := range len(b) {
			cost := 1
			if a[i] == b[j] {
				cost = 0
			}
			cur[j+1] = min(prev[j+1]+1, cur[j]+1, prev[j]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// number reads 5, 0.5 or 3/4.
func number(s string) (float64, bool) {
	top, under, frac := strings.Cut(s, "/")
	v, err := strconv.ParseFloat(top, 64)
	if err != nil || strings.ContainsAny(s, "eExXnN") {
		return 0, false
	}
	if frac {
		d, err := strconv.ParseFloat(under, 64)
		if err != nil || d <= 0 {
			return 0, false
		}
		v /= d
	}
	return v, true
}

// splitItems splits at commas that are not between quotes.
func splitItems(s string) []string {
	var out []string
	quoted, from := false, 0
	add := func(t string) {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	for i := range len(s) {
		switch s[i] {
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				add(s[from:i])
				from = i + 1
			}
		}
	}
	add(s[from:])
	return out
}
