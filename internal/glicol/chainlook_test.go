package glicol

import (
	"strings"
	"testing"
)

func TestChainLook(t *testing.T) {
	set := `// bpm 120
// bus hall reverb room 0.8
// chords Gm Eb
// bass plays sfz bass
// bass gain +3 dB
// bass through distortion distort 0.4
// bass through reverb mix 0.2 off
// bass sends 0.3 to hall
// bass ducks under kick 0.5
// bass slide 0.2
// bass pad arp up 16ths
bass: seq 36 _ 39 43 >> sawsynth 0.01 0.3 >> mul 0.3
pad: seq 60 >> sawsynth 0.1 1
kick: seq 60 >> bd 0.1`
	l := Parse(set).Look("bass")
	if l.Plays == nil || l.Plays.Name != "bass" || !l.Plays.SFZ || l.Gain == nil || l.Gain.DB != 3 || len(l.FX) != 2 || !l.FX[1].Off ||
		l.Sends["hall"].Level != 0.3 || l.Duck == nil || l.Duck.Key != "kick" || l.Slide == nil || l.Slide.Glide != 0.2 ||
		l.Arp == nil || !l.Shared[l.Arp.Line] || l.Own != "seq 36 _ 39 43 >> sawsynth 0.01 0.3 >> mul 0.3" || len(l.Buses) != 1 {
		t.Fatalf("%+v", l)
	}
	r := Parse(set).Rewrite()
	r.PutLine(l.Gain.Line, "bass", "bass gain -2 dB")
	r.PutLine(l.Duck.Line, "bass", "")
	r.PutLine(0, "bass", "bass strum 20ms")
	r.BypassFX(l.FX[0])
	got := r.Text()
	for _, w := range []string{"// bass gain -2 dB\n", "// bass strum 20ms\nbass: seq", "distort 0.4 off\n"} {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in\n%s", w, got)
		}
	}
	if strings.Contains(got, "ducks") {
		t.Error("the duck stays")
	}
	l = Parse(got).Look("bass")
	r = Parse(got).Rewrite()
	r.BypassFX(l.FX[1])
	r.SwapLines(l.FX[0].Line, l.FX[1].Line)
	if got := r.Text(); !strings.Contains(got, "// bass through reverb mix 0.2\n// bass through distortion distort 0.4 off\n") {
		t.Errorf("%s", got)
	}
	if ms := Mistakes(r.Text()); len(ms) != 0 {
		t.Errorf("%+v", ms)
	}
}
