package corpus

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/templates"
)

// The sound of every set the program carries is written down, in
// ../testdata/sound.txt, so a change that was not meant to change the sound
// is caught: the programs of ../testdata/compat/ok, the sets of
// ../testdata/sound (which use every kind of comment), the template sets and
// the examples. After a change that is meant to change the sound:
//
//	go test ./internal/live/corpus -run TestTheSoundOfEverySetIsAsItWas -update
var update = flag.Bool("update", false, "rewrite ../testdata/sound.txt")

const (
	soundFile    = "../testdata/sound.txt"
	soundSeconds = 4                     // how long each set is rendered
	soundWindow  = engine.SampleRate / 2 // frames in each window of a shape
	// shapeSlack is how far a window's level may be from the one written
	// down. Go's arithmetic differs in the last bits from one kind of
	// processor to another (the mixer and the built-in effects are Go), so
	// only the processor the file was written on is held to the same
	// samples.
	shapeSlack = 2e-4
	exactArch  = "amd64"
)

// sound is what is written down of a set's sound.
type sound struct {
	exact string    // of every sample, as written on exactArch
	notes string    // of every note its chains played
	shape []float64 // the level of each side in each window: l r l r …
	peak  float32
	said  []live.Note // what the set said as it ran
}

// byChance are the sets whose JavaScript asks for random numbers: each run
// of them is another sound, as on glicol.org, and none is written down.
var byChance = map[string]bool{
	"compat/glicolorg_tour_mix_js_1.glicol": true,
	"compat/glicolorg_tour_mix_js_2.glicol": true,
}

// soundSets are the sets whose sound is written down, by the name each
// has in the file.
func soundSets(t *testing.T) (names []string, code map[string]string) {
	t.Helper()
	code = map[string]string{}
	for dir, glob := range map[string]string{
		"compat":   "../testdata/compat/ok/*.glicol",
		"sound":    "../testdata/sound/*.glicol",
		"examples": "../../../examples/*.glicol",
	} {
		files, _ := filepath.Glob(glob)
		if len(files) == 0 {
			t.Fatalf("no sets match %s", glob)
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			code[dir+"/"+filepath.Base(f)] = string(b)
		}
	}
	for _, n := range templates.Names() {
		c, err := templates.Read(n)
		if err != nil {
			t.Fatal(err)
		}
		code["templates/"+n] = c
	}
	for n := range byChance {
		if _, ok := code[n]; !ok {
			t.Fatalf("byChance names %s, and there is no such set", n)
		}
		delete(code, n)
	}
	for n := range code {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, code
}

// testCache keeps the compiled engine for every test in the package.
var testCache = func() string {
	d, err := os.MkdirTemp("", "susynth-glicol-corpus-")
	if err != nil {
		return ""
	}
	return d
}()

var (
	soundMu   sync.Mutex
	soundDone = map[string]sound{}
)

// soundOf renders code for soundSeconds, once for all the tests that ask.
func soundOf(t *testing.T, code string) sound {
	t.Helper()
	soundMu.Lock()
	defer soundMu.Unlock()
	if s, ok := soundDone[code]; ok {
		return s
	}
	var s sound
	all, played := sha256.New(), sha256.New()
	var buf [4]byte
	var sumL, sumR float64
	n := 0
	notes, err := live.RenderNotes(engine.New(), testCache, code, soundSeconds, func(b []float32) error {
		for i := 0; i+1 < len(b); i += 2 {
			for _, x := range b[i : i+2] {
				if x != x {
					return fmt.Errorf("not a number in the sound")
				}
				s.peak = max(s.peak, x, -x)
				binary.LittleEndian.PutUint32(buf[:], math.Float32bits(x))
				all.Write(buf[:])
			}
			sumL += float64(b[i]) * float64(b[i])
			sumR += float64(b[i+1]) * float64(b[i+1])
			if n++; n == soundWindow {
				s.shape = append(s.shape, math.Sqrt(sumL/soundWindow), math.Sqrt(sumR/soundWindow))
				sumL, sumR, n = 0, 0, 0
			}
		}
		return nil
	}, func(at int64, ns []engine.ChainNote) {
		for _, c := range ns {
			fmt.Fprintf(played, "%d %s %g %s %g", at+int64(c.Frame), c.Chain, c.Note, c.Voice, c.Length)
			if c.Level > 0 { // a set that says no levels is written down as before there were any
				fmt.Fprintf(played, " %g", c.Level)
			}
			fmt.Fprintln(played)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	s.said = notes
	s.exact = hex.EncodeToString(all.Sum(nil))[:16]
	s.notes = hex.EncodeToString(played.Sum(nil))[:16]
	soundDone[code] = s
	return s
}

func (s sound) line(name string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s", name, s.exact, s.notes)
	for _, v := range s.shape {
		fmt.Fprintf(&b, " %.5f", v)
	}
	return b.String()
}

// readSounds reads what soundFile has written down.
func readSounds(t *testing.T) map[string]sound {
	t.Helper()
	f, err := os.Open(soundFile)
	if err != nil {
		t.Fatalf("%v: write it with go test ./internal/live/corpus -run TestTheSoundOfEverySetIsAsItWas -update", err)
	}
	defer f.Close()
	out := map[string]sound{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		w := strings.Fields(sc.Text())
		if len(w) < 3 || strings.HasPrefix(w[0], "#") {
			continue
		}
		s := sound{exact: w[1], notes: w[2]}
		for _, x := range w[3:] {
			v, err := strconv.ParseFloat(x, 64)
			if err != nil {
				t.Fatalf("%s: %s: %v", soundFile, w[0], err)
			}
			s.shape = append(s.shape, v)
		}
		out[w[0]] = s
	}
	return out
}

func TestTheSoundOfEverySetIsAsItWas(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each set")
	}
	names, code := soundSets(t)
	if *update {
		if runtime.GOARCH != exactArch {
			t.Fatalf("write %s on %s: the samples written down are that processor's", soundFile, exactArch)
		}
		var b strings.Builder
		b.WriteString("# The sound of every set: its name, all its samples (as " + exactArch + " makes them)\n")
		b.WriteString("# and all its notes, each as the start of a SHA-256, then the level of\n")
		b.WriteString("# the left and right sides in each half second. sound_test.go writes it.\n")
		for _, n := range names {
			s := soundOf(t, code[n])
			if len(s.shape) == 0 {
				t.Fatalf("%s made no sound: %+v", n, s.said)
			}
			b.WriteString(s.line(n) + "\n")
		}
		if err := os.WriteFile(soundFile, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want := readSounds(t)
	for n := range want {
		if _, ok := code[n]; !ok {
			t.Errorf("%s is written down in %s, and there is no such set", n, soundFile)
		}
	}
	const again = ": if the change was meant, go test ./internal/live/corpus -run TestTheSoundOfEverySetIsAsItWas -update"
	for _, n := range names {
		w, ok := want[n]
		if !ok {
			t.Errorf("%s is not written down in %s%s", n, soundFile, again)
			continue
		}
		got := soundOf(t, code[n])
		if got.notes != w.notes {
			t.Errorf("%s: its chains play other notes than they did%s", n, again)
		}
		if len(got.shape) != len(w.shape) {
			t.Errorf("%s: %d windows, %d written down", n, len(got.shape)/2, len(w.shape)/2)
			continue
		}
		moved := false
		for i, v := range got.shape {
			if math.Abs(v-w.shape[i]) > shapeSlack {
				moved = true
				t.Errorf("%s: it sounds other than it did: at %.1fs the %s side is at %.5f, and was at %.5f%s",
					n, float64(i/2)/2, [2]string{"left", "right"}[i%2], v, w.shape[i], again)
				break
			}
		}
		if runtime.GOARCH == exactArch && got.exact != w.exact && !moved { // each set that differs is named
			t.Errorf("%s: its samples are not the ones it gave before (the levels are)%s", n, again)
		}
	}
}

// A set rendered twice gives the same samples: nothing in the sound is
// left to chance, or what is written down would mean nothing.
func TestASetSoundsTheSameEachTime(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	_, code := soundSets(t)
	for _, n := range []string{"sound/comments_mixing.glicol", "sound/comments_song.glicol"} {
		c, ok := code[n]
		if !ok {
			t.Fatalf("no set %s", n)
		}
		first := soundOf(t, c)
		soundMu.Lock()
		clear(soundDone)
		soundMu.Unlock()
		if second := soundOf(t, c); second.exact != first.exact || second.notes != first.notes {
			t.Errorf("%s: rendered twice, it gave two sounds", n)
		}
	}
}
