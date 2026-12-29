package paths

import "strings"

// noBreak are the spaces that a web page or a word processor puts where a line is not to be
// broken, and that a keyboard gives for a space with a key held. No language takes them for one.
var noBreak = strings.NewReplacer("\u00a0", " ", "\u202f", " ")

// SetText is a file's text, or one that is pasted, as every command and the editor read it: each line ends in \n,
// whichever way it did, a byte order mark at its start is gone, and a no-break space is a space, but
// in quotes, where it may be meant. A character stays one character, so columns are as in the file. Text that
// has none of these is given back as it is.
func SetText(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	if strings.Contains(s, "\r") {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}
	if !strings.ContainsAny(s, "\u00a0\u202f") {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.ContainsAny(l, "\u00a0\u202f") {
			lines[i] = spaced(l)
		}
	}
	return strings.Join(lines, "\n")
}

// spaced is a line with its no-break spaces as spaces, but for those in quotes that are closed on it.
func spaced(l string) string {
	var out strings.Builder
	from := 0 // what is before it is written
	for i := 0; i < len(l); i++ {
		if !strings.ContainsRune("\"'`", rune(l[i])) || i > 0 && word(l[i-1]) { // the one in don't opens nothing
			continue
		}
		end := closing(l, i)
		if end < 0 {
			continue
		}
		out.WriteString(noBreak.Replace(l[from:i]))
		out.WriteString(l[i : end+1])
		from, i = end+1, end
	}
	out.WriteString(noBreak.Replace(l[from:]))
	return out.String()
}

// closing is where the quote that opens at i is closed, or -1.
func closing(l string, i int) int {
	for j := i + 1; j < len(l); j++ {
		switch l[j] {
		case '\\':
			j++
		case l[i]:
			return j
		}
	}
	return -1
}

func word(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '\\'
}
