package mint

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/CurtisD4q/min-base/util"
	"github.com/CurtisD4q/min-kit/term"
)

// Reading a Mint program without seeing its screen.
//
// Two things, for a screen reader, a braille display or a magnifier that
// follows the cursor:
//
//   - With MIN_ACCESSIBLE=1 the terminal's own cursor is shown, at the
//     start of the row that is selected, on every screen and in every
//     list. Mint otherwise hides it and marks the row with colour and a
//     ▸, which such tools do not follow. Motion reports for hover are not
//     asked for, so the screen changes only when a key is pressed.
//   - PROGRAM --screen NAME --text prints that screen as plain text, a
//     line for each row of it, and exits: to read a page top to bottom, or
//     to keep or compare it.
//
// This is a start, not a full account of what such tools need.

// accessible reports whether MIN_ACCESSIBLE is on.
func accessible() bool {
	v := util.Getenv("MIN_ACCESSIBLE")
	return v != "" && v != "0"
}

// accCursor is where the selected row was last drawn, for the terminal's
// cursor in accessible mode. begin clears it for each frame.
var accCursor struct{ row, col int }

// noteSelected records that row r of cv is the selected one.
func noteSelected(cv *canvas, r int) {
	accCursor.row, accCursor.col = cv.absRow(r), cv.absCol(3)
}

// frameTail is what ends a frame: the cursor hidden and home, or, in
// accessible mode, shown on the selected row.
func frameTail() string {
	if accessible() && accCursor.row > 0 {
		return term.MoveTo(accCursor.row, accCursor.col) + term.Esc + "?25h"
	}
	return term.Esc + "H"
}

// PlainText is a frame as the text a person would read on the screen: h
// lines of at most w characters, without colours, the spaces at each
// line's end left off. It is what --text prints.
func PlainText(frame string, h, w int) []string {
	grid := make([][]rune, h)
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", w))
	}
	r, c := 1, 1
	for i := 0; i < len(frame); {
		b := frame[i]
		switch {
		case b == 0x1b && i+1 < len(frame) && frame[i+1] == '[':
			j := i + 2
			for j < len(frame) && !((frame[j] >= 'A' && frame[j] <= 'Z') || (frame[j] >= 'a' && frame[j] <= 'z')) {
				j++
			}
			if j < len(frame) && (frame[j] == 'H' || frame[j] == 'f') {
				r, c = 1, 1
				fmt.Sscanf(frame[i+2:j], "%d;%d", &r, &c)
			}
			i = min(j+1, len(frame))
		case b == 0x1b && i+1 < len(frame) && frame[i+1] == ']':
			// an OSC sequence (a link): up to BEL or ESC \
			j := i + 2
			for j < len(frame) && frame[j] != 0x07 && !(frame[j] == 0x1b && j+1 < len(frame) && frame[j+1] == '\\') {
				j++
			}
			if j < len(frame) && frame[j] == 0x1b {
				j++
			}
			i = min(j+1, len(frame))
		case b == 0x1b:
			i += 2
		case b == '\n':
			r, c = r+1, 1
			i++
		case b == '\r':
			c = 1
			i++
		default:
			ch, n := utf8.DecodeRuneInString(frame[i:])
			i += n
			if ch < 32 {
				continue
			}
			wide := VLen(string(ch))
			if wide == 0 {
				continue
			}
			if r >= 1 && r <= h && c >= 1 && c <= w {
				grid[r-1][c-1] = ch
				if wide == 2 && c < w {
					grid[r-1][c] = 0 // the second half of a wide character
				}
			}
			c += wide
		}
	}
	out := make([]string, h)
	for i, row := range grid {
		out[i] = strings.TrimRight(strings.ReplaceAll(string(row), "\x00", ""), " ")
	}
	return out
}

// printText prints home item item as plain text, as --text asks.
func (a *App) printText(item int) {
	h, w := 50, 100
	if isInteractive() {
		if th, tw := term.TermSize(); tw >= 48 && th >= 12 {
			w = tw
		}
	}
	lines := PlainText(a.FrameText(item, h, w), h, w)
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	// Leave the blank lines at the top out, and runs of them inside.
	blank := true
	for _, l := range lines {
		if l == "" {
			if !blank {
				fmt.Println()
			}
			blank = true
			continue
		}
		blank = false
		fmt.Println(l)
	}
}
