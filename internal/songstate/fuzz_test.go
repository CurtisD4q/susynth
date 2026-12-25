package songstate

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// A state file comes with a song, from whoever made it. Whatever is in it,
// it is read or refused, and a mix it gives leaves the engine making
// sound that is numbers, and no louder than full scale.
func FuzzRead(f *testing.F) {
	for _, seed := range []string{
		`{"version":1,"mix":{"master":{"volume":0.8},"tracks":{"k":{"level":0.5,"filter":3}}}}`,
		`{"version":1,"mix":{"master":{"volume":1e300,"drive":1e300,"hpf":-1e300,"lpf":1e-300,"limiter":0,"mono":1,"swap":7},"tracks":{"k":{"level":1e300,"filter":-1000000000}}}}`,
		`{"version":1,"mix":{"master":{"volume":-5,"drive":-1,"hpf":1e9,"lpf":0,"nonsense":3},"tracks":{"":{"level":-1}}}}`,
		`{"version":1,"undo":[{"text":"x","row":-1,"col":99999999999}],"view":{"row":-9,"top":1e9}}`,
		`{"version":1,"plugins":{"a":{"id":"b","state":"AAAA"}},"snapshots":{"x":{}}}`,
		`{"version":2}`, `{"version":1}`, `{}`, `[]`, `null`, ``,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		path := filepath.Join(t.TempDir(), "x.state")
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := Read(path)
		if err != nil {
			return
		}
		if s == nil {
			t.Fatal("no state and no error")
		}
		s.Undo, s.Redo = TrimHistory(s.Undo, s.Redo, MaxUndoBytes)
		e := engine.New()
		s.Mix.Apply(e)
		e.PlayPreview([]float32{0.5, -0.5, 0.5, -0.5}, []float32{0.5, -0.5, 0.5, -0.5})
		for range 3 {
			for _, v := range e.Render(480) {
				if math.IsNaN(float64(v)) || v > 1 || v < -1 {
					t.Fatalf("the sound is %v with the mix of %s", v, b)
				}
			}
		}
	})
}
