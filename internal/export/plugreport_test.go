package export

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/plughost"
)

func TestPluginReport(t *testing.T) {
	r := PluginReport([]plughost.PlugView{
		{Name: "Nekobi", State: "ready", Notes: 412},
		{Name: "ZamDelay", State: "ready", Effect: true, Blocks: 2790, Late: 3},
		{Name: "Kars", State: "stand-in", Why: "it is not installed"},
	}, map[string][]string{"Nekobi": {"bass"}, "ZamDelay": {"pluck"}})
	want := []PlugReport{
		{Text: "Nekobi (bass): played 412 notes"},
		{Text: "ZamDelay (pluck): ran 2790 blocks, 3 blocks too late to be heard", Warn: true},
		{Text: "Kars: did not load: it is not installed; Glicol's own synth played in its place", Warn: true, NotLoaded: true},
	}
	for i := range want {
		if i >= len(r) || r[i] != want[i] {
			t.Errorf("line %d: %+v, want %+v", i, r, want[i])
		}
	}
}
