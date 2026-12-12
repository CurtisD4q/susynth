package live

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// Code written for glicol.org plays here, as it does there: every program in
// testdata/compat/ok plays with no refusal and no warning, makes sound and
// stays under full scale. Every program in testdata/compat/refused is
// refused for the reason its first line gives ("// refused: ..."), so a
// refusal is a decision made once, here.
func TestCompatOK(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each program")
	}
	files, _ := filepath.Glob("testdata/compat/ok/*.glicol")
	if len(files) == 0 {
		t.Fatal("no programs in testdata/compat/ok")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			code, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var peak float32
			notes, err := Render(engine.New(), testCache, string(code), 4, func(b []float32) error {
				for _, x := range b {
					if x != x {
						t.Fatal("not a number in the sound")
					}
					peak = max(peak, x, -x)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range notes {
				if n.Kind == "err" || n.Warn {
					t.Errorf("line %d: %s", n.Line, n.Text)
				}
			}
			if peak < 0.005 {
				t.Errorf("silent: peak %v", peak)
			}
			if peak >= 1 {
				t.Errorf("peak %v: at or over full scale", peak)
			}
		})
	}
}

var refusedWhy = regexp.MustCompile(`(?m)^//\s*refused:\s*(.+)$`)

func TestCompatRefused(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each program")
	}
	files, _ := filepath.Glob("testdata/compat/refused/*.glicol")
	if len(files) == 0 {
		t.Fatal("no programs in testdata/compat/refused")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			code, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			m := refusedWhy.FindStringSubmatch(string(code))
			if m == nil {
				t.Fatal(`no "// refused: why" line`)
			}
			notes, err := Render(engine.New(), testCache, string(code), 1, func([]float32) error { return nil })
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, n := range notes {
				if n.Kind == "err" {
					said = append(said, n.Text)
				}
			}
			if !strings.Contains(strings.Join(said, "\n"), strings.TrimSpace(m[1])) {
				t.Errorf("refused with %q, want %q", said, m[1])
			}
		})
	}
}
