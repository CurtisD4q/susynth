package plugin

import (
	"errors"
	"strings"
	"testing"
)

type fakeFormat struct {
	name, ext string
	found     []Info
	err       error
}

func (f fakeFormat) Name() string                  { return f.name }
func (f fakeFormat) Extensions() []string          { return []string{f.ext} }
func (f fakeFormat) Dirs() []string                { return []string{"/x"} }
func (f fakeFormat) Scan([]string) ([]Info, error) { return f.found, f.err }
func (f fakeFormat) Load(Info) (Instance, error)   { return nil, errors.New("not here") }

func TestRegistry(t *testing.T) {
	var r Registry
	if len(r.Formats()) != 0 {
		t.Fatal("formats before any were added")
	}
	clap := fakeFormat{name: "clap", ext: ".clap", found: []Info{{Name: "Zebra"}, {Name: "airwindows"}}}
	vst := fakeFormat{name: "vst3", ext: ".vst3", err: errors.New("folder unreadable"), found: []Info{{Name: "Diva"}}}
	if s := r.Register(clap, vst, fakeFormat{name: "clap", ext: ".other"}); len(s) != 1 || s[0] != "clap" {
		t.Fatal(s)
	}
	if f, ok := r.For("/usr/lib/clap/Surge XT.CLAP"); !ok || f.Name() != "clap" {
		t.Fatal("clap file")
	}
	if f, ok := r.For("/Library/Audio/Plug-Ins/VST3/Diva.vst3/"); !ok || f.Name() != "vst3" {
		t.Fatal("vst3 bundle")
	}
	if _, ok := r.For("song.wav"); ok {
		t.Fatal("wav taken")
	}
	got, err := r.Scan()
	if err == nil || !strings.Contains(err.Error(), "vst3: folder unreadable") {
		t.Fatal(err)
	}
	var names []string
	for _, i := range got {
		names = append(names, i.Name)
	}
	if strings.Join(names, ",") != "airwindows,Diva,Zebra" {
		t.Fatal(names)
	}
}

func TestLifecycle(t *testing.T) {
	l := NewLifecycle()
	var seen []string
	l.Watch(func(from, to State) { seen = append(seen, string(from)+">"+string(to)) })
	for _, s := range []State{Loaded, Active, Playing, Crashed, Recovering, Active, Bypassed, Closed} {
		if err := l.To(s); err != nil {
			t.Fatal(err)
		}
	}
	if l.State() != Closed || len(seen) != 8 || seen[3] != "playing>crashed" {
		t.Fatal(l.State(), seen)
	}
	if err := l.To(Active); err == nil {
		t.Fatal("closed plug-in reopened")
	}
	if len(l.History()) != 9 {
		t.Fatal(l.History())
	}
	for _, bad := range [][2]State{{Found, Playing}, {Crashed, Playing}, {Loaded, Recovering}} {
		if CanMove(bad[0], bad[1]) {
			t.Error(bad)
		}
	}
	if !Playing.Sounding() || Crashed.Sounding() || Recovering.Sounding() {
		t.Error("Sounding")
	}
}

type loader struct {
	name string
	in   Instance
	err  error
}

func (l loader) Name() string                { return l.name }
func (l loader) Load(Info) (Instance, error) { return l.in, l.err }

type inst struct{ Instance }

func TestChain(t *testing.T) {
	synth := Info{Name: "Diva", Kind: Instrument}
	got := Chain{loader{"helper", nil, errors.New("crashed while loading")}, loader{"other", inst{}, nil}}.Load(synth)
	if got.Instance == nil || got.Err != nil {
		t.Fatal(got)
	}
	got = Chain{loader{"helper", nil, errors.New("crashed while loading")}, loader{"empty", nil, nil}}.Load(synth)
	if got.Instance != nil || got.StandIn != "prophet" || !strings.Contains(got.Err.Error(), "helper: crashed") || !strings.Contains(got.Err.Error(), "empty: gave nothing") {
		t.Fatal(got)
	}
	got = Chain{}.Load(Info{Name: "Valhalla", Kind: Effect})
	if got.StandIn != "" || !errors.Is(got.Err, ErrNoFormat) {
		t.Fatal(got)
	}
}
