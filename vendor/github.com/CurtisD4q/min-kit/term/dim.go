package term

import (
	"strings"
	"sync"

	"github.com/CurtisD4q/min-base/util"
)

// Dimming when the terminal loses focus.
//
// Mint turns on focus reporting (mode 1004) where the terminal has it.
// When the window, or the tmux pane, the app is in loses focus, the last
// frame is drawn again faint (SGR 2), so the app you are typing in stands
// out from the ones you are not. When focus comes back, or any key
// arrives, the frame is drawn as it was. Nothing is laid out again: the
// frame is the one already on screen, so this costs one write.
//
// Set MIN_DIM_UNFOCUSED=0 to keep apps bright when unfocused.

var lastFrame struct {
	sync.Mutex
	s string // the last frame painted, before dimming
}

// dimWanted reports whether an unfocused app is drawn faint.
func dimWanted() bool {
	return rt.profile.FocusEvents && util.Getenv("MIN_DIM_UNFOCUSED") != "0"
}

// ShowFrame writes a frame, faint when the terminal has lost focus, and
// keeps it to draw again when focus changes.
func ShowFrame(frame string) {
	frameSeq++
	lastFrame.Lock()
	lastFrame.s = frame
	lastFrame.Unlock()
	if !rt.focused.Load() && dimWanted() {
		frame = DimFrame(frame)
	}
	WriteFrame(rt.wrapFrame(frame))
}

// setFocused records a focus change and draws the last frame again in its
// new look.
func setFocused(focused bool) {
	if rt.focused.Swap(focused) == focused {
		return
	}
	if hooks.Focus != nil {
		hooks.Focus(focused)
	}
	if !screenActive || !dimWanted() {
		return
	}
	lastFrame.Lock()
	frame := lastFrame.s
	lastFrame.Unlock()
	if frame == "" {
		return
	}
	if !focused {
		frame = DimFrame(frame)
	}
	frameSeq++
	WriteFrame(rt.wrapFrame(frame))
}

// DimFrame is frame drawn faint. Faint is set after every cursor move and
// again after every colour sequence that would end it (a reset, or 22,
// "normal intensity"), so the whole frame stays faint whatever colours it
// uses. Colours themselves are kept.
func DimFrame(frame string) string {
	const faint = "\x1b[2m"
	var b strings.Builder
	b.Grow(len(frame) + len(frame)/8)
	b.WriteString(faint)
	for i := 0; i < len(frame); {
		if frame[i] != 0x1b || i+1 >= len(frame) || frame[i+1] != '[' {
			if frame[i] == 0x1b {
				n := EscLen(frame[i:])
				b.WriteString(frame[i : i+n])
				i += n
				continue
			}
			b.WriteByte(frame[i])
			i++
			continue
		}
		n := EscLen(frame[i:])
		seq := frame[i : i+n]
		b.WriteString(seq)
		i += n
		final := seq[len(seq)-1]
		switch {
		case final == 'H' || final == 'J':
			b.WriteString(faint)
		case final == 'm' && endsFaint(seq[2:len(seq)-1]):
			b.WriteString(faint)
		}
	}
	return b.String()
}

// endsFaint reports whether SGR parameters turn faint off: a reset (empty
// or 0) or normal intensity (22).
func endsFaint(params string) bool {
	if params == "" {
		return true
	}
	for _, p := range strings.Split(params, ";") {
		if p == "0" || p == "22" || p == "" {
			return true
		}
	}
	return false
}

// WriteFrame sends a frame to the terminal; tests replace it.
var WriteFrame = Out

// EscLen is the length of the escape sequence at the start of s.
func EscLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		for j := 2; j < len(s); j++ {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j + 1
			}
		}
		return len(s)
	case ']':
		for j := 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	}
	return 2
}
