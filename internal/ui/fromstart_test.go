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

// What went wrong at the start is not covered by what comes a moment later: an
// error is counted in, and other news is in the log alone, until a key is pressed.
func TestWhatIsSaidAtStartStays(t *testing.T) {
	t.Cleanup(func() { mint.Toast("") })
	a := testApp()
	a.log = nil
	a.say("config.json has a mistake in it", true)
	a.sayFromStart()
	a.say("audio output stopped", true)
	const two = "2 things went wrong at the start (Alt+l shows them): config.json has a mistake in it"
	if a.status != two || !a.statusErr {
		t.Errorf("the row has %q", a.status)
	}
	a.say("samples: 2 banks", false)
	if a.status != two || len(a.log) != 3 {
		t.Errorf("the row has %q, and the log %d lines", a.status, len(a.log))
	}
	a.handleKey(key{kind: kRight})
	a.say("saved", false)
	if a.status != "saved" {
		t.Errorf("after a key the row has %q", a.status)
	}
	// with nothing wrong at the start, what comes is shown
	b := testApp()
	b.say("welcome", false)
	b.sayFromStart()
	b.say("audio output stopped", true)
	if b.status != "audio output stopped" {
		t.Errorf("the row has %q", b.status)
	}
}
