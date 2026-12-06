package plugin

import (
	"fmt"
	"math"
	"testing"
)

func TestShapeOf(t *testing.T) {
	words := func(ws ...string) func(float64) (string, bool) { // 0..1 cut into equal parts
		return func(v float64) (string, bool) {
			return ws[min(len(ws)-1, int(v*float64(len(ws))))], true
		}
	}
	for _, c := range []struct {
		name string
		p    Param
		text func(float64) (string, bool)
		kind ShapeKind
		opts string
	}{
		{"a slider with no words", Param{Max: 1}, nil, Continuous, ""},
		{"a slider in Hz", Param{Max: 1}, func(v float64) (string, bool) { return fmt.Sprintf("%.1f Hz", 20+v*20000), true }, Continuous, ""},
		{"a slider shown as whole percents", Param{Max: 1}, func(v float64) (string, bool) { return fmt.Sprintf("%.0f%%", v*100), true }, Steps, ""},
		{"a slider shown as whole Hz", Param{Max: 1}, func(v float64) (string, bool) { return fmt.Sprintf("%.0f Hz", 20+v*20000), true }, Continuous, ""},
		{"a list whose last value is the very end (LSP)", Param{Max: 1, Flags: FlagStepped}, func(v float64) (string, bool) { return []string{"Peak", "RMS", "LPF", "SMA"}[int(v*3+1e-9)], true }, Options, "Peak RMS LPF SMA"},
		{"stepped, two values", Param{Max: 1, Flags: FlagStepped}, nil, Toggle, "off on"},
		{"stepped, with names", Param{Max: 2, Flags: FlagStepped}, func(v float64) (string, bool) { return []string{"None", "8 bit", "12 bit"}[int(v)], true }, Options, "None 8 bit 12 bit"},
		{"stepped numbers, few", Param{Min: -2, Max: 2, Flags: FlagStepped}, func(v float64) (string, bool) { return fmt.Sprintf("%+.0f", v), true }, Options, "-2 -1 +0 +1 +2"},
		{"stepped numbers, many", Param{Max: 99, Flags: FlagStepped}, func(v float64) (string, bool) { return fmt.Sprint(v), true }, Steps, ""},
		{"stepped 0 to 1 that is a list (LSP)", Param{Max: 1, Flags: FlagStepped}, words("Peak", "RMS", "LPF", "SMA"), Options, "Peak RMS LPF SMA"},
		{"stepped, two named values", Param{Max: 1, Flags: FlagStepped}, func(v float64) (string, bool) { return []string{"Feed-forward", "Feed-back"}[int(v)], true }, Options, "Feed-forward Feed-back"},
		{"0 to 1 that is 0 to 99 in whole numbers", Param{Max: 1}, func(v float64) (string, bool) { return fmt.Sprint(math.Round(v * 99)), true }, Steps, ""},
		{"VST3 steps of a 0 to 1 control", Param{Max: 1, Steps: 3}, func(v float64) (string, bool) { return []string{"LP", "BP", "HP", "Notch"}[int(math.Round(v*3))], true }, Options, "LP BP HP Notch"},
		{"0 to 1, undeclared, with a few words", Param{Max: 1}, words("Saw", "Square", "Triangle", "Noise"), Options, "Saw Square Triangle Noise"},
		{"0 to 1, undeclared, on and off", Param{Max: 1}, words("Off", "On"), Toggle, "Off On"},
		{"0 to 1, undeclared, whole numbers", Param{Max: 1}, words("-1", "0", "1"), Options, "-1 0 1"},
		{"0 to 1, one decimal: a slider", Param{Max: 1}, func(v float64) (string, bool) { return fmt.Sprintf("%.1f", v), true }, Continuous, ""},
	} {
		s := ShapeOf(c.p, c.text)
		got := ""
		for i, o := range s.Options {
			if i > 0 {
				got += " "
			}
			got += o.Label
		}
		if s.Kind != c.kind || (c.opts != "" && got != c.opts) {
			t.Errorf("%s: %q with %q, want %q with %q", c.name, s.Kind, got, c.kind, c.opts)
		}
	}
	// an undeclared option's value is the middle of its run; the ends are the ends
	s := ShapeOf(Param{Max: 1}, words("A", "B", "C", "D"))
	if s.Options[0].Value != 0 || s.Options[3].Value != 1 || math.Abs(s.Options[1].Value-1.0/3) > 0.01 {
		t.Errorf("values %v", s.Options)
	}
	if s.Nearest(0.4) != 1 {
		t.Error("the nearest option to 0.4 is B")
	}
}

// hz is a plug-in that shows its one 0 to 1 control in Hz, on a curve,
// and cannot read words itself.
type hz struct{ Instance }

func (hz) ValueText(id uint32, v float64) (string, bool) {
	return fmt.Sprintf("%.1f Hz", 20*math.Pow(1000, v)), true
}

// A typed value is in the plug-in's own terms: the value whose words say
// that number is found, when the plug-in cannot read words itself.
func TestValueFromText(t *testing.T) {
	p := Param{ID: 1, Max: 1}
	v, ok := ValueFromText(hz{}, p, "440")
	if got, _ := (hz{}).ValueText(1, v); !ok || got != "440.0 Hz" {
		t.Errorf("440: %v, shown as %q (%v)", v, got, ok)
	}
	for _, bad := range []string{"5", "30000", "loud", ""} {
		if _, ok := ValueFromText(hz{}, p, bad); ok {
			t.Errorf("%q is not a value from 20 to 20000 Hz", bad)
		}
	}
}
