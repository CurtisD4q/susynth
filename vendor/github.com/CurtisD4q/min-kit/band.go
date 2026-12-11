package mint

import (
	"strconv"
	"strings"

	"github.com/CurtisD4q/min-kit/term"
)

// The banded frame (App.Banded).
//
//	 code  band.rb · line 16 of 26           tracks  5 playing · 1 muted
//	 1 # a plug-in pad                     │ 1 drums  █████▏ 100%
//	 2 use_bpm 120                         │▸2 keys   ███▉·· 100%
//	 …
//	 play  band •  ▶ 120 bpm  bar 6                        audio: pipewire
//	✓ ran lines 20–26
//
// Nothing is above the page: its first row is its panes' headings. A
// heading is a band, one row: the pane's name on the key colour, then
// its info, all in bold, with no rule under it. Panes side by side have a
// line between them. The chosen row is marked and not shaded, so the
// bands are the only blocks of colour. At the bottom a band says where
// the person is and what is going on: the page's name, Context and the
// Lead badges from the left, the other badges at the right; the last row
// is for messages (a toast, work in progress, the filter being typed) and,
// unless they are hidden, the keys.

// banded is App.Banded.
var banded bool

// bandSel is the palette's SelBg while a banded screen is drawn with the
// chosen row unshaded: the band falls back to it.
var bandSel string

// bandBg is the background of a band.
func bandBg() string {
	if C.Band != "" {
		return C.Band
	}
	if bandSel != "" {
		return bandSel
	}
	return C.SelBg
}

// bandKey is how a band's keyword is drawn: on the key colour, or where
// the palette has none (16 colours, no colour) the accent reversed.
func bandKey() string {
	if C.BandKey != "" && C.BandInk != "" {
		return C.BandKey + C.BandInk + C.Bold
	}
	return C.Accent + C.Bold + term.Esc + "[7m"
}

// bandRule is the colour of a line in the band's grey: the band's
// background as ink, or, where it has none to give, the muted colour.
func bandRule() string {
	bg := bandBg()
	if strings.Contains(bg, "[48;") {
		return strings.Replace(bg, "[48;", "[38;", 1)
	}
	// 16 colours: a background of 40-47 or 100-107 is the ink 10 less
	if n, ok := sgrNumber(bg); ok && (n >= 40 && n <= 47 || n >= 100 && n <= 107) {
		return term.Esc + "[" + strconv.Itoa(n-10) + "m"
	}
	return C.Muted
}

// sgrNumber is the number in an SGR sequence of one, such as ESC[100m.
func sgrNumber(s string) (int, bool) {
	s, ok := strings.CutPrefix(s, term.Esc+"[")
	if !ok {
		return 0, false
	}
	s, ok = strings.CutSuffix(s, "m")
	if !ok || s == "" {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// paintKeysBand is a dialog's bottom in the banded frame: a band with its
// keys in it, at the left, joined by dots.
func paintKeysBand(cv *canvas, row, left, right int, keys string) {
	room := right - left + 1
	if room < 1 {
		return
	}
	bg := bandBg()
	cv.put(row, left, bg+strings.Repeat(" ", room)+term.Reset)
	if keys = keysText(keys); keys != "" && room > 4 {
		cv.put(row, left+1, bg+C.Muted+C.Bold+Truncate(keys, room-2)+term.Reset)
	}
}

// paintBand draws a heading's band on row from left to right: the name
// on the key colour when key (the focused pane, or every pane of a screen
// that takes its own keys), then the info, and the tag at the right.
func paintBand(cv *canvas, row, left, right int, l boxLabel, key bool) {
	room := right - left + 1
	if room < 1 {
		return
	}
	bg := bandBg()
	cv.put(row, left, bg+strings.Repeat(" ", room)+term.Reset)
	title, info, tag := CleanLine(l.title), CleanLine(l.info), CleanLine(l.tag)
	if title == "" {
		return
	}
	title = Truncate(title, max(1, room-2))
	x := left
	if key {
		cv.put(row, x, bandKey()+" "+title+" "+term.Reset)
	} else {
		cv.put(row, x, bg+C.Accent+C.Bold+" "+title+" "+term.Reset)
	}
	x += VLen(title) + 2
	rest := right - x + 1
	if tag != "" && VLen(tag)+3 <= rest {
		cv.put(row, right-VLen(tag), bg+C.Muted+C.Bold+tag+term.Reset)
		rest -= VLen(tag) + 2
	}
	if info != "" && rest > 3 {
		cv.put(row, x+1, bg+C.Text+C.Bold+Truncate(bandFit(info, rest-2), rest-2)+term.Reset)
	}
}

// bandFit is info with its last parts dropped until it fits in room
// cells: a band says several things parted by " · ", and a whole thing
// left out reads better than one cut short. The first part always stays
// (the caller cuts that one if it must).
func bandFit(info string, room int) string {
	const sep = " · "
	for VLen(info) > room {
		i := strings.LastIndex(info, sep)
		if i < 0 {
			break
		}
		info = info[:i]
	}
	return info
}

// bandBadge is a badge in the bottom band: its words in the colour of
// what they say, bold, with no dot.
func bandBadge(b Badge, short bool) (string, int) {
	text := CleanLine(b.Text)
	if short && b.Short != "" {
		text = CleanLine(b.Short)
	}
	col := C.Text
	switch b.Kind {
	case BadgeOK:
		col = C.On
	case BadgeWarn:
		col = C.Amber
	case BadgeError:
		col = errColour()
	case BadgeIdle:
		col = C.Muted
	}
	return col + C.Bold + text, VLen(text)
}

// bandFoot draws the bottom band on row h-1 and the message row on h.
//
// The band gives way a part at a time as the screen narrows: Context
// goes first, then the badges say their Short words, then the badges at
// the right go from the last, then the Lead ones from the last. The
// page's name stays.
func (ss *screenSession) bandFoot(cv *canvas, h, w int, hints string, status []Badge, line string) {
	s := ss.screen
	left, right := 2, w-1
	room := right - left + 1
	if room < 4 {
		return
	}
	bg := bandBg()
	cv.put(h-1, left, bg+strings.Repeat(" ", room)+term.Reset)
	cv.put(h, left, strings.Repeat(" ", room))
	title := Truncate(CleanLine(s.Title), max(1, room-2))
	ctx := ""
	f := s.Context
	if f == nil {
		f = s.appContext
	}
	if f != nil {
		protect(func() { ctx = f() })
		ctx = CleanLine(ctx)
	}
	var lead, rest []Badge
	for _, b := range status {
		if b.Lead {
			lead = append(lead, b)
		} else {
			rest = append(rest, b)
		}
	}
	const gap = 2
	short := false
	width := func() int {
		n := VLen(title) + 2
		if ctx != "" {
			n += 1 + VLen(ctx)
		}
		for _, b := range lead {
			_, bw := bandBadge(b, short)
			n += gap + bw
		}
		for _, b := range rest {
			_, bw := bandBadge(b, short)
			n += gap + bw
		}
		if len(rest) > 0 {
			n += 2 // the right-hand badges stand apart, and a column in
		}
		return n
	}
	if width() > room {
		ctx = ""
	}
	if width() > room {
		short = true
	}
	for width() > room && len(rest) > 0 {
		rest = rest[:len(rest)-1]
	}
	for width() > room && len(lead) > 0 {
		lead = lead[:len(lead)-1]
	}
	x := left
	cv.put(h-1, x, bandKey()+" "+title+" "+term.Reset)
	x += VLen(title) + 2
	if ctx != "" {
		cv.put(h-1, x+1, bg+C.Text+C.Bold+ctx+term.Reset)
		x += 1 + VLen(ctx)
	}
	for i, b := range lead {
		text, bw := bandBadge(b, short)
		g := gap
		if i == 0 && ctx == "" {
			g = 1 // straight after the page's name, as Context is
		}
		cv.put(h-1, x+g, bg+text+term.Reset)
		x += g + bw
	}
	rx := right
	for i := len(rest) - 1; i >= 0; i-- {
		text, bw := bandBadge(rest[i], short)
		rx -= bw
		cv.put(h-1, rx, bg+text+term.Reset)
		rx -= gap
	}
	// the message row: what is being typed, a toast, work in progress, or
	// the keys
	msgRoom := max(1, room-1)
	switch msg, kind, hasToast := activeToast(); {
	case line != "":
		cv.put(h, left, line)
	case hasToast:
		gc, g := toastParts(msg, kind)
		cv.put(h, left, gc+g+term.Reset+" "+C.Text+Truncate(msg, max(1, msgRoom-2))+term.Reset)
	default:
		if msg, spin, ok := currentActivity(); ok {
			cv.put(h, left, C.Accent+spin+term.Reset+" "+C.Muted+Truncate(msg, max(1, msgRoom-2))+term.Reset)
		} else if !hideKeys && hints != "" {
			cv.put(h, left, accentHints(fitHints(hints, msgRoom)))
		}
	}
}
