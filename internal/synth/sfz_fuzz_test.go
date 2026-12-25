package synth

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An SFZ instrument is a text file from anywhere. Whatever is in it,
// reading it is an error or an instrument, and what the instrument gives
// for a note is numbers a voice can play. (A line that begins with # reads
// or defines something else and is left out here: the text itself is what
// is tried.)
func FuzzSFZText(f *testing.F) {
	for _, seed := range []string{
		"<region> sample=a.wav key=60\n",
		"<control> default_path=./ set_cc1=64\n<global> volume=-6 ampeg_release=0.5\n<group> lovel=1 hivel=64 seq_length=2\n<region> sample=a.wav seq_position=1 lokey=c3 hikey=c5 pitch_keycenter=c4\n<region> sample=a.wav seq_position=2\n",
		"<region> sample=a.wav offset=99999999999 end=-1 loop_mode=loop_continuous loop_start=5 loop_end=1 tune=1e308 transpose=-1e308\n",
		"<region> sample=a.wav amplitude=1e300 volume=1e300 pan=nan amp_veltrack=inf\n",
		"<region> sample=../../../../etc/passwd\n<region> sample=/etc/passwd\n<region> sample=*sine\n",
		"<region> sample=a.wav seq_length=-1 seq_position=0 lorand=2 hirand=-2\n",
		"<region>", "=", "<<>>", "sample=", "",
	} {
		f.Add(seed, 60.0, 0.8)
	}
	f.Fuzz(func(t *testing.T, text string, key, vel float64) {
		if len(text) > 20000 || math.IsNaN(key) || math.IsNaN(vel) {
			return
		}
		for _, l := range strings.Split(text, "\n") {
			if strings.Contains(l, "#") {
				return
			}
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.wav"), wavBytes(48000, 1, 16, 64, func(i int) int32 { return int32(i) }), 0o644); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "x.sfz")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		z, err := readSFZ(path, "@sfzfuzz")
		if err != nil {
			return
		}
		key = math.Max(0, math.Min(127, key))
		for range 3 {
			notes := z.Play(key, vel, 0.5)
			if len(notes) > 8 {
				t.Fatalf("one note plays %d samples", len(notes))
			}
			for _, n := range notes {
				for what, v := range map[string]float64{"start": n.Start, "finish": n.Finish, "loop start": n.LoopA, "loop end": n.LoopB} {
					if math.IsNaN(v) || v < 0 || v > 1 {
						t.Fatalf("a note's %s is %v of its sample\n%s", what, v, text)
					}
				}
				if math.IsNaN(n.Gain) || math.IsNaN(n.Pan) || n.Pan < -1 || n.Pan > 1 || n.Attack < 0 || n.Release < 0 {
					t.Fatalf("a note is not one a voice can play: %+v\n%s", n, text)
				}
			}
		}
	})
}
