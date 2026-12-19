package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/songstate"
)

func levelOf(a *App, name string) (float64, bool) {
	for _, t := range a.eng.Snapshot().Tracks {
		if t.Name == name {
			return t.Level, t.Mute
		}
	}
	return -1, false
}

// The Mixer keeps the mix under a name and goes back to it; the snapshots
// are in the song's state and come back with it; one can be forgotten;
// and a script goes to one by OSC.
func TestMixerSnapshotsAreKeptAndGoneBackTo(t *testing.T) {
	a := testApp() // drums and bass are playing
	a.uiDo, a.laterMsgs = make(chan func(), 8), make(chan laterMsg, 8)
	step := func() { a.eng.RenderOffline(0.05, nil, func([]float32) error { return nil }) }
	set := func(name string, level float64, mute bool) {
		m := 0.0
		if mute {
			m = 1
		}
		a.eng.Schedule(engine.Hit{TrackCtl: &engine.TrackCtl{Name: name, Op: "level", Value: level}}, engine.Hit{TrackCtl: &engine.TrackCtl{Name: name, Op: "mute", Value: m}})
		step()
	}
	a.page = pageMixer
	a.handleKey(key{kind: kRune, r: 'g'})
	if a.prompt != nil || !said(a, "no mix is kept yet") {
		t.Fatalf("g with none kept: %q", lastSaid(a))
	}
	set("drums", 0.5, false)
	set("bass", 1.2, true)
	a.handleKey(key{kind: kRune, r: 'k'})
	if a.prompt == nil || string(a.prompt.buf) != "a" {
		t.Fatalf("the name offered: %+v", a.prompt)
	}
	typeIn(a, "verse")
	if _, ok := a.snapshots["verse"]; !ok || !a.dirty || !said(a, "this mix is kept as verse") {
		t.Fatalf("kept: %v, %q", a.snapshots, lastSaid(a))
	}
	set("drums", 1, true)
	set("bass", 0.3, false)
	a.handleKey(key{kind: kRune, r: 'k'})
	typeIn(a, "chorus")
	a.handleKey(key{kind: kRune, r: 'g'})
	if a.prompt == nil || !strings.Contains(a.prompt.label, "chorus, verse") {
		t.Fatalf("the mixes offered: %+v", a.prompt)
	}
	typeIn(a, "verse")
	step()
	if l, m := levelOf(a, "drums"); l != 0.5 || m {
		t.Errorf("drums in verse: %v %v", l, m)
	}
	if l, m := levelOf(a, "bass"); l != 1.2 || !m {
		t.Errorf("bass in verse: %v %v", l, m)
	}
	// by OSC, as a script would
	if !a.deviceOSC("/mixer/snapshot", []string{"chorus"}) {
		t.Fatal("the message was not taken")
	}
	a.pollDo()
	step()
	if l, m := levelOf(a, "bass"); l != 0.3 || m {
		t.Errorf("bass in chorus: %v %v", l, m)
	}
	// saved with the song's state, and back with it
	st := a.stateNow("/tmp/song.glicol")
	if len(st.Snapshots) != 2 || st.Snapshots["verse"].Tracks["drums"].Level != 0.5 {
		t.Fatalf("in the state: %+v", st.Snapshots)
	}
	b, err := st.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	back, err := songstate.Read(writeTemp(t, b))
	if err != nil || len(back.Snapshots) != 2 || !back.Snapshots["verse"].Tracks["bass"].Mute {
		t.Fatalf("read back: %+v %v", back, err)
	}
	a.noState("/tmp/other.glicol")
	if len(a.snapshots) != 0 {
		t.Error("a set with no state has another's snapshots")
	}
	a.useState(back, opened)
	if len(a.snapshots) != 2 {
		t.Errorf("after the state is taken up: %v", a.snapshots)
	}
	// forgotten, and what is not there
	a.handleKey(key{kind: kRune, r: 'g'})
	typeIn(a, "-verse")
	if _, ok := a.snapshots["verse"]; ok || !said(a, "the mix verse is forgotten") {
		t.Errorf("forgotten: %q", lastSaid(a))
	}
	a.handleKey(key{kind: kRune, r: 'g'})
	typeIn(a, "verse")
	if !said(a, "no mix is kept as verse (kept: chorus)") {
		t.Errorf("gone to a mix that is not kept: %q", lastSaid(a))
	}
	a.handleKey(key{kind: kRune, r: 'k'})
	typeIn(a, "Loud One")
	if len(a.snapshots) != 1 || !said(a, "a mix's name is small letters") {
		t.Errorf("a name that cannot be: %q", lastSaid(a))
	}
}

func writeTemp(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "song.state")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
