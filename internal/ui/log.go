package ui

import (
	"fmt"
	"strings"
	"time"
)

// sidePane is what the right-hand pane shows on the Play page.
type sidePane int

const (
	sideTracks sidePane = iota
	sideRoll
	sideLog
	sideMixer
	sideSounds
	sidePlugins
	sideArrange
	sideAutomation
	sideDevice
	sideChain
	sideSong
	sideSample
)

// logLine is one session entry. It stays until susynth quits.
type logLine struct {
	At   time.Time
	Kind string // "err", "log", "info"
	Text string
	Line int              // 1-based source line, 0 if none
	rows map[int][]string // Text in rows, by their columns (in)
	// of what is said again and again, how often it was, and when last (saidAgain)
	times int
	last  time.Time
}

// againAfter is how long a thing that is said again and again has to be quiet, for it to
// have a row of its own when it is said next.
const againAfter = 10 * time.Second

// saidAgain has text in one row for as long as it goes on, with how often it was said, so that
// what else there is to read stays in view. It is true where the text is new.
func (a *App) saidAgain(text string, now time.Time) bool {
	for i := len(a.log) - 1; i >= 0; i-- {
		l := &a.log[i]
		if l.times == 0 || !strings.HasPrefix(l.Text, text) {
			continue
		}
		if now.Sub(l.last) >= againAfter {
			break
		}
		l.times, l.last, l.rows = l.times+1, now, nil
		l.Text = fmt.Sprintf("%s (%d times)", text, l.times)
		return false
	}
	a.log = append(a.log, logLine{At: now, Kind: "log", Text: text, times: 1, last: now})
	return true
}

func isLogScroll(k key) bool {
	switch k.kind {
	case kUp, kDown, kPgUp, kPgDn, kHome, kEnd:
		return true
	}
	return false
}

// logMost is the furthest back the log goes: its first row.
func (a *App) logMost() int {
	if a.logRows > 0 {
		return a.logRows - 1
	}
	return max(0, len(a.log)-1)
}

// scrollLog moves the log pane. logOff is how many rows above the newest
// the bottom row shows, so 0 keeps following new lines.
func (a *App) scrollLog(k key, page int) {
	if len(a.log) == 0 {
		return
	}
	if page < 1 {
		page = 1
	}
	step := 1
	if k.kind == kPgUp || k.kind == kPgDn {
		step = page
	}
	switch k.kind {
	case kUp, kPgUp:
		a.logOff += step
	case kDown, kPgDn:
		a.logOff -= step
	case kHome:
		a.logOff = a.logMost()
		if a.logRows > 0 { // as many of the oldest rows as a page has
			a.logOff = max(0, a.logRows-page)
		}
	case kEnd:
		a.logOff = 0
	}
	if a.logOff < 0 {
		a.logOff = 0
	}
	a.logOff = min(a.logOff, a.logMost())
}

// pendingLabel is the transport hint while a prefix is waiting for its key.
func (a *App) pendingLabel() string {
	switch a.awaiting {
	case "mute":
		if a.awaitBuf != "" {
			return "mute " + a.awaitBuf + "… (Enter: that one)"
		}
		return "mute…"
	case "solo":
		if a.awaitBuf != "" {
			return "solo " + a.awaitBuf + "… (Enter: that one)"
		}
		return "solo…"
	case "view":
		return "window…"
	case "side":
		return "pane…"
	case "device":
		return "MIDI device…"
	case "stop":
		if a.awaitBuf != "" {
			return "stop " + a.awaitBuf + "… (Enter: that one)"
		}
		return "stop…"
	}
	return ""
}
