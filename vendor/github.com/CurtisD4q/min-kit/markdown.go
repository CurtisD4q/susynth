package mint

import (
	"strings"
)

// Rich text, from Markdown.
//
// Markdown lays a Markdown text out as styled lines for a width: headings,
// paragraphs wrapped to fit, bullet and numbered lists, quotes, code
// blocks and rules, with **strong**, *emphasis*, `code` and [links](to)
// inside lines. It is for the text a program shows a person: help, notes,
// a report. ViewMarkdown is that text as a screen to scroll, with n and p
// stepping between headings.
//
// It covers the Markdown people write by hand, not all of it: no tables,
// no HTML, no nested emphasis. What it does not know is shown as it is.

// ViewMarkdown is text, as Markdown, on a full screen to read: ↑↓ and the
// page keys scroll, n and p go to the next and previous heading.
func ViewMarkdown(title, text string) *Screen {
	return ViewStyled(ViewStyledOpts{Title: title, Lines: func(width int) []StyledLine {
		return Markdown(text, width)
	}})
}

// Markdown lays text out as styled lines at most width cells wide.
func Markdown(text string, width int) []StyledLine {
	if width < 8 {
		width = 8
	}
	var out []StyledLine
	blank := func() {
		if n := len(out); n > 0 && len(out[n-1].Segs) > 0 {
			out = append(out, StyledLine{})
		}
	}
	var para []string
	flush := func() {
		if len(para) == 0 {
			return
		}
		out = append(out, wrapSegs(inlineSegs(strings.Join(para, " "), RoleText), width, "", "")...)
		para = nil
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " \t")
		trim := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~"):
			flush()
			fence := trim[:3]
			blank()
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence); i++ {
				out = append(out, StyledLine{Segs: []Seg{{Text: "  " + strings.ReplaceAll(lines[i], "\t", "    "), Role: RoleCode}}})
			}
			blank()
		case trim == "":
			flush()
			blank()
		case isRule(trim):
			flush()
			blank()
			out = append(out, StyledLine{Segs: []Seg{{Text: strings.Repeat("─", width), Role: RoleMuted}}})
			blank()
		case headingLevel(trim) > 0:
			flush()
			blank()
			level := headingLevel(trim)
			title := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(trim[level:]), "#"))
			for _, l := range wrapSegs(inlineSegs(title, RoleAccent), width, "", "") {
				l.Anchor = true
				out = append(out, l)
			}
			if level == 1 {
				out = append(out, StyledLine{Segs: []Seg{{Text: strings.Repeat("═", min(width, VLen(title))), Role: RoleAccent}}})
			}
			blank()
		case strings.HasPrefix(trim, ">"):
			flush()
			body := strings.TrimSpace(strings.TrimPrefix(trim, ">"))
			out = append(out, wrapSegs(inlineSegs(body, RoleMuted), width, "│ ", "│ ")...)
		default:
			if first, rest, ok := listItem(line); ok {
				flush()
				// lines that follow, indented, belong to the item
				for i+1 < len(lines) && strings.HasPrefix(lines[i+1], "  ") && strings.TrimSpace(lines[i+1]) != "" {
					if _, _, isItem := listItem(lines[i+1]); isItem {
						break
					}
					i++
					rest += " " + strings.TrimSpace(lines[i])
				}
				out = append(out, wrapSegs(inlineSegs(rest, RoleText), width, first, strings.Repeat(" ", VLen(first)))...)
				continue
			}
			para = append(para, trim)
		}
	}
	flush()
	for len(out) > 0 && len(out[len(out)-1].Segs) == 0 {
		out = out[:len(out)-1]
	}
	return out
}

func isRule(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	return strings.Trim(strings.ReplaceAll(s, " ", ""), string(c)) == ""
}

// headingLevel is how many # start s, when it is a heading (1 to 6).
func headingLevel(s string) int {
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n >= len(s) || s[n] != ' ' {
		return 0
	}
	return n
}

// listItem splits a list line into what starts it, as shown ("  • ",
// "  2. "), and its text.
func listItem(line string) (first, rest string, ok bool) {
	indent := len(line) - len(strings.TrimLeft(line, " "))
	s := line[indent:]
	pad := strings.Repeat(" ", 2+indent)
	if len(s) > 2 && (s[0] == '-' || s[0] == '*' || s[0] == '+') && s[1] == ' ' {
		return pad + "• ", strings.TrimSpace(s[2:]), true
	}
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	if n > 0 && n < 4 && n+1 < len(s) && (s[n] == '.' || s[n] == ')') && s[n+1] == ' ' {
		return pad + s[:n] + ". ", strings.TrimSpace(s[n+2:]), true
	}
	return "", "", false
}

// inlineSegs splits a line into runs: plain (in base), **strong**,
// *emphasis* or _emphasis_, `code`, and [text](link) shown as the text
// with the link after it.
func inlineSegs(s string, base Role) []Seg {
	var segs []Seg
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			segs = append(segs, Seg{Text: plain.String(), Role: base})
			plain.Reset()
		}
	}
	strong := RoleStrong
	if base != RoleText {
		strong = base // a heading or a quote keeps its own look
	}
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case rest[0] == '\\' && len(rest) > 1 && strings.ContainsRune("\\`*_[]()#", rune(rest[1])):
			plain.WriteByte(rest[1])
			i += 2
		case rest[0] == '`':
			if end := strings.IndexByte(rest[1:], '`'); end > 0 {
				flush()
				segs = append(segs, Seg{Text: rest[1 : 1+end], Role: RoleCode})
				i += end + 2
				continue
			}
			plain.WriteByte('`')
			i++
		case strings.HasPrefix(rest, "**") || strings.HasPrefix(rest, "__"):
			if end := strings.Index(rest[2:], rest[:2]); end > 0 {
				flush()
				segs = append(segs, Seg{Text: rest[2 : 2+end], Role: strong})
				i += end + 4
				continue
			}
			plain.WriteString(rest[:2])
			i += 2
		case (rest[0] == '*' || rest[0] == '_') && len(rest) > 2 && rest[1] != ' ' && wordStart(s, i):
			if end := strings.IndexByte(rest[1:], rest[0]); end > 0 && rest[end] != ' ' {
				flush()
				role := RoleEmph
				if base != RoleText {
					role = base
				}
				segs = append(segs, Seg{Text: rest[1 : 1+end], Role: role})
				i += end + 2
				continue
			}
			plain.WriteByte(rest[0])
			i++
		case rest[0] == '[':
			if close := strings.Index(rest, "]("); close > 0 {
				if end := strings.IndexByte(rest[close+2:], ')'); end >= 0 {
					flush()
					label, link := rest[1:close], rest[close+2:close+2+end]
					segs = append(segs, Seg{Text: label, Role: RoleLink})
					if link != "" && link != label {
						segs = append(segs, Seg{Text: " (" + link + ")", Role: RoleMuted})
					}
					i += close + 2 + end + 1
					continue
				}
			}
			plain.WriteByte('[')
			i++
		default:
			plain.WriteByte(rest[0])
			i++
		}
	}
	flush()
	return segs
}

// wordStart reports whether position i of s starts a word: an underscore
// or star inside a word (snake_case, 2*3) is not emphasis.
func wordStart(s string, i int) bool {
	if i == 0 {
		return true
	}
	c := s[i-1]
	return c == ' ' || c == '(' || c == '"' || c == '\''
}

// wrapSegs breaks segs into lines of at most width cells at spaces,
// keeping each run's role. The first line starts with first and the rest
// with next (a list's bullet and the indent under it).
func wrapSegs(segs []Seg, width int, first, next string) []StyledLine {
	// A piece is a run of one role with no space in it. space says a space
	// came before it; without one it carries on the word before (the "."
	// after a strong word), and a line is never broken there.
	type piece struct {
		text  string
		role  Role
		space bool
	}
	var pieces []piece
	pending := false
	for _, sg := range segs {
		for j, p := range strings.Split(sg.Text, " ") {
			if j > 0 {
				pending = true
			}
			if p == "" {
				continue
			}
			pieces = append(pieces, piece{p, sg.Role, pending && len(pieces) > 0})
			pending = false
		}
	}
	var lines []StyledLine
	var cur StyledLine
	used, onLine := 0, 0
	start := func(prefix string) {
		cur = StyledLine{}
		if prefix != "" {
			cur.Segs = append(cur.Segs, Seg{Text: prefix, Role: RoleMuted})
		}
		used, onLine = VLen(prefix), 0
	}
	start(first)
	for i, pc := range pieces {
		// the whole word: this piece and those joined to it
		word := VLen(pc.text)
		for j := i + 1; j < len(pieces) && !pieces[j].space; j++ {
			word += VLen(pieces[j].text)
		}
		text := pc.text
		if pc.space && onLine > 0 {
			if used+1+word > width {
				lines = append(lines, cur)
				start(next)
			} else {
				text = " " + text
			}
		}
		if k := len(cur.Segs) - 1; onLine > 0 && cur.Segs[k].Role == pc.role {
			cur.Segs[k].Text += text
		} else {
			cur.Segs = append(cur.Segs, Seg{Text: text, Role: pc.role})
		}
		used += VLen(text)
		onLine++
	}
	return append(lines, cur)
}
