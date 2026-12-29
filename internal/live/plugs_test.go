package live

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/plugin"
)

// wantHost is a plug-in host that writes down what is asked of it and
// plays a steady sound while a note is held.
type wantHost struct {
	wanted, fx, presets, sets []string
	notes                     []int
	held                      int
	out                       []float32
}

func (h *wantHost) Want(name string)            { h.wanted = append(h.wanted, name) }
func (h *wantHost) WantFX(name string)          { h.fx = append(h.fx, name) }
func (h *wantHost) Preset(name, path string)    { h.presets = append(h.presets, name+"="+path) }
func (h *wantHost) Status(string) plugin.Status { return plugin.Ready }
func (h *wantHost) Set(name, param string, v float64, _ int) {
	h.sets = append(h.sets, fmt.Sprintf("%s %s=%g", name, param, v))
}
func (h *wantHost) Quiet()                                    { h.held = 0 }
func (h *wantHost) Process(string, []float32, []float32) bool { return true }
func (h *wantHost) Latency(string) int                        { return 0 }
func (h *wantHost) Out(string) []float32                      { return h.out }
func (h *wantHost) Found() []plugin.Info {
	return []plugin.Info{{Name: "Odin2", Kind: plugin.Instrument}, {Name: "Room", Kind: plugin.Effect}}
}
func (h *wantHost) Note(_ string, on bool, key int, _ float64, _ int) {
	if on {
		h.notes = append(h.notes, key)
		h.held++
	} else {
		h.held--
	}
}
func (h *wantHost) Tick(n int) {
	h.out = make([]float32, 2*n)
	if h.held > 0 {
		for i := range h.out {
			h.out[i] = 0.3
		}
	}
}

// The comments that name plug-ins have the host load them, and the
// chain's notes play the instrument; a comment that names a chain the
// code lacks is said, if its plug-in is installed.
func TestChainsAskForTheirPlugins(t *testing.T) {
	host := &wantHost{}
	eng := engine.New()
	eng.SetPlugins(host)
	code := "// bpm 120\n// lead plays Odin2 preset Bright\n// lead through Room\n" +
		"lead: seq 60 _ 64 _ >> sawsynth 0.01 0.1 >> mul 0.3\n// bass plays Odin2\n// this plays nicely\n// set \"Odin2\" \"Filter Cutoff\" 0.4\n"
	var out []float32
	notes, err := Render(eng, testCache, code, 2.5, func(b []float32) error {
		out = append(out, b...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(host.wanted, []string{"Odin2"}) || !slices.Equal(host.fx, []string{"Room"}) || !slices.Equal(host.presets, []string{"Odin2=Bright"}) {
		t.Errorf("wanted %v, as effects %v, presets %v", host.wanted, host.fx, host.presets)
	}
	if !slices.Equal(host.sets, []string{"Odin2 Filter Cutoff=0.4"}) {
		t.Errorf("controls set: %v", host.sets)
	}
	if !slices.Equal(host.notes[:3], []int{60, 64, 60}) {
		t.Errorf("the plug-in played %v", host.notes)
	}
	said := 0
	for _, n := range notes {
		if n.Kind == "log" && strings.Contains(n.Text, "no chain called bass") {
			said++
		}
		if strings.Contains(n.Text, "nicely") || strings.Contains(n.Text, "this") {
			t.Errorf("a comment that only reads like one is let be: %q", n.Text)
		}
	}
	if said != 1 {
		t.Errorf("the comment for a chain that is not there is said once: %+v", notes)
	}
	if peak(out) < 0.1 {
		t.Error("the plug-in's sound is heard")
	}
}

// failedHost is a host in which every plug-in asked for has failed.
type failedHost struct {
	wantHost
	again []string
}

func (h *failedHost) Status(string) plugin.Status { return plugin.Failed }
func (h *failedHost) Restart(name string)         { h.again = append(h.again, name) }

// An effect that is not there is looked for again, and so said again, when
// its line is taken out and written once more, and not at every run.
func TestAMissingEffectIsLookedForAgain(t *testing.T) {
	host := &failedHost{}
	eng := engine.New()
	eng.SetPlugins(host)
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	const chain = "bass: seq 40 >> sawsynth 0.01 0.1 >> mul 0.3\n"
	with := chain + "// bass through chorus"
	for _, step := range []struct {
		code string
		want int
	}{{with, 1}, {with, 1}, {chain, 1}, {chain, 1}, {with, 2}, {with, 2}} {
		s.Run(step.code, 0)
		play(s, 0.1)
		if len(host.again) != step.want {
			t.Fatalf("looked for afresh %v, want %d times", host.again, step.want)
		}
	}
}

// lettingHost lets go of a plug-in the moment the code does not name it.
type lettingHost struct {
	wantHost
	here map[string]int64
	made int64
	used []string
}

func (h *lettingHost) Want(name string) {
	h.wantHost.Want(name)
	if h.here[strings.ToLower(name)] == 0 {
		h.made++
		h.here[strings.ToLower(name)] = h.made
	}
}
func (h *lettingHost) WantFX(name string)       { h.Want(name) }
func (h *lettingHost) Serial(name string) int64 { return h.here[strings.ToLower(name)] }
func (h *lettingHost) Use(names []string) {
	h.used = names
	for n := range h.here {
		if !slices.ContainsFunc(names, func(u string) bool { return strings.EqualFold(u, n) }) {
			delete(h.here, n)
		}
	}
}

// The host is told which plug-ins the code names, and one that was let go
// and comes back is given its preset and its controls again. One that stayed
// is not: that would undo what was changed by hand since.
func TestAPluginThatComesBackAfreshIsSetAgain(t *testing.T) {
	host := &lettingHost{here: map[string]int64{}}
	eng := engine.New()
	eng.SetPlugins(host)
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	const chains = "lead: seq 60 >> sawsynth 0.01 0.1 >> mul 0.3\npad: seq 48 >> trisynth 0.1 0.3 >> mul 0.3\n"
	const bus = "// bus hall through Room\n// pad sends 0.3 to hall\n"
	const lead = "// lead plays Odin2 preset Bright\n// set \"Odin2\" \"Cutoff\" 0.4\n"
	for i, step := range []struct {
		code          string
		used          []string
		presets, sets int // in all, after it
	}{
		{chains + bus + lead, []string{"Odin2", "Room"}, 1, 1},
		{chains + bus + lead, []string{"Odin2", "Room"}, 1, 1},
		{chains + bus, []string{"Room"}, 1, 1},
		{chains + bus + lead, []string{"Odin2", "Room"}, 2, 2},
		{chains, nil, 2, 2},
	} {
		s.Run(step.code, 0)
		play(s, 0.1)
		if !slices.Equal(host.used, step.used) || len(host.presets) != step.presets || len(host.sets) != step.sets {
			t.Fatalf("step %d: used %q, presets %q, sets %q", i, host.used, host.presets, host.sets)
		}
	}
}
