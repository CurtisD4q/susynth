package corpus

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/internal/live"
)

// allSamples are the programs that play nothing but glicol.org's samples,
// which no module brings: each is silent here, and says which it names.
var allSamples = map[string]bool{
	"api_plate.glicol": true, "api_sp.glicol": true, "glicol_api_sp.glicol": true, "glicol_org_samples.glicol": true,
	"glicolorg_demo_ambient_house.glicol": true, "glicolorg_demo_chaos.glicol": true, "glicolorg_tour_samples.glicol": true,
}

// aSample is a sample a program plays.
var aSample = regexp.MustCompile(`(?m)^[^/\n]*\bsp \\[\w-]`)

// Code written for glicol.org plays here, as it does there: every program in
// testdata/compat/ok plays with no refusal and no warning, makes sound and
// stays under full scale. (One that names a sample of glicol.org's is
// silent where it does, and warns of that and of nothing else.) Every
// program in testdata/compat/refused is refused for each reason its
// "// refused: ..." lines give, so a refusal is a decision made once, here.
func TestCompatOK(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each program")
	}
	files, _ := filepath.Glob("../testdata/compat/ok/*.glicol")
	if len(files) == 0 {
		t.Fatal("no programs in testdata/compat/ok")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			code, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			got := soundOf(t, string(code))
			peak := got.peak
			absent := false
			for _, n := range got.said {
				if n.Kind == "log" && n.Warn && strings.HasPrefix(n.Text, `there is no sample called \`) {
					absent = true
				} else if n.Kind == "err" || n.Warn {
					t.Errorf("line %d: %s", n.Line, n.Text)
				}
			}
			if names := aSample.MatchString(string(code)); names != absent {
				t.Errorf("it names a sample: %v, and is told one is not there: %v", names, absent)
			}
			if silent := allSamples[filepath.Base(f)]; silent && peak != 0 {
				t.Errorf("something plays in place of samples that are not here: peak %v", peak)
			} else if !silent && peak < 0.005 {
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
	files, _ := filepath.Glob("../testdata/compat/refused/*.glicol")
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
			notes, err := live.Render(engine.New(), testCache, string(code), 1, func([]float32) error { return nil })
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

var missingWhich = regexp.MustCompile(`(?m)^//\s*missing:\s*(\S+)$`)

// Every program in testdata/compat/missing plays, and names each sample its
// "// missing: ..." lines give as one there is none of, and no other.
func TestCompatMissing(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each program")
	}
	files, _ := filepath.Glob("../testdata/compat/missing/*.glicol")
	if len(files) == 0 {
		t.Fatal("no programs in testdata/compat/missing")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			code, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			got := soundOf(t, string(code))
			want := missingWhich.FindAllStringSubmatch(string(code), -1)
			ran, said := false, 0
			for _, n := range got.said {
				ran = ran || n.Kind == "ran"
				if n.Kind == "err" {
					t.Errorf("refused: %s", n.Text)
				}
				if n.Warn {
					said++
				}
			}
			if !ran || said != len(want) || said == 0 || got.peak != 0 {
				t.Errorf("it ran: %v; it warned %d times, want %d; its peak is %v", ran, said, len(want), got.peak)
			}
			for _, m := range want {
				if !slices.ContainsFunc(got.said, func(n live.Note) bool {
					return n.Warn && n.Line > 0 && strings.HasPrefix(n.Text, `there is no sample called \`+m[1]+":")
				}) {
					t.Errorf("it does not say that \\%s is not there: %+v", m[1], got.said)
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
	sets := live.Starters(glicoltest.Lang())
	if len(sets) != 5 {
		t.Fatalf("%d templates: %+v", len(sets), sets)
	}
	for _, set := range sets {
		name, code := set.Name, set.Example
		var out []float32
		notes, err := live.Render(engine.New(), testCache, code, 8, func(b []float32) error {
			out = append(out, b...)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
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
		if glicoltest.Set(code).Tempo == 0 {
			t.Errorf("%s names no tempo", name)
		}
	}
}
