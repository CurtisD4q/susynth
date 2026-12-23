package plan

import (
	"fmt"
	"slices"
	"strings"
)

// A plan changed a piece at a time. A piece is written as a plan is: lines
// under section, part and motif, or of the whole song. Each line takes the
// place of the one that says the same thing, or is added.

// Merge is text with piece in it. Lines of piece before any header are the
// part's called name, which is begun if the plan has none. "rhythm:" with
// nothing after it takes that line out. over are the lines that were
// changed though they were neither a guess nor made by a guess's writer:
// what the person asked for, that is. A line chance chose is not changed.
func Merge(text, name, piece string) (merged string, over []string, err error) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	kind := func(l string) (string, bool) { // the header l is, "" for none
		f := strings.Fields(l)
		if len(f) >= 2 && slices.Contains([]string{"section", "part", "motif"}, f[0]) {
			return f[0] + " " + strings.TrimSuffix(f[1], ":"), true
		}
		return "", false
	}
	key := func(l string) string {
		k, _, ok := strings.Cut(strings.TrimSpace(l), ":")
		if !ok || strings.HasPrefix(k, "#") {
			return ""
		}
		return strings.Join(strings.Fields(k), " ")
	}
	marked := func(l, mark string) bool {
		i := strings.LastIndex(l, "(")
		return i >= 0 && strings.HasPrefix(l[i:], "("+mark)
	}
	swap := func(i int, l string) error {
		if marked(lines[i], "rolled") {
			return fmt.Errorf("%q is chance's, and is played as it is", strings.TrimSpace(lines[i]))
		}
		if lines[i] != l && !marked(lines[i], "guess") && marked(l, "guess") {
			over = append(over, strings.TrimSpace(lines[i]))
		}
		lines[i] = l
		return nil
	}
	// span is the header's line and the line after its last
	span := func(head string) (int, int) {
		for i, l := range lines {
			if h, ok := kind(l); ok && h == head {
				e := i + 1
				for e < len(lines) {
					if _, ok := kind(lines[e]); ok {
						break
					}
					e++
				}
				for e > i+1 && (strings.TrimSpace(lines[e-1]) == "" || strings.HasPrefix(strings.TrimSpace(lines[e-1]), "#")) {
					e--
				}
				return i, e
			}
		}
		return -1, -1
	}
	in := "part " + name
	for _, l := range strings.Split(strings.ReplaceAll(piece, "\r", ""), "\n") {
		l = strings.TrimRight(l, " \t")
		if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		if strings.TrimSpace(l) == "song" { // what follows is of the whole song
			in = ""
			continue
		}
		if h, ok := kind(l); ok {
			in = h
			at, _ := span(h)
			whole := len(strings.Fields(l)) > 2
			switch {
			case at >= 0 && whole:
				if err := swap(at, l); err != nil {
					return "", nil, err
				}
			case at < 0 && strings.HasPrefix(h, "section ") && !whole:
				return "", nil, fmt.Errorf("there is no %s: begin it with how long it is, section NAME 8 bars", h)
			case at < 0:
				lines = append(lines, l)
			}
			continue
		}
		k := key(l)
		if k == "" {
			return "", nil, fmt.Errorf("%q is not a line of a plan: a line is NAME: what it is", strings.TrimSpace(l))
		}
		at, end := -1, 0
		if in == "" {
			for end < len(lines) {
				if _, ok := kind(lines[end]); ok {
					break
				}
				end++
			}
			for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
				end--
			}
			l = strings.TrimSpace(l)
		} else {
			if at, end = span(in); at < 0 {
				lines = append(lines, in)
				at, end = len(lines)-1, len(lines)
			}
			l = "  " + strings.TrimSpace(l)
		}
		old := -1
		for i := at + 1; i < end; i++ {
			if key(lines[i]) == k {
				old = i
			}
		}
		_, says, _ := strings.Cut(l, ":")
		switch gone := strings.TrimSpace(says) == ""; {
		case old >= 0 && gone:
			if err := swap(old, ""); err != nil {
				return "", nil, err
			}
			lines = slices.Delete(lines, old, old+1)
		case old >= 0:
			if err := swap(old, l); err != nil {
				return "", nil, err
			}
		case !gone:
			lines = slices.Insert(lines, end, l)
		}
	}
	return strings.Join(lines, "\n") + "\n", over, nil
}
