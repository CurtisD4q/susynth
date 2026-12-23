package glicol

import (
	"reflect"
	"testing"
)

func TestPlugs(t *testing.T) {
	code := "// bpm 100\n// lead plays Surge XT\n  //  pad plays Vital preset Warm Pad  \n// lead through Dragonfly Room Reverb\n" +
		"lead: seq 60 >> sawsynth 0.01 0.3 // plays nothing\n// this plays a part\n//lead through  Valhalla Delay\n// keys plays sfz ~/sfz/My Piano.sfz"
	got := Plugs(code)
	want := []PlugUse{
		{Part: "lead", Name: "Surge XT", Line: 2},
		{Part: "pad", Name: "Vital", Preset: "Warm Pad", Line: 3},
		{Part: "lead", Effect: true, Name: "Dragonfly Room Reverb", Line: 4},
		{Part: "this", Name: "a part", Line: 6},
		{Part: "lead", Effect: true, Name: "Valhalla Delay", Line: 7},
		{Part: "keys", SFZ: true, Name: "~/sfz/My Piano.sfz", Line: 8},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if l := PlugLine("pad", "Vital", false, "Warm Pad"); l != "// pad plays Vital preset Warm Pad" {
		t.Error(l)
	}
	if l := PlugLine("lead", "Valhalla Delay", true, ""); l != "// lead through Valhalla Delay" {
		t.Error(l)
	}
	for _, u := range Plugs(PlugLine("drums", "Kick 2", false, "")) {
		if u.Part != "drums" || u.Name != "Kick 2" {
			t.Errorf("a line made is read back: %+v", u)
		}
	}
}

func TestPlugSets(t *testing.T) {
	code := "// set \"Surge XT\" \"Filter 1 Cutoff\" 0.42\nlead: seq 60\n  // set \"Dexed\" \"Volume\" -3e-1  \n// set Dexed Volume 1\n" + PlugSetLine("Room", "Mix", 0.25)
	got := PlugSets(code)
	want := []PlugSet{{Plug: "Surge XT", Control: "Filter 1 Cutoff", Value: 0.42, Line: 1}, {Plug: "Dexed", Control: "Volume", Value: -0.3, Line: 3}, {Plug: "Room", Control: "Mix", Value: 0.25, Line: 5}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(Plugs(code)) != 0 {
		t.Error("a set comment is not a plays or through comment")
	}
}
