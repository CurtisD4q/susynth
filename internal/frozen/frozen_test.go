// Package frozen holds two small modules as they were built to interface 1
// (docs/design/module-interface-1.md), with a set and what it gave. Every susynth after
// that adds them, plays the set, and has to get the same: this finds a change in what
// something means, which the bytes that kit/testdata/interface-1 holds do not.
//
// And it has the same two with something in every place that this susynth does not know.
package frozen

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/fxhost"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/langhost"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/voicehost"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/lang"
)

const (
	kept   = "testdata/interface-1"
	source = "internal/frozen/testdata/source"
)

// sums are those of the files in kept. From the release of susynth 2.1.0 on, which has
// interface 1 first, none of them is ever changed. Until then WRITE_INTERFACE=1 builds them
// anew.
var sums = map[string]string{
	"reader.wasm.gz":        "5bdfdc1c4325b1d0ec16d3c04438f4d78e420de1d67b77486b05247593ddf807",
	"helper-linux-amd64.gz": "0914d58ae5bc65ecdc9bdd7af2b112579c8da38fb72a709e953a6c781ef560f1",
	"reader-gave.txt":       "b8b4ca1cff55520888cc51c66c68838f02a70f29badc27cb7361551e41349ff5",
	"helper-gave.txt":       "e2889207701a0886c912fe3e18f3eb882b93cda3c4e4b4830d9315e8b0e70f4e",
	"every-line.txt":        "5a2c5ec6fdde6726252d8956661dffbd0294d11a4834f3979ee2be0a5def2c8a",
}

var writing = os.Getenv("WRITE_INTERFACE") != ""

// A set that has all in it that the modules do, and the same changed as it plays.
const set = `# all of it
tempo 120

lead:
  play 60 on organ for 0.5 level 0.8 vowel 1
  rest 0.5
  play 60 on organ for 0.5 level 0.8 vowel 2
  rest 0.5
  pick 64 67 71 for 1 level 0.6 pan -0.5
  turn level 0.1 level_slide 0.4
  rest 1
kick:
  hit thud level 0.9
  rest 1
mine:
  hit mine level 0.5
  rest 2
wet:
  through tremble depth 0.8 rate 3
  play 72 on organ for 1
  rest 0.5
  turn it all depth 0.2
  rest 0.5
  through echo time 0.2
  play 48
  rest 1
  turn it all kill 1
  rest 1
  dry
answer:
  hear go
  play it on organ level 0.7
  say you called
out:
  say midi 144 60 100
  say osc /trigger/kick 1.5 loud
  rest 0.5
  say midi 128 60 0
  rest 1.5
odd:
  hit nothing
  play 60 on nobody
  rest 4
`

var changed = strings.Replace(strings.Replace(set, "tempo 120", "tempo 90", 1), "  hit thud level 0.9\n", "  hit tick\n", 1)

// Its mistakes stop it.
const wrong = "tempo 9\nlead:\n  play 60\nrest\n"

func gzipped(t *testing.T, name string) []byte {
	t.Helper()
	f, err := os.Open(filepath.Join(kept, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func built(t *testing.T, out, tag string, env []string, flags ...string) []byte {
	t.Helper()
	flags = append(flags, "-trimpath", "-ldflags=-s -w", "-tags="+tag)
	b, err := os.ReadFile(filepath.Join(knocktest.Built(t, "frozen", source, out, env, flags...), out))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func reader(t *testing.T, tag string) []byte {
	return built(t, "reader.wasm", tag, []string{"GOOS=wasip1", "GOARCH=wasm"}, "-buildmode=c-shared")
}

func helper(t *testing.T, tag string) []byte { return built(t, "helper", tag, nil) }

// folder is a module of one file in a folder of its own. more is what else its
// module.json says.
func folder(t *testing.T, kind, file string, b []byte, more string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "rounds")
	role, form := "reader", 1
	if kind == "both" {
		role, form = modules.HelperRole(runtime.GOOS, runtime.GOARCH), 2
		more += `"voices":true,`
	}
	says := fmt.Sprintf(`{"susynth":%d,"name":"rounds","kind":"%s","version":"1","extensions":[".rounds"],%s"files":{"%s":{"name":"%s","sha256":"%x"}}}`,
		form, kind, more, role, file, sha256.Sum256(b))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{file: b, modules.ManifestFile: []byte(says)} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// added adds the module in a folder where susynth looks for modules, all of it the
// test's own, with a sample of the person's own.
func added(t *testing.T, from string) modules.Module {
	t.Helper()
	data := t.TempDir()
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CACHE", filepath.Join(data, "cache"))
	m, err := modules.Add(modules.Dir(), from, false)
	if err != nil {
		t.Fatal(err)
	}
	var wav bytes.Buffer
	const frames, sides, rate = 9600, 2, 48000
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+4*frames))
	wav.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(sides), uint32(rate), uint32(rate * 4), uint16(4), uint16(16)} {
		binary.Write(&wav, binary.LittleEndian, v)
	}
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(4*frames))
	for i := range frames { // half as loud on the right, and dying away
		x := 16000 * math.Sin(2*math.Pi*220*float64(i)/rate) * (1 - float64(i)/frames)
		binary.Write(&wav, binary.LittleEndian, [2]int16{int16(x), int16(x / 2)})
	}
	if err := os.MkdirAll(filepath.Join(data, "samples"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "samples", "mine.wav"), wav.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := synth.LoadSamples(filepath.Join(data, "samples")); err != nil {
		t.Fatal(err)
	}
	return m
}

func line(out *strings.Builder, what string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b = []byte(err.Error())
	}
	fmt.Fprintf(out, "%s: %s\n", what, b)
}

// talk is all that a language answers, asked as susynth asks it.
func talk(t *testing.T, r *modhost.Reader) string {
	t.Helper()
	var out strings.Builder
	line(&out, "of itself", r.Describe())
	line(&out, "reads", r.Read(set))
	line(&out, "reads wrong", r.Read(wrong))
	p, err := modhost.Notes(r)
	if err != nil {
		t.Fatal(err)
	}
	run := func(what string, x lang.Run) {
		m, err := p.Run(x)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		line(&out, what, m)
	}
	until := func(to float64) {
		for upTo, n := 0.0, 0; upTo < to; n++ {
			g, err := p.Until(to, 7)
			if err != nil || n > 100 {
				t.Fatalf("until %v: %v", to, err)
			}
			for _, e := range g.Events {
				line(&out, "gives", e)
			}
			upTo = g.UpTo
		}
		fmt.Fprintf(&out, "given until %v\n", to)
	}
	here := lang.Run{Code: set, Tempo: 100, Samples: []string{"mine", "thud", "tick"}, Voices: []string{"bell", "organ"}}
	run("run", here)
	until(1)
	for _, c := range []lang.Came{
		{At: 1.2, Kind: lang.CameCue, Name: "go", Values: []lang.Value{{Number: 72}}},
		{At: 1.3, Kind: "later", Name: "go"},
	} {
		if err := p.Came(c); err != nil {
			t.Errorf("came: %v", err)
		}
	}
	until(2.6)
	here.Code, here.At = wrong, 3
	run("run wrong", here)
	here.Code = changed
	run("run changed", here)
	until(4)
	if err := p.Stop(4.2, "lead"); err != nil {
		t.Errorf("stop: %v", err)
	}
	until(6)
	here.Code, here.At, here.Afresh = set, 6, true
	run("run afresh", here)
	until(6.5)
	return out.String()
}

// sound is what the set is as it is played with the module's own voices: the notes, what
// is said, and how loud each part is on either side in each tenth of a second.
func sound(t *testing.T, m modules.Module, r *modhost.Reader, host *langhost.Host) string {
	t.Helper()
	voices := voicehost.Of(m, func(text string) { t.Log(text) })
	defer voices.Close()
	run := ahead.Runner(r.Lang(), func() (lang.NotePlayer, io.Closer, error) {
		r, err := modhost.OpenBeside(m, host, modhost.Options{Once: true})
		if err != nil {
			return nil, nil, err
		}
		np, err := modhost.Notes(r)
		return np, r, err
	}, ahead.Options{Limit: 30 * time.Second, Samples: synth.SampleNames, Lengths: synth.SampleLengths, Sound: voices.Open})
	p, err := run.Engine().Start(lang.Options{SampleRate: 48000})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.(runner.Unheard).Unheard(true)
	if err := p.Update(set); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for tenth := range 50 {
		peaks := map[string][2]float64{}
		for at := 0; at < 4800; at += 480 {
			b, err := p.Render(480)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range b.Notes {
				fmt.Fprintf(&out, "note: %d %s line %d %s %s %.2f %.3f s level %.2f sounded %v\n", tenth*4800+at+n.Frame, n.Part, n.Line, n.Voice, n.Drum, n.Pitch, n.Length, n.Level, n.Sounded)
			}
			for _, x := range b.Sent {
				line(&out, fmt.Sprintf("sent: %d", tenth*4800+at+x.Frame), x.Event)
			}
			for i, part := range b.Parts {
				peak := peaks[part]
				for j, x := range b.Sound[i] {
					peak[j%2] = max(peak[j%2], math.Abs(float64(x)))
				}
				peaks[part] = peak
			}
		}
		for _, part := range slices.Sorted(maps.Keys(peaks)) {
			fmt.Fprintf(&out, "peak: %.1f %s %.4f %.4f\n", float64(tenth)/10, part, peaks[part][0], peaks[part][1])
		}
	}
	for _, e := range p.(interface{ Said() []lang.Event }).Said() {
		line(&out, "said", e)
	}
	return out.String()
}

// effects is what the module's effects do.
func effects(t *testing.T) string {
	t.Helper()
	m := fxhost.FromModules(modules.Dir)
	defer m.Close()
	var out strings.Builder
	line(&out, "effects", m.Names())
	for _, name := range []string{"test_gain", "test_key"} {
		u := m.New(name, 48000, map[string]float64{"hz": 250})
		if u == nil {
			t.Fatalf("no %s: %v", name, m.Notes())
		}
		defer fxhost.Free(u)
		in, got := []float32{0.8, -0.4, 0.2, 0}, make([]float32, 4)
		show := func(what string) {
			u.Process(got, in)
			line(&out, name+", "+what, []any{m.DefaultMix(name), got, u.KillDelay()})
		}
		show("hz 250")
		u.Set(map[string]float64{"gain": 2})
		show("gain 2")
		if k, ok := u.(fx.Keyed); ok {
			k.SetKey([]float32{0.1, 0.2, 0.3, 0.4})
			show("listening")
		}
		show("after")
	}
	return out.String()
}

// apart is the first line that differs. Two peaks are the same where they are so to
// 0.002: a processor may work a sine out otherwise in its last bit.
func apart(got, want string) string {
	a, b := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(a), len(b)) {
		x, y := "(nothing)", "(nothing)"
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y && !near(x, y) {
			return fmt.Sprintf("line %d\n got  %s\n want %s", i+1, x, y)
		}
	}
	return ""
}

func near(x, y string) bool {
	a, b := strings.Fields(x), strings.Fields(y)
	if len(a) != 5 || len(b) != 5 || a[0] != "peak:" || !slices.Equal(a[:3], b[:3]) {
		return false
	}
	for i := 3; i < 5; i++ {
		v, err1 := strconv.ParseFloat(a[i], 64)
		w, err2 := strconv.ParseFloat(b[i], 64)
		if err1 != nil || err2 != nil || math.Abs(v-w) > 0.002 {
			return false
		}
	}
	return true
}

// ofReader and ofHelper are all that a module gives.
func ofReader(t *testing.T, from string) string {
	r, err := modhost.Open(t.Context(), added(t, from), modhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	return talk(t, r)
}

func ofHelper(t *testing.T, from string) string {
	m := added(t, from)
	host := langhost.Of(m, func(text string) { t.Log(text) })
	defer host.Close()
	r, err := modhost.OpenBeside(m, host, modhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	said := talk(t, r)
	return said + sound(t, m, r, host) + effects(t)
}

func write(t *testing.T, name string, b []byte) {
	t.Helper()
	if strings.HasSuffix(name, ".gz") {
		var z bytes.Buffer
		w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		w.Write(b)
		w.Close()
		b = z.Bytes()
	}
	if err := os.MkdirAll(kept, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kept, name), b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%q: %q,", name, fmt.Sprintf("%x", sha256.Sum256(b)))
}

// The modules that are kept give what they gave.
func TestTheFrozenModules(t *testing.T) {
	theirs := "helper-" + runtime.GOOS + "-" + runtime.GOARCH + ".gz"
	if writing {
		write(t, "reader.wasm.gz", reader(t, ""))
		write(t, theirs, helper(t, ""))
	} else {
		for name, sum := range sums {
			b, err := os.ReadFile(filepath.Join(kept, name))
			if got := fmt.Sprintf("%x", sha256.Sum256(b)); err != nil || got != sum {
				t.Errorf("%s is not as it was frozen (%v): %s", name, err, got)
			}
		}
		if files, _ := os.ReadDir(kept); len(files) != len(sums) {
			t.Errorf("%d files are kept, and %d sums", len(files), len(sums))
		}
	}
	same := func(name, got string) {
		t.Helper()
		if writing {
			write(t, name, []byte(got))
			return
		}
		want, err := os.ReadFile(filepath.Join(kept, name))
		if err != nil {
			t.Fatal(err)
		}
		if at := apart(got, string(want)); at != "" {
			t.Errorf("a module built to interface 1 gives something else now (%s): %s", name, at)
		}
	}
	t.Run("a reader", func(t *testing.T) {
		same("reader-gave.txt", ofReader(t, folder(t, "language", "reader.wasm", gzipped(t, "reader.wasm.gz"), "")))
	})
	t.Run("a helper", func(t *testing.T) {
		if _, err := os.Stat(filepath.Join(kept, theirs)); err != nil {
			t.Skip("none is kept for this kind of computer")
		}
		same("helper-gave.txt", ofHelper(t, folder(t, "both", "helper", gzipped(t, theirs), "")))
	})
}

// The same modules with a field, a kind, an ability, an option and a word of module.json
// in every place that this susynth does not know, and its own kit given as many: all the
// rest is as without them.
func TestWhatThisSusynthDoesNotKnow(t *testing.T) {
	const more = `"later":{"deep":[1,"two",null]},"x-mine":true,`
	t.Run("a reader", func(t *testing.T) {
		want := ofReader(t, folder(t, "language", "reader.wasm", reader(t, ""), ""))
		if at := apart(ofReader(t, folder(t, "language", "reader.wasm", reader(t, "strange"), more)), want); at != "" {
			t.Error(at)
		}
	})
	t.Run("a helper", func(t *testing.T) {
		if !fxhost.Supported() {
			t.Skip("no memory two programs share")
		}
		want := ofHelper(t, folder(t, "both", "helper", helper(t, ""), ""))
		if at := apart(ofHelper(t, folder(t, "both", "helper", helper(t, "strange"), more)), want); at != "" {
			t.Error(at)
		}
	})
}
