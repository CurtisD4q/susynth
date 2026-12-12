package engine

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/journal"
)

func TestLiveMovesGoInTheJournal(t *testing.T) {
	e := New()
	e.SetBPM(60)
	e.Play()
	e.ThreadStarted("drums", true)
	e.ThreadStarted("bass", true)
	// with no journal nothing is noted, and nothing breaks
	e.ToggleMute(1)
	e.ToggleMute(1)
	if e.Journal() != nil {
		t.Fatal("journal before one was set")
	}

	j := journal.New()
	e.SetJournal(j)
	e.Render(48000) // a second in, at 60 BPM: beat 1
	e.ToggleMute(1)
	e.SetSolo(2)
	e.SetSolo(0)
	e.AdjustLevel(2, -0.25)
	hz, _ := e.AdjustFilter(1, -2) // closes it two steps
	e.SilenceTrack("bass")
	e.FadeOld(4)
	e.ToggleMute(9) // no such track: nothing noted

	say := func(target string) string {
		_, cmds := j.Replay(target)
		var out []string
		for _, c := range cmds {
			out = append(out, c.Op+" "+strings.Join(c.Args, " "))
		}
		return strings.Join(out, ", ")
	}
	if got := say("track:drums"); hz == 0 || got != "mute on, filter "+num(hz) {
		t.Errorf("drums: %q", got)
	}
	if got := say("track:bass"); got != "solo on, level 0.75, stop " {
		t.Errorf("bass: %q", got)
	}
	if got := say("master"); got != "solo off, fade 4" {
		t.Errorf("master: %q", got)
	}
	_, cmds := j.Replay("track:drums")
	if b := cmds[0].Beat; b < 0.99 || b > 1.01 {
		t.Errorf("noted at beat %v, want 1", b)
	}
}
