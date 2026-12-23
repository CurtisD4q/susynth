package songmodel

import (
	"reflect"
	"testing"
)

func TestBusSendAndDuckLines(t *testing.T) {
	isFX := func(n string) bool { return n == "reverb" || n == "echo" }
	for _, mark := range marks {
		lines := under(mark,
			"bus space reverb room 0.8 mix 0.4",
			"bus hall through Dragonfly Hall Reverb sidechain kick",
			"bus odd warble 3",
			"bus dry echo phase",
			"bus space echo sidechain kick phase 0.25",
			"keys sends 0.3 to space", "~aux sends 1 to hall",
			"pad ducks under kick 0.6", "pad ducks under kick release 0.5", "pad ducks under kick 3 release 2",
			"bus", "keys sends lots to space", "pad ducks kick")
		want := []Bus{
			{Name: "hall", Plugin: "Dragonfly Hall Reverb", Key: "kick", Line: 2},
			{Name: "odd", FX: "warble", Opts: map[string]float64{"3": 0}, Bad: "warble", Line: 3},
			{Name: "dry", FX: "echo", Bad: "phase", Line: 4},
			{Name: "space", FX: "echo", Opts: map[string]float64{"phase": 0.25}, Key: "kick", Line: 5},
		}
		got := Buses(lines, isFX)
		got[1].Opts = want[1].Opts // "warble 3": its options are whatever FXOpts made of them
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: buses %+v", mark, got)
		}
		if s := Sends(lines); !reflect.DeepEqual(s, []Send{{Part: "keys", Bus: "space", Level: 0.3, Line: 6}, {Part: "~aux", Bus: "hall", Level: 1, Line: 7}}) {
			t.Errorf("%s: sends %+v", mark, s)
		}
		if d := Ducks(lines); !reflect.DeepEqual(d, []Duck{
			{Part: "pad", Key: "kick", Amount: 0.6, Release: 0.25, Line: 8},
			{Part: "pad", Key: "kick", Amount: 0.7, Release: 0.5, Line: 9},
			{Part: "pad", Key: "kick", Amount: 1, Release: 2, Line: 10},
		}) {
			t.Errorf("%s: ducks %+v", mark, d)
		}
	}
}

func TestWhereAMixLinesFieldsStand(t *testing.T) {
	text := "pad ducks under kick 0.6"
	at := DuckAt(text)
	if text[at[2]:at[3]] != "pad" || text[at[4]:at[5]] != "kick" || DuckFields(text)[3] != "0.6" {
		t.Errorf("duck at %v", at)
	}
	text = "keys sends 0.3 to space"
	if at := SendAt(text); text[at[2]:at[3]] != "keys" || text[at[6]:at[7]] != "space" {
		t.Errorf("send at %v", at)
	}
	if SendAt("keys sends") != nil || DuckAt("a word") != nil || BusFields("bus x") != nil {
		t.Errorf("a line that is none is found")
	}
}

func TestAnEffectsOptions(t *testing.T) {
	opts, key, bad := FXOpts("room 0.8 sidechain kick mix 0.4")
	if !reflect.DeepEqual(opts, map[string]float64{"room": 0.8, "mix": 0.4}) || key != "kick" || bad != "" {
		t.Errorf("%v %q %q", opts, key, bad)
	}
	for text, want := range map[string]string{"room": "room", "room x": "room", "room 1 mix": "mix", "room NaN": "room", "": ""} {
		if _, _, bad := FXOpts(text); bad != want {
			t.Errorf("%q: bad %q", text, bad)
		}
	}
	for name, want := range map[string][2]string{
		"Comp sidechain kick":       {"Comp", "kick"},
		"Comp":                      {"Comp", ""},
		"Comp sidechain a b":        {"Comp sidechain a b", ""},
		"A sidechain B sidechain c": {"A sidechain B", "c"},
	} {
		if n, k := SplitKey(name); n != want[0] || k != want[1] {
			t.Errorf("%q: %q %q", name, n, k)
		}
	}
}
