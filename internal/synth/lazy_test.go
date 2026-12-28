package synth

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/susynth/internal/testsamples"
)

// The samples folder is listed from file headers and each file is read the
// first time it plays; when too much is loaded the oldest is let go.
func TestSamplesLoadLazily(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	os.Mkdir(kit, 0o755)
	for _, n := range []string{"a", "b", "c"} {
		monoWAV(t, kit, n)
	}
	flacData, err := testsamples.Set{}.FLAC(testsamples.Kick)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(kit, "d.flac"), flacData, 0o644)
	banks, files, err := LoadSamples(dir)
	if err != nil || banks != 1 || files != 4 {
		t.Fatalf("%d banks %d files %v", banks, files, err)
	}
	b := Banks()[0]
	for _, s := range b.Samples {
		if s.Data != nil {
			t.Errorf("%s was read before it played", s.Name)
		}
	}
	if sec := b.Samples[0].Seconds(); sec != 0.25 { // 12000 frames at 48 kHz
		t.Errorf("length from the header: %v", sec)
	}
	if sm, err := GlicolSample("kit_3"); err != nil || sm == nil || b.Samples[3].Data == nil {
		t.Fatalf("flac in a bank: %v %v", sm, err)
	}

	old := maxLoaded
	defer func() { maxLoaded = old }()
	maxLoaded = preparedFloats(12000, 48000, false) + 10 // room for one WAV
	for i := 0; i < 3; i++ {
		name := "kit"
		if i > 0 {
			name = fmt.Sprintf("kit_%d", i)
		}
		if _, err := GlicolSample(name); err != nil {
			t.Fatal(err)
		}
	}
	held := 0
	for _, s := range b.Samples[:3] {
		if s.Data != nil {
			held++
		}
	}
	if held != 1 || b.Samples[2].Data == nil {
		t.Errorf("%d samples held; the newest should be the one kept", held)
	}
	if v, err := New("kit:0", 48000, 0, 0, Params{Gain: 1, Speed: 1}, 1); err != nil || v.k != kSample {
		t.Errorf("a let-go sample didn't come back: %v", err)
	}
}
