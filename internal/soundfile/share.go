package soundfile

import (
	"regexp"
	"strings"
)

var (
	inQuotes = regexp.MustCompile(`"[^"]*"`)
	oneName  = regexp.MustCompile(`~?[A-Za-z0-9_]+`)
	// moves and midi lines name a chain after one of these
	aimed = regexp.MustCompile(`\s(?:level|filter|mute|solo|play|sets|from)\s+(~?[a-z][a-z0-9_]*)`)
)

// Share is a sound file's text to give to others: without the lines that
// speak of a chain (chain) or a plug-in (plug) that the set does not have,
// and without the comments that name one. gone are the chains known to have
// been in the set and not to be in it any more. A text that cannot be read is
// given as it is.
func Share(text string, gone []string, chain, plug func(string) bool) string {
	if _, err := Parse(strings.NewReader(text)); err != nil {
		return text
	}
	out := map[string]bool{} // names that may not be in it
	for _, g := range gone {
		out[strings.TrimPrefix(g, "~")] = true
	}
	lose := func(name string) { out[strings.TrimPrefix(name, "~")] = true }
	lines := strings.Split(text, "\n")
	keep := make([]string, 0, len(lines))
	for _, l := range lines {
		bare := strings.TrimSpace(l)
		if bare == "" || strings.HasPrefix(bare, "#") {
			keep = append(keep, l)
			continue
		}
		bare = strings.TrimSpace(strings.TrimPrefix(bare, "//"))
		w := strings.Fields(bare)
		if len(w) == 0 {
			continue
		}
		var named []string // the chains it speaks of
		switch w[0] {
		case "mix":
			if len(w) > 1 && w[1] != "master" {
				named = w[1:2]
			}
		case "take": // or a chain called take: take plays…
			if len(w) > 1 && len(keys(bare)) == 0 {
				named = w[1:2]
			}
		case "state", "preset", "set", "lfo", "plugin":
			if m := inQuotes.FindString(bare); m != "" && !plug(strings.Trim(m, `"`)) {
				continue
			}
		case "midi", "move":
			if m := inQuotes.FindString(bare); m != "" && !plug(strings.Trim(m, `"`)) {
				continue
			}
			for _, m := range aimed.FindAllStringSubmatch(bare, -1) {
				named = append(named, m[1])
			}
		}
		if ks := keys(bare); len(ks) > 0 && w[0] != "mix" && !setLine.MatchString(bare) { // lead plays, kick snare through
			for _, k := range ks {
				name, _, _ := strings.Cut(k, "\x00")
				named = append(named, name)
			}
		}
		here := 0
		for _, n := range named {
			if chain(n) {
				here++
			} else {
				lose(n)
			}
		}
		if len(named) > 0 && here == 0 {
			continue
		}
		if here < len(named) { // of several chains, those that are there
			for _, n := range named {
				if !chain(n) {
					l = regexp.MustCompile(`(^|\s)`+regexp.QuoteMeta(n)+`\s`).ReplaceAllString(l, "$1")
				}
			}
		}
		keep = append(keep, l)
	}
	var b []string
	for _, l := range keep {
		// what is quoted, and what comes after plays, through and lib:, is
		// a plug-in's or a file's name, which may be a chain's word too
		said := inQuotes.ReplaceAllString(l, "")
		if bare := strings.TrimSpace(l); !strings.HasPrefix(bare, "#") {
			for _, after := range []string{" plays ", " through ", "lib:", "state ", "file ", "preset "} {
				if i := strings.Index(said, after); i >= 0 {
					said = said[:i]
				}
			}
		}
		if !namesOne(said, out) {
			b = append(b, l)
		}
	}
	return withoutOld(strings.Join(b, "\n"))
}

// namesOne reports whether a line has one of the names as a word.
func namesOne(l string, names map[string]bool) bool {
	for _, w := range oneName.FindAllString(l, -1) {
		if names[strings.TrimPrefix(w, "~")] {
			return true
		}
	}
	return false
}

// withoutOld takes out the fingerprints of library files that no line of
// the text names.
func withoutOld(text string) string {
	sf, err := Parse(strings.NewReader(text))
	if err != nil {
		return text
	}
	used := map[string]bool{}
	for _, u := range sf.Uses() {
		used[u] = true
	}
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "file "); ok {
			if i := strings.LastIndex(rest, " "); i > 0 && !used[strings.TrimSpace(rest[:i])] {
				continue
			}
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}
