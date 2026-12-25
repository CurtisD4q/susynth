package modhost

import (
	"reflect"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// What a reader says of a set is held to what can be so before it is used.
func TestAReadingIsHeldToWhatCanBe(t *testing.T) {
	d := lang.Description{MinTempo: 20, MaxTempo: 400}
	code := "tune: 60 _ 62\n# a comment"
	for _, c := range []struct {
		name string
		got  float64
		want float64
	}{
		{"one it plays", 120, 120}, {"its slowest", 20, 20}, {"its fastest", 400, 400},
		{"below zero", -12, 0}, {"too slow", 19.9, 0}, {"too fast", 400.5, 0}, {"none", 0, 0},
	} {
		if out := reading(lang.Reading{Tempo: c.got}, code, d); out.Tempo != c.want {
			t.Errorf("a tempo of %v (%s) was kept as %v, want %v", c.got, c.name, out.Tempo, c.want)
		}
	}

	got := lang.Reading{
		Mistakes: []lang.Mistake{
			{Line: 1, From: 6, To: 8, Text: "in the line"},
			{Line: 1, From: 9, To: 4, Text: "backwards"},
			{Line: 1, From: 2, To: 200, Text: "past the end"},
			{Line: 0, From: 2, To: 3, Text: "of no line"},
			{Line: 3, Text: "no such line"},
			{Line: 2, From: -1, Text: "negative"},
		},
		Samples: []string{"bd", "sn", "bd"},
	}
	out := reading(got, code, d)
	want := []lang.Mistake{
		{Line: 1, From: 6, To: 8, Text: "in the line"},
		{Line: 1, Text: "backwards"},
		{Line: 1, Text: "past the end"},
		{Line: 0, Text: "of no line"},
	}
	if !reflect.DeepEqual(out.Mistakes, want) {
		t.Errorf("mistakes kept:\n got %+v\nwant %+v", out.Mistakes, want)
	}
	if !reflect.DeepEqual(out.Samples, []string{"bd", "sn"}) {
		t.Errorf("samples kept: %q, want each once", out.Samples)
	}
}
