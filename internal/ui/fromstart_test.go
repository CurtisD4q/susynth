package ui

import (
	"testing"

	mint "github.com/CurtisD4q/min-kit"
)

// What was said before there was a screen is on the message row once there is
// one: what went wrong before anything said since, and how much more there is.
func TestWhatIsSaidAtStartIsShown(t *testing.T) {
	t.Cleanup(func() { mint.Toast("") }) // it is the whole program's
	for _, c := range []struct {
		said []string // with a ! where it is an error
		want string
	}{
		{nil, ""},
		{[]string{"templates are in", "welcome"}, "welcome"},
		{[]string{"!the state was not opened", "samples: 2 banks"}, "!the state was not opened"},
		{[]string{"!the state was not opened", "welcome", "!no MIDI device"}, "!2 things went wrong at the start (Alt+l shows them): the state was not opened"},
	} {
		a := testApp()
		a.log, a.status, a.statusErr = nil, "", false
		for _, s := range c.said {
			if s[0] == '!' {
				a.say(s[1:], true)
			} else {
				a.say(s, false)
			}
		}
		a.sayFromStart()
		got := a.status
		if a.statusErr {
			got = "!" + got
		}
		if got != c.want || len(a.log) != len(c.said) {
			t.Errorf("%q: the row has %q, want %q (%d lines in the log)", c.said, got, c.want, len(a.log))
		}
	}
}
