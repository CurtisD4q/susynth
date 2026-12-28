package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/engine"
)

// A dropout shows in the bottom band with its cause, and is explained
// once, with what to do about it: not again for the same cause within a
// minute, but at once for a new one.
func TestDropoutsShowTheirCause(t *testing.T) {
	a := testApp()
	a.sink, _ = audio.Open("none")
	v := engine.View{Underruns: 3, DropCause: engine.DropWaitedNoRT}
	if got := dropBadge(v); got != "dropouts 3: no real-time priority" {
		t.Errorf("badge %q", got)
	}
	a.noteDropouts(v)
	if !strings.Contains(strings.ToLower(a.status), "real-time priority") || !strings.Contains(a.status, "Settings") {
		t.Errorf("explained as %q", a.status)
	}
	a.status = ""
	v.Underruns = 5
	a.noteDropouts(v)
	if a.status != "" {
		t.Errorf("the same cause was explained again at once: %q", a.status)
	}
	v.Underruns, v.DropCause = 6, engine.DropOutput
	a.noteDropouts(v)
	if !strings.Contains(a.status, "Low-latency buffer") && !strings.Contains(a.status, "ran dry") {
		t.Errorf("a new cause was not explained: %q", a.status)
	}
	for c := engine.DropBusy; c <= engine.DropEffect; c++ {
		if n := len([]rune("sound dropped out: " + a.dropWhy(c, 18.7))); n > 76 {
			t.Errorf("cause %d: %d characters, past an 80-column status line", c, n)
		}
	}
	// an effect that hangs is not the system's doing, and is not said to be
	a.dropSaid = engine.DropNone
	v.Underruns, v.DropCause = 7, engine.DropEffect
	if a.noteDropouts(v); !strings.Contains(a.status, "an effect did not answer in time") || strings.Contains(a.status, "system") {
		t.Errorf("an effect that hangs is explained as %q", a.status)
	}
	if time.Since(a.dropAt) > time.Second {
		t.Error("the last dropout's time was not kept")
	}
	if got := dropBadge(engine.View{Underruns: 1}); got != "dropouts 1" {
		t.Errorf("no cause: %q", got)
	}
}

// "Too much to play" gives the figure of that moment, and says so only of
// a set that needs more than there is.
func TestTooMuchToPlaySaysWhatIsNeeded(t *testing.T) {
	a := testApp()
	a.sink, _ = audio.Open("none")
	a.noteDropouts(engine.View{Underruns: 1, DropCause: engine.DropBusy, DropLoad: 2.39})
	if !strings.Contains(a.status, "too much to play (239% of real time)") {
		t.Errorf("a set that needs 239%%: %q", a.status)
	}
	if got := dropBadge(engine.View{Underruns: 1, DropCause: engine.DropBusy, DropLoad: 2.39}); got != "dropouts 1: too much to play" {
		t.Errorf("a set that needs 239%%: %q", got)
	}
	if got := dropBadge(engine.View{Underruns: 1, DropCause: engine.DropBusy, DropLoad: 0.4}); strings.Contains(got, "too much") {
		t.Errorf("a set that needs 40%%, late once: %q", got)
	}
	got := a.dropWhy(engine.DropBusy, 0.4)
	if strings.Contains(got, "too much") || strings.Contains(got, "%") || len([]rune("sound dropped out: "+got)) > 76 {
		t.Errorf("a set that needs 40%%, late once: %q", got)
	}
}

// The low-latency buffer steps through its sizes and stays within them;
// its default is kept as 0, so a later default reaches it.
func TestLowLatencyBufferSteps(t *testing.T) {
	a := testApp()
	a.sink, _ = audio.Open("none")
	defer audio.SetLowLatencyBuffer(0)
	a.stepLowBuffer(-1)
	if a.cfg.LowBuffer != 30 || audio.LowLatencyBuffer() != 30*time.Millisecond {
		t.Fatalf("down from 40: %d", a.cfg.LowBuffer)
	}
	for range 10 {
		a.stepLowBuffer(-1)
	}
	if a.cfg.LowBuffer != 3 {
		t.Fatalf("at the bottom: %d", a.cfg.LowBuffer)
	}
	for range 6 { // 5, 10, 15, 20, 30, 40
		a.stepLowBuffer(1)
	}
	if a.cfg.LowBuffer != 0 || !strings.Contains(a.settingValue(setLowBuffer), "40 ms (default)") {
		t.Fatalf("back to the default: %d, %q", a.cfg.LowBuffer, a.settingValue(setLowBuffer))
	}
}

func TestRealtimeFixNamesThisProgram(t *testing.T) {
	if f := realtimeFix(); !strings.HasPrefix(f, "sudo setcap cap_sys_nice+ep ") {
		t.Errorf("fix %q", f)
	}
}
