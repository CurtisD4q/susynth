package chosen

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/builtinglicol"
	"github.com/CurtisD4q/susynth/internal/glicoljs"
	"github.com/CurtisD4q/susynth/internal/glicolmodule"
	"github.com/CurtisD4q/susynth/internal/runner"
)

func wasm(t *testing.T, tmp, name, pkg string) []byte {
	t.Helper()
	out := filepath.Join(tmp, name)
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-trimpath", "-ldflags=-s -w", "-o", out, pkg)
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building %s: %v\n%s", pkg, err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The Glicol module, written from this tree, makes a set ready for its
// engine exactly as the Glicol compiled in does: every answer of the road
// from a set as written to the code the engine is given is the same, for
// every set of the library and the sets whose sound is kept.
func TestTheModuleMakesASetReadyAsTheGlicolCompiledInDoes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the module's reader and its JavaScript for WebAssembly")
	}
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "modules", Name)
	_, err := glicolmodule.WriteAll(dir, "0.0.1", glicolmodule.Files{
		Reader:   wasm(t, tmp, "reader.wasm", "github.com/CurtisD4q/susynth/internal/glicol/glicolmod"),
		Expander: wasm(t, tmp, "expander.wasm", "github.com/CurtisD4q/susynth/internal/glicoljs/glicolexpand"),
	})
	if err != nil {
		t.Fatal(err)
	}
	Seed, Start = func() int64 { return 7 }, 10*time.Minute
	defer func() { Seed, Start = nil, 0 }()
	cache := filepath.Join(tmp, "cache")
	mod, err := FromFolder(dir, cache)
	if err != nil {
		t.Fatal(err)
	}
	if byName, err := FromModule(filepath.Join(tmp, "modules"), cache); err != nil || byName.Reader().Describe().Name != Name {
		t.Fatalf("the module among those added: %v", err)
	}
	in := builtinglicol.Runner

	var files []string
	for _, glob := range []string{"../live/testdata/sound/*.glicol", "../live/testdata/compat/ok/*.glicol", "../glicol/starters/*.glicol"} {
		more, _ := filepath.Glob(glob)
		files = append(files, more...)
	}
	if len(files) != 76 { // the sets whose sound is kept (internal/live/testdata/sound.txt)
		t.Fatalf("%d sets: the library was not found", len(files))
	}
	same := func(file, what string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			g, w := strings.TrimSpace(strings.ReplaceAll(strings.Join(strings.Fields(strings.TrimSpace(sprint(got))), " "), "\n", " ")), strings.Join(strings.Fields(sprint(want)), " ")
			t.Errorf("%s: %s differs\n module: %.300s\n   in: %.300s", filepath.Base(file), what, g, w)
		}
	}
	ran := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		set := string(b)
		samples := []string{"808bd", "808sd", "guitar"}

		code, said, back, wants := mod.Expand(set, samples)
		res := glicoljs.RunSeeded(set, samples, 7)
		same(f, "the code its JavaScript gives", code, res.Code)
		if len(said) != len(res.Notes) {
			t.Errorf("%s: its JavaScript said %v from the module, and %v compiled in", filepath.Base(f), said, res.Notes)
		}
		same(f, "what its JavaScript wants", len(wants), len(res.Wants))
		if glicoljs.Has(set) {
			ran++
			if back == nil || res.Map == nil {
				t.Fatalf("%s: where its places were written: %v, %v", f, back, res.Map)
			}
			for line := 1; line <= strings.Count(code, "\n")+1; line++ {
				same(f, "the line a line was written on", back.Line(line), res.Map.Line(line))
				l1, f1, t1, x1 := back.Span(line, 2, 5, "abc")
				l2, f2, t2, x2 := res.Map.Span(line, 2, 5, "abc")
				same(f, "where a span was written", []any{l1, f1, t1, x1}, []any{l2, f2, t2, x2})
			}
		}

		same(f, "the version", mod.VersionOf(code), in.VersionOf(code))
		same(f, "its samples", mod.Samples(code), in.Samples(code))
		for _, refuse := range []int{0, 1, 2, 3} {
			// an engine that takes everything, and ones that refuse the
			// first, the second, the third code they are given
			tryer := func() func(string) error {
				n := 0
				return func(string) error {
					if n++; n == refuse {
						return errors.New("refused here\nand more")
					}
					return nil
				}
			}
			var saidMod, saidIn []string
			asked := runner.Asked{Set: set, Code: code, Section: "", Key: 2, BPM: 110, At: 0, NextBar: 4, Buses: 4}
			pm, playedMod, voicesMod := mod.Prepare(asked, tryer(), func(s string, w bool) { saidMod = append(saidMod, s) })
			pi, playedIn, voicesIn := in.Prepare(asked, tryer(), func(s string, w bool) { saidIn = append(saidIn, s) })
			same(f, "the code the engine is given", playedMod, playedIn)
			same(f, "its voices", voicesMod, voicesIn)
			same(f, "what making it ready said", saidMod, saidIn)
			same(f, "its code as notes", []any{pm.Code(), pm.Section(), pm.At(), pm.Key()}, []any{pi.Code(), pi.Section(), pi.At(), pi.Key()})
			for _, bpm := range []float64{90, 110} {
				same(f, "its steps", pm.Steps(bpm), pi.Steps(bpm))
			}
			if refuse != 0 {
				continue
			}
			same(f, "a variant", mod.Variant(set, pm, -3, 96, voicesMod, 4), in.Variant(set, pi, -3, 96, voicesIn, 4))
			same(f, "with the old set", mod.WithOld(playedMod, pm.Code(), 100), in.WithOld(playedIn, pi.Code(), 100))
			// the set played again, after what plays now
			asked.Before, asked.At = pm, 8
			pm2, played2, _ := mod.Prepare(asked, tryer(), func(string, bool) {})
			asked.Before = pi
			pi2, playedIn2, _ := in.Prepare(asked, tryer(), func(string, bool) {})
			same(f, "the code played after", played2, playedIn2)
			same(f, "whether it begins anew", pm2.Fresh(pm), pi2.Fresh(pi))
			same(f, "its steps, begun", pm2.Begun(16).Steps(110), pi2.Begun(16).Steps(110))
			same(f, "the beat it is begun on", pm2.Begun(16).At(), pi2.Begun(16).At())
			rm, ri := mod.Rescore(code, "b", 5, 110, 32, pm2, 36), in.Rescore(code, "b", 5, 110, 32, pi2, 36)
			same(f, "rescored", []any{rm.Code(), rm.Section(), rm.At(), rm.Key(), rm.Steps(110)}, []any{ri.Code(), ri.Section(), ri.At(), ri.Key(), ri.Steps(110)})

			partsMod, homesMod := mod.Split(playedMod, 4, nil)
			partsIn, homesIn := in.Split(playedIn, 4, nil)
			same(f, "its code among four engines", partsMod, partsIn)
			same(f, "where its parts are", homesMod, homesIn)
			partsMod, homesMod = mod.Split(playedMod, 3, homesMod)
			partsIn, homesIn = in.Split(playedIn, 3, homesIn)
			same(f, "its code among three engines, from four", partsMod, partsIn)
			same(f, "where its parts are then", homesMod, homesIn)
			var heard []string
			for name := range homesIn {
				heard = append(heard, name)
				same(f, "what "+name+" sings", mod.Sings(code, name), in.Sings(code, name))
				same(f, "the notes of "+name, mod.Pitches(code, name), in.Pitches(code, name))
			}
			same(f, "the old names", mod.OldNames(heard), in.OldNames(heard))
			for _, name := range heard {
				wm, om := mod.OldPart(in.OldNames(heard)[name])
				wi, oi := in.OldPart(in.OldNames(heard)[name])
				same(f, "the part an old part was", []any{wm, om}, []any{wi, oi})
			}
			same(f, "its samples renamed", mod.RenameSamples(code, map[string]string{"808bd": "kick_1", "guitar": "g"}), in.RenameSamples(code, map[string]string{"808bd": "kick_1", "guitar": "g"}))
		}
	}
	if ran < 3 {
		t.Errorf("%d sets with JavaScript: the test ran too few", ran)
	}
	same("", "its own sound", mod.OwnSound(), in.OwnSound())
	for _, v := range []string{"", "0.13.5"} {
		same("", "what it says of code it fails on", mod.Failed(v, "unreachable"), in.Failed(v, "unreachable"))
	}
	refused := &runner.Refusal{Text: "a sample could not be given"}
	lm, tm, okm := mod.Explain("a: sin 440", refused)
	li, ti, oki := in.Explain("a: sin 440", refused)
	same("", "a refusal explained", []any{lm, tm, okm}, []any{li, ti, oki})
	if _, _, ok := mod.Explain("a: sin 440", errors.New("the engine fell over")); ok {
		t.Error("an error that is no refusal was explained as one")
	}
}

func sprint(v any) string    { return strings.TrimSpace(strings.ReplaceAll(fmtSprint(v), "\n", " ")) }
func fmtSprint(v any) string { return fmt.Sprintf("%v", v) }
