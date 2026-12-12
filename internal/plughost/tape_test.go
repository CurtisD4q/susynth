package plughost

import (
	"math/rand"
	"os"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// noisy is a plug-in host that never plays the same thing twice.
type noisy struct {
	out   map[string][]float32
	notes int
}

func (n *noisy) Want(string)           {}
func (n *noisy) Preset(string, string) {}
func (n *noisy) Status(name string) plugin.Status {
	if name == "missing" {
		return plugin.Failed
	}
	return plugin.Ready
}
func (n *noisy) Note(string, bool, int, float64, int) { n.notes++ }
func (n *noisy) Set(string, string, float64, int)     {}
func (n *noisy) Quiet()                               {}
func (n *noisy) Out(name string) []float32            { return n.out[name] }
func (n *noisy) Tick(frames int) {
	n.out = map[string][]float32{}
	for _, name := range []string{"drift", "hiss"} {
		if name == "hiss" && rand.Intn(4) == 0 {
			continue // sometimes it is late and gives nothing
		}
		b := make([]float32, 2*frames)
		for i := range b {
			b[i] = rand.Float32()
		}
		n.out[name] = b
	}
}

// What plug-ins played in one render comes back the same in the next,
// block for block, the silent blocks too.
func TestTapePlaysBackWhatWasPlayed(t *testing.T) {
	tape := NewTape()
	rec := tape.Record(&noisy{})
	for _, name := range []string{"Drift", "hiss", "missing", "drift"} {
		rec.Want(name)
	}
	var want [][2][]float32
	for i := 0; i < 50; i++ {
		frames := 480 - i%7
		rec.Tick(frames)
		want = append(want, [2][]float32{append([]float32(nil), rec.Out("drift")...), append([]float32(nil), rec.Out("hiss")...)})
	}
	tape.Finish(rec)
	if tape.Err() != nil {
		t.Fatal(tape.Err())
	}
	var names []string
	for _, f := range tape.files {
		names = append(names, f.Name())
	}
	for pass := 0; pass < 2; pass++ { // it plays back as often as asked
		play := tape.Replay()
		if play.Status("DRIFT") != plugin.Ready || play.Status("missing") != plugin.Failed || play.Status("never wanted") != plugin.Failed {
			t.Fatal("each plug-in should be as ready as it was")
		}
		play.Note("drift", true, 60, 1, 0) // ignored: the sound is already made
		for i, w := range want {
			play.Tick(480 - i%7)
			for k, name := range []string{"drift", "hiss"} {
				got := play.Out(name)
				if len(got) != len(w[k]) {
					t.Fatalf("pass %d block %d %s: %d samples, want %d", pass, i, name, len(got), len(w[k]))
				}
				for j := range got {
					if got[j] != w[k][j] {
						t.Fatalf("pass %d block %d %s: sample %d differs", pass, i, name, j)
					}
				}
			}
		}
		play.Tick(480)
		if play.Out("drift") != nil {
			t.Error("past the end of the tape there is silence")
		}
	}
	tape.Close()
	for _, n := range names {
		if _, err := os.Stat(n); !os.IsNotExist(err) {
			t.Errorf("%s should be removed", n)
		}
	}
	if len(names) != 2 {
		t.Errorf("%d tape files, want one for each plug-in that played", len(names))
	}
}
