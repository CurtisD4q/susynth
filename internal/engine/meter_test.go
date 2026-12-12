package engine

import (
	"math"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// Each track's meter shows what that track sends to the mix, and nothing of
// the others; muting it empties it; the master meter shows the output.
func TestTrackMeters(t *testing.T) {
	e := New()
	e.Play()
	e.ThreadStarted("loud", true)
	e.ThreadStarted("quiet", true)
	e.ThreadStarted("silent", true)
	tone := func(track string, gain float64) Hit {
		return Hit{At: 0, Track: track, Word: "a4", Gate: SampleRate * 4,
			Params: synth.Params{Wave: "sine", Note: 69, Gain: gain, Attack: 0.01}}
	}
	e.Schedule(tone("loud", 0.5), tone("quiet", 0.05))
	renderSecs(e, 1)
	v := e.Snapshot()
	by := map[string]TrackView{}
	for _, tv := range v.Tracks {
		by[tv.Name] = tv
	}
	loud, quiet := by["loud"].Meter, by["quiet"].Meter
	if loud.Peak < 0.03 || loud.Peak > 0.6 {
		t.Errorf("the loud track's peak is %v", loud.Peak)
	}
	if r := loud.Peak / quiet.Peak; r < 9 || r > 11 {
		t.Errorf("ten times the gain should meter ten times the level, not %v", r)
	}
	// a sine's average is its peak over the square root of two
	if r := loud.Peak / loud.RMS; r < 1.3 || r > 1.55 {
		t.Errorf("peak over RMS is %v, want about 1.41 for a sine", r)
	}
	if loud.Hold < loud.Peak || loud.Clip {
		t.Errorf("hold %v under peak %v, or a clip that did not happen", loud.Hold, loud.Peak)
	}
	if m := by["silent"].Meter; m.Peak != 0 || m.RMS != 0 {
		t.Errorf("a track that plays nothing meters %+v", m)
	}
	if v.Master.Peak < loud.Peak/2 || v.Master.Peak > loud.Peak*1.2 || v.Master.RMS == 0 || v.LimiterGain != 1 {
		t.Errorf("master %+v, limiter gain %v", v.Master, v.LimiterGain)
	}
	// muted, its meter falls away (20 dB a second) while the other's stays
	e.ToggleMute(by["loud"].ID)
	renderSecs(e, 2)
	v = e.Snapshot()
	for _, tv := range v.Tracks {
		switch tv.Name {
		case "loud":
			if tv.Meter.Peak > loud.Peak/50 {
				t.Errorf("a muted track still meters %v", tv.Meter.Peak)
			}
		case "quiet":
			if math.Abs(tv.Meter.Peak-quiet.Peak) > quiet.Peak/5 {
				t.Errorf("the other track's meter moved from %v to %v", quiet.Peak, tv.Meter.Peak)
			}
		}
	}
}

// A track far over full scale lights its clip light and drives the limiter,
// whose gain is reported; both let go again afterwards.
func TestClipAndLimiterAreReported(t *testing.T) {
	e := New()
	e.Play()
	e.ThreadStarted("hot", true)
	for i := 0; i < 5; i++ { // one voice is held under full scale; five together are not
		e.Schedule(Hit{At: 0, Track: "hot", Word: "a4", Gate: SampleRate / 2,
			Params: synth.Params{Wave: "sine", Note: 69, Gain: 60, Attack: 0.01, Release: 0.01}})
	}
	renderSecs(e, 0.4)
	v := e.Snapshot()
	if !v.Tracks[0].Meter.Clip || v.Tracks[0].Meter.Peak < 1 {
		t.Errorf("a track many times over full scale should show a clip: %+v", v.Tracks[0].Meter)
	}
	if v.LimiterGain > 0.5 || v.LimiterGain <= 0 {
		t.Errorf("the limiter's gain is %v, want well under 1", v.LimiterGain)
	}
	if v.Master.Peak > 1.001 {
		t.Errorf("the output went over full scale: %v", v.Master.Peak)
	}
	renderSecs(e, 4)
	v = e.Snapshot()
	if v.Tracks[0].Meter.Clip || v.LimiterGain != 1 {
		t.Errorf("four seconds on: clip %v, limiter gain %v", v.Tracks[0].Meter.Clip, v.LimiterGain)
	}
}

// A track that plays a plug-in says which, and how the plug-in is; its
// with_fx effects are listed.
func TestTrackViewNamesItsPlugin(t *testing.T) {
	f := newFakeHost()
	f.status["Dexed"] = plugin.Pending
	e := New()
	e.SetPlugins(f)
	e.Play()
	e.ThreadStarted("keys", true)
	e.ThreadStarted("drums", true)
	e.Schedule(plugHit(0, "keys", "Dexed", 60, 2000), hit(0, "drums", "bd"))
	e.Render(480)
	check := func(want plugin.Status) {
		t.Helper()
		for _, tv := range e.Snapshot().Tracks {
			if tv.Name == "keys" && (tv.Plugin != "Dexed" || tv.PluginStatus != want) {
				t.Errorf("keys: plug-in %q status %v, want Dexed %v", tv.Plugin, tv.PluginStatus, want)
			}
			if tv.Name == "drums" && tv.Plugin != "" {
				t.Errorf("drums plays no plug-in, but says %q", tv.Plugin)
			}
		}
	}
	check(plugin.Pending)
	f.status["Dexed"] = plugin.Ready
	check(plugin.Ready)
	// the loop goes back to a built-in synth: the tag goes
	e.Schedule(hit(e.samples, "keys", "60"))
	e.Render(480)
	for _, tv := range e.Snapshot().Tracks {
		if tv.Name == "keys" && tv.Plugin != "" {
			t.Errorf("keys went back to a built-in synth but still says %q", tv.Plugin)
		}
	}
	if DB(0, -60) != -60 || math.Abs(DB(0.5, -60)+6.02) > 0.01 {
		t.Error("DB")
	}
}
