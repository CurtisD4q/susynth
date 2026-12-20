package main

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

func TestMixLines(t *testing.T) {
	got := soundfile.MixLines(engine.MixerSet{"volume": 0.5, "drive": 0.5, "limiter": 1, "lpf": 9000},
		map[string]engine.TrackMix{"lead": {Level: 0.6}, "hats": {Level: 1, Mute: true, Filter: 3}})
	want := "mix master volume 0.5 lpf 9000\nmix hats level 1 mute filter 3\nmix lead level 0.6\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if slug("Surge XT") != "surge-xt" || slug("!!") != "sound" {
		t.Error(slug("Surge XT"), slug("!!"))
	}
}
