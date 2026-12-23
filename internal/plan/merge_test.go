package plan

import (
	"strings"
	"testing"
)

func TestMerge(t *testing.T) {
	const was = "# mine\ntempo: 90\nkey: A minor   (guess: \"sad\")\n\nsection a 8 bars\n  parts: bass\n  chords: Am F   (rolled)\n\npart bass\n  sound: sine\n  rhythm: R _   (guess: \"x\")\n\nmotif m: A4 _\n"
	for _, c := range []struct{ name, piece, want, not, asked, err string }{
		{"bass", "rhythm: R _ R _   (guess: \"y\")\nlength: 80%", "  sound: sine\n  rhythm: R _ R _   (guess: \"y\")\n  length: 80%\n\nmotif m", "\"x\"", "", ""},
		{"bass", "sound: saw   (guess: \"y\")", "  sound: saw   (guess", "sine", "sound: sine", ""},
		{"bass", "sound: saw", "  sound: saw\n", "sine", "", ""},
		{"bass", "rhythm:", "  sound: sine\n\nmotif", "rhythm", "", ""},
		{"lead", "sound: bell", "motif m: A4 _\npart lead\n  sound: bell\n", "", "", ""},
		{"bass", "section a\nbass level: -2 dB", "(rolled)\n  bass level: -2 dB\n\npart bass", "", "", ""},
		{"bass", "section b 4 bars\n  parts: bass\nmotif m: C5 _", "motif m: C5 _\nsection b 4 bars\n  parts: bass\n", "A4", "", ""},
		{"bass", "song\nswing: 55%\ntempo: 92", "tempo: 92\nkey: A minor   (guess: \"sad\")\nswing: 55%\n\nsection", "90", "", ""},
		{"bass", "section a\nchords: Dm", "", "", "", "chance's"},
		{"bass", "section z\nlevel: -2 dB", "", "", "", "how long"},
		{"bass", "make it nice", "", "", "", "not a line"},
		{"bass", "", was, "", "", ""},
	} {
		got, asked, err := Merge(was, c.name, c.piece)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%q: %v", c.piece, err)
			}
			continue
		}
		if err != nil || !strings.Contains(got, c.want) || c.not != "" && strings.Contains(got, c.not) || strings.Join(asked, "|") != c.asked || !strings.HasPrefix(got, "# mine\n") {
			t.Errorf("%q: %v, asked %q\n%s", c.piece, err, asked, got)
		}
	}
}
