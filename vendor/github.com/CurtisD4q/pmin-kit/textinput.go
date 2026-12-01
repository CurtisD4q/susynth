package mint

import (
	"github.com/CurtisD4q/pmin-base/util"
	"github.com/CurtisD4q/pmin-kit/term"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ── baseRuntime LineBuffer Engine (Unicode + Cursor Movement + Paste) ────────

// lineBuffer manages a single-line Unicode text editor with grapheme-cluster
// cursor movement, horizontal viewport scrolling, word/line deletion, and
// bracketed paste insertion.
type lineBuffer struct {
	clusters []string // grapheme clusters
	cursor   int      // index in [0..len(clusters)]
}

func newLineBuffer(initial string) *lineBuffer {
	c := util.Chars(initial)
	return &lineBuffer{
		clusters: c,
		cursor:   len(c),
	}
}

func (lb *lineBuffer) setString(s string) {
	lb.clusters = util.Chars(s)
	lb.cursor = len(lb.clusters)
}

func (lb *lineBuffer) String() string {
	return strings.Join(lb.clusters, "")
}

func (lb *lineBuffer) insertText(s string) {
	// Strip control newlines/tabs inside single-line inputs while keeping all printable Unicode.
	var clean strings.Builder
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' {
			clean.WriteByte(' ')
		} else if r >= 32 && r != 0x7f {
			clean.WriteRune(r)
		}
	}
	// Pasted text can hold anything: also drop C1 controls and the bidi
	// controls that would reorder what is shown (see CleanLine).
	added := util.Chars(CleanLine(clean.String()))
	if len(added) == 0 {
		return
	}
	next := make([]string, 0, len(lb.clusters)+len(added))
	next = append(next, lb.clusters[:lb.cursor]...)
	next = append(next, added...)
	next = append(next, lb.clusters[lb.cursor:]...)
	lb.clusters = next
	lb.cursor += len(added)
}

func (lb *lineBuffer) handleKey(k *term.Key) (handled bool) {
	if k == nil {
		return false
	}
	if k.Pasted() != "" {
		lb.insertText(k.Pasted())
		return true
	}
	switch k.Name {
	case "left", "\x02":
		if lb.cursor > 0 {
			lb.cursor--
		}
		return true
	case "right", "\x06":
		if lb.cursor < len(lb.clusters) {
			lb.cursor++
		}
		return true
	case "home", "\x01":
		lb.cursor = 0
		return true
	case "end", "\x05":
		lb.cursor = len(lb.clusters)
		return true
	case "\x7f", "\x08": // Backspace
		if lb.cursor > 0 {
			lb.clusters = append(lb.clusters[:lb.cursor-1], lb.clusters[lb.cursor:]...)
			lb.cursor--
		}
		return true
	case "delete", "\x04": // Delete forward
		if lb.cursor < len(lb.clusters) {
			lb.clusters = append(lb.clusters[:lb.cursor], lb.clusters[lb.cursor+1:]...)
		}
		return true
	case "\x15": // Ctrl+U: clear to start of line
		if lb.cursor > 0 {
			lb.clusters = lb.clusters[lb.cursor:]
			lb.cursor = 0
		}
		return true
	case "\x0b": // Ctrl+K: clear to end of line
		if lb.cursor < len(lb.clusters) {
			lb.clusters = lb.clusters[:lb.cursor]
		}
		return true
	case "\x17": // Ctrl+W: delete previous word
		if lb.cursor > 0 {
			i := lb.cursor
			for i > 0 && strings.TrimSpace(lb.clusters[i-1]) == "" {
				i--
			}
			for i > 0 && strings.TrimSpace(lb.clusters[i-1]) != "" {
				i--
			}
			lb.clusters = append(lb.clusters[:i], lb.clusters[lb.cursor:]...)
			lb.cursor = i
		}
		return true
	}
	if k.IsText() {
		lb.insertText(k.Name)
		return true
	}
	return false
}

// renderViewport renders the line buffer within maxCols terminal cells, keeping
// the cursor visible and drawing a highlighted cursor block at the active position.
func (lb *lineBuffer) renderViewport(maxCols int, mask string) string {
	if maxCols < 2 {
		maxCols = 2
	}
	n := len(lb.clusters)
	display := make([]string, n)
	widths := make([]int, n)
	for i, c := range lb.clusters {
		if mask != "" {
			display[i] = mask
			widths[i] = 1
		} else {
			display[i] = c
			w := VLen(c)
			if w <= 0 {
				w = 1
			}
			widths[i] = w
		}
	}

	// Compute horizontal scroll window [start..end) so lb.cursor is always visible.
	budget := maxCols - 1 // reserve 1 cell when cursor is at end-of-line
	start := 0
	if lb.cursor > 0 {
		cols := 0
		for i := lb.cursor - 1; i >= 0; i-- {
			if cols+widths[i] > budget-1 {
				start = i + 1
				break
			}
			cols += widths[i]
		}
	}

	var b strings.Builder
	used := 0
	for i := start; i < n; i++ {
		if used+widths[i] > maxCols {
			break
		}
		if i == lb.cursor {
			b.WriteString(C.Accent + C.Bold + "▏" + term.Reset + C.SelBg + C.Bright + display[i])
		} else {
			b.WriteString(display[i])
		}
		used += widths[i]
	}
	if lb.cursor >= n {
		b.WriteString(C.Accent + "▏" + term.Reset)
	} else {
		b.WriteString(term.Reset)
	}
	return b.String()
}

// ── baseRuntime VirtualList Engine (100k+ items, zero-alloc containsFold) ────

// containsFold performs zero-allocation Unicode case-insensitive substring matching.
func containsFold(haystack, needle string) bool {
	if needle == "" {
		return true
	}
	if len(needle) > len(haystack) {
		return false
	}
	firstRune, firstLen := utf8.DecodeRuneInString(needle)
	restNeedle := needle[firstLen:]
	for i := 0; i < len(haystack); {
		r, w := utf8.DecodeRuneInString(haystack[i:])
		if runesEqualFold(r, firstRune) {
			if hasPrefixFold(haystack[i+w:], restNeedle) {
				return true
			}
		}
		i += w
	}
	return false
}

func hasPrefixFold(s, prefix string) bool {
	for len(prefix) > 0 {
		if len(s) == 0 {
			return false
		}
		sr, sw := utf8.DecodeRuneInString(s)
		pr, pw := utf8.DecodeRuneInString(prefix)
		if !runesEqualFold(sr, pr) {
			return false
		}
		s = s[sw:]
		prefix = prefix[pw:]
	}
	return true
}

func runesEqualFold(a, b rune) bool {
	if a == b {
		return true
	}
	if a < utf8.RuneSelf && b < utf8.RuneSelf {
		if 'A' <= a && a <= 'Z' {
			a += 'a' - 'A'
		}
		if 'A' <= b && b <= 'Z' {
			b += 'a' - 'A'
		}
		return a == b
	}
	return unicode.SimpleFold(a) == b || unicode.ToLower(a) == unicode.ToLower(b)
}

// virtualList manages a filtered viewport over 100k+ Choices with
// incremental narrowing when the query extends the previous query.
type virtualList struct {
	all         []Choice
	filteredIdx []int
	lastQuery   string
	selectedSet map[string]bool
}

func newVirtualList(items []Choice, preselected []string) *virtualList {
	idx := make([]int, len(items))
	for i := range items {
		idx[i] = i
	}
	sel := map[string]bool{}
	for _, v := range preselected {
		if v != "" {
			sel[v] = true
		}
	}
	return &virtualList{
		all:         items,
		filteredIdx: idx,
		selectedSet: sel,
	}
}

func (vl *virtualList) filter(query string) {
	if query == vl.lastQuery {
		return
	}
	if query == "" {
		idx := make([]int, len(vl.all))
		for i := range vl.all {
			idx[i] = i
		}
		vl.filteredIdx = idx
		vl.lastQuery = ""
		return
	}
	// Incremental narrowing: if the new query extends lastQuery, only scan the
	// already-matched index slice instead of all 100k+ items.
	if vl.lastQuery != "" && strings.HasPrefix(query, vl.lastQuery) {
		next := make([]int, 0, len(vl.filteredIdx))
		for _, i := range vl.filteredIdx {
			it := vl.all[i]
			if containsFold(it.Label, query) || containsFold(it.Value, query) {
				next = append(next, i)
			}
		}
		vl.filteredIdx = next
		vl.lastQuery = query
		return
	}
	next := make([]int, 0, len(vl.all)/2+1)
	for i, it := range vl.all {
		if containsFold(it.Label, query) || containsFold(it.Value, query) {
			next = append(next, i)
		}
	}
	vl.filteredIdx = next
	vl.lastQuery = query
}

func (vl *virtualList) count() int {
	return len(vl.filteredIdx)
}

func (vl *virtualList) itemAt(pos int) Choice {
	if pos < 0 || pos >= len(vl.filteredIdx) {
		return Choice{}
	}
	return vl.all[vl.filteredIdx[pos]]
}

func (vl *virtualList) toggleAt(pos int) {
	if pos < 0 || pos >= len(vl.filteredIdx) {
		return
	}
	it := vl.all[vl.filteredIdx[pos]]
	val := it.Value
	if val == "" {
		val = it.Label
	}
	if vl.selectedSet[val] {
		delete(vl.selectedSet, val)
	} else {
		vl.selectedSet[val] = true
	}
}

func (vl *virtualList) hasSelected() bool {
	return len(vl.selectedSet) > 0
}

func (vl *virtualList) selectedValues() []string {
	var out []string
	for _, it := range vl.all {
		v := it.Value
		if v == "" {
			v = it.Label
		}
		if vl.selectedSet[v] {
			out = append(out, v)
		}
	}
	return out
}
