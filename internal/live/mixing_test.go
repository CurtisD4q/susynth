package live

import (
	"math"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// rmsOf plays code for seconds and gives each track's average level,
// measured over the last part of it.
func rmsOf(t *testing.T, code string, seconds float64) map[string]float64 {
	t.Helper()
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	s.Run(code, 1)
	var sum = map[string]float64{}
	n := 0
	for left := seconds; left > 0; left -= 0.1 {
		play(s, 0.1)
		if left < seconds/2 {
			for _, tr := range s.Eng.Snapshot().Tracks {
				sum[tr.Name] += tr.Meter.RMS
			}
			n++
		}
	}
	for k := range sum {
		sum[k] /= float64(n)
	}
	for _, nt := range s.Notes() {
		if nt.Warn || nt.Kind == "err" {
			t.Logf("note: %+v", nt)
		}
	}
	return sum
}

const kickAndPad = "// bpm 120\n" +
	"kick: seq 60 60 60 60 >> bd 0.2 >> mul 0.8\n" +
	"pad: saw 110 >> lpf 800.0 1.0 >> mul 0.2\n"

// A bus is a track of its own, heard only as chains send to it; a send
// leaves the chain's own sound as it was.
func TestBuses(t *testing.T) {
	quiet := rmsOf(t, kickAndPad+"// bus space reverb room 0.8\n", 2)
	if _, ok := quiet["space"]; !ok {
		t.Fatalf("no track for the bus: %v", quiet)
	}
	if quiet["space"] > 1e-4 {
		t.Errorf("a bus nothing is sent to plays %v", quiet["space"])
	}
	sent := rmsOf(t, kickAndPad+"// bus space reverb room 0.8\n// pad sends 0.5 to space\n", 2)
	if sent["space"] < 0.01 {
		t.Errorf("the bus is silent with the pad sent to it: %v", sent)
	}
	if math.Abs(sent["pad"]-quiet["pad"]) > 0.1*quiet["pad"] {
		t.Errorf("sending changed the pad: %v and %v", sent["pad"], quiet["pad"])
	}
}

// A built-in effect on a chain changes its sound; a duck turns it down as
// another chain plays, and a compressor listening to it does too.
func TestChainEffectsAndDucking(t *testing.T) {
	plain := rmsOf(t, kickAndPad, 2)
	halved := rmsOf(t, kickAndPad+"// pad through tremolo depth 0 amp 0.5\n", 2)
	if r := halved["pad"] / plain["pad"]; r < 0.4 || r > 0.6 {
		t.Errorf("through tremolo amp 0.5: %v of the pad", r)
	}
	ducked := rmsOf(t, kickAndPad+"// pad ducks under kick 0.9\n", 2)
	if r := ducked["pad"] / plain["pad"]; r > 0.8 || r < 0.05 {
		t.Errorf("ducked under the kick: %v of the pad", r)
	}
	if r := ducked["kick"] / plain["kick"]; math.Abs(r-1) > 0.05 {
		t.Errorf("the kick changed: %v", r)
	}
	squeezed := rmsOf(t, kickAndPad+"// pad through compressor sidechain kick threshold 0.01 slope_above 0.1\n", 2)
	if r := squeezed["pad"] / plain["pad"]; r > 0.9 {
		t.Errorf("a compressor listening to the kick left the pad at %v", r)
	}
}

// A chain a song's section leaves out sends nothing to its buses: a bus
// played the pad's reverb all through a section the pad was not in. A
// muted chain sends nothing either.
func TestAChainOutOfItsSectionSendsNothing(t *testing.T) {
	bus := kickAndPad + "// bus space reverb room 0.8\n// pad sends 0.5 to space\n"
	in := rmsOf(t, bus+"// section a 8 bars: kick pad\n", 2)
	out := rmsOf(t, bus+"// section a 8 bars: kick\n", 2)
	if in["space"] < 0.01 || in["pad"] < 0.01 {
		t.Fatalf("with the pad in the section, the pad and the bus should play: %v", in)
	}
	if out["pad"] > 0.05*in["pad"] {
		t.Fatalf("the section should leave the pad out: %v", out)
	}
	if out["space"] > 0.05*in["space"] {
		t.Errorf("the pad is out of the section, and the bus it sends to plays %v (%v with the pad in)", out["space"], in["space"])
	}
}
