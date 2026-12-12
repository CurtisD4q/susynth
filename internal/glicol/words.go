package glicol

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Nodes is every node name Glicol 0.13.5 knows, as its grammar has them.
var Nodes = map[string]bool{
	"sin": true, "saw": true, "squ": true, "tri": true, "noise": true, "noiz": true, "imp": true,
	"sig": true, "constsig": true, "points": true, "adc": true,
	"seq": true, "choose": true, "speed": true, "arrange": true, "psampler": true,
	"sp": true, "sampler": true, "sawsynth": true, "squsynth": true, "trisynth": true,
	"psynth": true, "p_synth": true, "pattern_synth": true, "msgsynth": true, "msg_synth": true,
	"bd": true, "sn": true, "hh": true,
	"mul": true, "add": true, "pan": true, "balance": true, "mix": true, "sendpass": true, "get": true,
	"lpf": true, "hpf": true, "rhpf": true, "onepole": true,
	"delayn": true, "delayms": true, "apfmsgain": true, "apfgain": true, "plate": true, "reverb": true,
	"envperc": true, "adsr": true,
	"expr": true, "eval": true, "meta": true, "script": true,
}

// ruleWords says what each of Glicol's grammar rules is, in plain words.
var ruleWords = map[string]string{
	"EOI":          "the end of the line",
	"block":        "a chain's name and a colon (such as o:)",
	"reference":    "a chain's name (such as ~lfo)",
	"node":         "a node (such as sin, seq or mul)",
	"number":       "a number",
	"float":        "a number with a point (such as 300.0)",
	"integer":      "a whole number",
	"symbol":       `a sample's name (such as \kick)`,
	"chain":        "a chain (such as sin 440 >> mul 0.1)",
	"line":         "a chain's name and a colon (such as o:)",
	"note":         "a note (a MIDI number) or _ for a rest",
	"rest":         "_ for a rest",
	"note_ref":     "~ and one letter (such as ~a)",
	"compound":     "a step of the sequence",
	"code":         "code between backticks",
	"pattern":      "a quoted pattern",
	"event":        "a quoted event",
	"bar":          "a fraction (such as 1/4)",
	"time":         "a time",
	"point":        "a point (such as 1/4 => 0.5)",
	"value_time":   "a value and a time (such as 60@0.5)",
	"comment":      "a comment",
	"eval_content": "an expression",
}

var expected = regexp.MustCompile(`^expected \[([^\]]*)\](?:, and not \[([^\]]*)\])?$`)

// Explain puts one of Glicol's own messages into plain words, and says what
// was found where it stopped. line is the line the error is on, col its
// column from 1 (0 when Glicol gave none).
func Explain(msg, line string, col int) string {
	m := expected.FindStringSubmatch(msg)
	if m == nil {
		return msg
	}
	want := words(m[1])
	var b strings.Builder
	if len(want) == 0 {
		b.WriteString("Glicol cannot read this")
	} else {
		b.WriteString("Glicol expected ")
		b.WriteString(orList(want))
	}
	if found := tokenAt(line, col); found != "" && !(found == ruleWords["EOI"] && strings.Contains(b.String(), found)) {
		b.WriteString(", and found ")
		b.WriteString(found)
	}
	if hint := hintFor(line, col); hint != "" {
		b.WriteString(". ")
		b.WriteString(hint)
	}
	return b.String()
}

func words(list string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range strings.Split(list, ",") {
		r = strings.TrimSpace(r)
		w, ok := ruleWords[r]
		if !ok {
			w = strings.ReplaceAll(r, "_", " ")
		}
		if r != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	// The end of the line reads best last.
	sort.SliceStable(out, func(i, j int) bool { return out[j] == ruleWords["EOI"] && out[i] != out[j] })
	return out
}

func orList(ws []string) string {
	switch len(ws) {
	case 1:
		return ws[0]
	case 2:
		return ws[0] + " or " + ws[1]
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " or " + ws[len(ws)-1]
}

// tokenAt is the word at column col (from 1) of line, quoted, or "" when
// there is none.
func tokenAt(line string, col int) string {
	r := []rune(line)
	if col < 1 || col > len(r)+1 {
		return ""
	}
	i := col - 1
	if i >= len(r) || strings.TrimSpace(string(r[i:])) == "" {
		return "the end of the line"
	}
	for i < len(r) && unicode.IsSpace(r[i]) {
		i++
	}
	j := i
	for j < len(r) && !unicode.IsSpace(r[j]) {
		j++
	}
	return "“" + string(r[i:j]) + "”"
}

// hintFor says what is most likely meant, for the mistakes made most.
func hintFor(line string, col int) string {
	tok := strings.Trim(tokenAt(line, col), "“”")
	// A misspelt node reads to Glicol as a chain's name ("lfp" for lpf), so
	// it stops on the number after it: the word before is the mistake.
	if prev := wordBefore(line, col); prev != "" && !Nodes[prev] && (tok == "the end of the line" || !isWord(tok)) {
		if near := nearest(prev); near != "" {
			return "There is no node called " + prev + "; did you mean " + near + "?"
		}
	}
	switch {
	case tok == "the end of the line":
		return ""
	case strings.HasPrefix(tok, "##"):
		return "This is JavaScript, which glicol.org runs in the browser. susynth-glicol works out arithmetic in it (##Math.pow(2, 7/12) * 440#), but not this: put its value in its place"
	case strings.HasPrefix(tok, "#"):
		return "Comments in Glicol start with //"
	case strings.HasPrefix(tok, ":"):
		return `Glicol has no :symbols: a sample is \name, a note is a MIDI number`
	case tok == "live_loop" || tok == "play" || tok == "sleep" || tok == "use_bpm":
		return "That is Sonic Pi; a Glicol chain is a name, a colon and nodes joined by >>"
	case isWord(tok) && !Nodes[tok]:
		if near := nearest(tok); near != "" {
			return "There is no node called " + tok + "; did you mean " + near + "?"
		}
		return "There is no node called " + tok
	}
	return ""
}

// wordBefore is the word just before column col (from 1), when it follows
// >> and is not a ~name: a node's place.
func wordBefore(line string, col int) string {
	r := []rune(line)
	i := min(max(col-1, 0), len(r))
	for i > 0 && unicode.IsSpace(r[i-1]) {
		i--
	}
	j := i
	for j > 0 && (unicode.IsLetter(r[j-1]) || unicode.IsDigit(r[j-1]) || r[j-1] == '_') {
		j--
	}
	if j == i || !strings.HasSuffix(strings.TrimRightFunc(string(r[:j]), unicode.IsSpace), ">>") {
		return ""
	}
	return string(r[j:i])
}

func isWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(unicode.IsLetter(r) || r == '_' || unicode.IsDigit(r)) {
			return false
		}
	}
	return unicode.IsLetter([]rune(s)[0])
}

// nearest is the node name closest to w, if one is close.
func nearest(w string) string {
	best, bd := "", 3
	for n := range Nodes {
		if d := distance(w, n); d < bd || (d == bd && best != "" && n < best) {
			best, bd = n, d
		}
	}
	if bd > 2 || (bd == 2 && len(w) < 4) {
		return ""
	}
	return best
}

func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev, pprev := make([]int, len(rb)+1), make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			// two letters the wrong way round are one mistake
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				cur[j] = min(cur[j], pprev[j-2]+1)
			}
		}
		pprev, prev = prev, cur
	}
	return prev[len(rb)]
}

// unworking are nodes Glicol 0.13.5's grammar takes but its engine panics
// on (reverb and expr are "not implemented", sendpass panics in the parser,
// psynth reading its script), with what to write instead.
var unworking = []struct{ node, instead string }{
	{"reverb", "plate 0.3 is Glicol's reverb, or // CHAIN through reverb room 0.8 puts a built-in one on it"},
	{"expr", "meta, with the same script"},
	{"sendpass", "use the ~chain itself where it is wanted, or mix ~a ~b"},
	{"psynth", "a seq and a synth after it: seq 60 _ 64 _ >> sawsynth 0.01 0.2"},
	{"p_synth", "a seq and a synth after it: seq 60 _ 64 _ >> sawsynth 0.01 0.2"},
	{"pattern_synth", "a seq and a synth after it: seq 60 _ 64 _ >> sawsynth 0.01 0.2"},
}

var unworkingNode = func() *regexp.Regexp {
	var names []string
	for _, u := range unworking {
		names = append(names, u.node)
	}
	return regexp.MustCompile(`(^|[\s:>])(` + strings.Join(names, "|") + `)(\s|$)`)
}()

// Unworking finds the first node in code that Glicol 0.13.5 cannot play
// though it reads it, outside comments and scripts between backticks: its
// name, its line (from 1) and what to write instead. It says why Glicol
// failed on code in words the person can act on.
func Unworking(code string) (node string, line int, instead string) {
	inTick := false
	for i, l := range strings.Split(code, "\n") {
		var outside strings.Builder
		for _, part := range strings.SplitAfter(l, "`") {
			if !inTick {
				outside.WriteString(strings.TrimSuffix(part, "`"))
			}
			if strings.HasSuffix(part, "`") {
				inTick = !inTick
			}
		}
		if m := unworkingNode.FindStringSubmatch(stripComment(outside.String())); m != nil {
			for _, u := range unworking {
				if u.node == m[2] {
					return u.node, i + 1, u.instead
				}
			}
		}
	}
	return "", 0, ""
}
