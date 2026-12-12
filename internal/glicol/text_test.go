package glicol

import (
	"reflect"
	"testing"
)

const set = `// a set
// bpm 140

lead: sin 440 >> mul 0.2
>> pan ~lfo

~lfo: sin 2 // slow
bass: saw 55
  >> lpf 300.0 1.0
`

func TestChains(t *testing.T) {
	want := []Chain{{"lead", 4, 5}, {"~lfo", 7, 7}, {"bass", 8, 9}}
	if got := Chains(set); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if got := Heard(set); !reflect.DeepEqual(got, []string{"lead", "bass"}) {
		t.Fatalf("%v", got)
	}
	if f, l, ok := BlockRange(set, 9); !ok || f != 8 || l != 9 {
		t.Fatalf("%d %d %v", f, l, ok)
	}
	if _, _, ok := BlockRange(set, 2); ok {
		t.Fatal("a comment line is in no chain")
	}
}

func TestBPM(t *testing.T) {
	if bpm, ok := BPM(set); !ok || bpm != 140 {
		t.Fatalf("%v %v", bpm, ok)
	}
	if _, ok := BPM("o: sin 440"); ok {
		t.Fatal("no tempo was asked for")
	}
	if _, ok := BPM("// bpm 5000"); ok {
		t.Fatal("5000 is no tempo")
	}
}

func TestSamples(t *testing.T) {
	code := "kick: seq 60 >> sp \\bd_haus\n// sp \\not_this\nloop: seq 60 _ >> sp \\loop_amen >> mul 0.5\nk2: seq _ 60 >> sp \\bd_haus\n"
	want := []SampleUse{{"bd_haus", 1}, {"loop_amen", 3}}
	if got := Samples(code); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestTempoClash(t *testing.T) {
	for _, c := range []struct {
		code string
		bpm  float64
		want bool
	}{
		{"a: speed 2.0 >> seq 60", 112, true},
		{"a: seq 60 >> mul 0.1\nb: sin 2 >> speed 2.0", 112, true},
		{"a: speed 2.0 >> seq 60", 120, false},
		{"a: seq 60 >> sp \\bd_haus", 112, false},
		{"// speed 2.0 in a comment\na: seq 60", 112, false},
		{"a: seq ~speedy", 112, false},
	} {
		if got := TempoClash(c.code, c.bpm); got != c.want {
			t.Errorf("%q at %g: got %v", c.code, c.bpm, got)
		}
	}
}
