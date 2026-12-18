package live

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/templates"
)

// Code written for glicol.org plays here, as it does there: every program in
// testdata/compat/ok plays with no refusal and no warning, makes sound and
// stays under full scale. Every program in testdata/compat/refused is
// refused for each reason its "// refused: ..." lines give, so a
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
						return errors.New("not a number in the sound")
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
			why := refusedWhy.FindAllStringSubmatch(string(code), -1)
			if len(why) == 0 {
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
			for _, m := range why { // every reason is given, all in one run
				if !strings.Contains(strings.Join(said, "\n"), strings.TrimSpace(m[1])) {
					t.Errorf("refused with %q, want %q", said, m[1])
				}
			}
		})
	}
}

// The template sets a new sets folder starts with all play, on both sides,
// with nothing to say against them, and are not so loud the limiter has to
// hold them all the time.
func TestTheTemplateSetsPlay(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each set")
	}
	names := templates.Names()
	if len(names) != 5 {
		t.Fatalf("%d templates: %v", len(names), names)
	}
	for _, name := range names {
		code, err := templates.Read(name)
		if err != nil {
			t.Fatal(err)
		}
		out, notes, _ := render(t, code, 8)
		for _, n := range notes {
			if n.Kind == "err" || n.Warn {
				t.Errorf("%s line %d: %s", name, n.Line, n.Text)
			}
		}
		var l, r, over float64
		for i := 0; i+1 < len(out); i += 2 {
			l, r = max(l, math.Abs(float64(out[i]))), max(r, math.Abs(float64(out[i+1])))
			if math.Abs(float64(out[i])) > 0.98 {
				over++
			}
		}
		if l < 0.3 || r < 0.3 || over > float64(len(out))/2000 {
			t.Errorf("%s: left %.2f right %.2f, %v samples at full scale", name, l, r, over)
		}
		if _, ok := glicol.BPM(code); !ok {
			t.Errorf("%s names no tempo", name)
		}
	}
}
