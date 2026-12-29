package live

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/kit/lang"
	songplan "github.com/CurtisD4q/susynth/kit/plan"
	"github.com/CurtisD4q/susynth/kit/score"
)

// heardAsPlanned plays the set made of a plan in the real engine, and holds
// every note heard to the plan's own: the pitch, the moment and how hard.
func heardAsPlanned(t *testing.T, text string, grown bool) {
	t.Helper()
	p, problems := songplan.Read(text)
	if songplan.Failed(problems) {
		t.Fatalf("%v\n%s", problems, text)
	}
	writer, ok := lang.As[lang.SetWriter](glicoltest.Lang())
	if !ok {
		t.Fatal("Glicol writes no sets")
	}
	code, of, err := writer.FromPlan(text)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if ms := glicoltest.Mistakes(code); len(ms) > 0 {
		t.Fatalf("%v\n%s", ms, code)
	}
	parts := map[string]string{} // the part of the plan each chain plays
	for _, x := range of {
		parts[x.Part] = x.Of
	}
	again, _, _ := writer.FromPlan(text)
	if again != code {
		t.Fatal("the same plan made two sets")
	}
	if grown { // the same song, a part at a time and in another order
		code = ""
		for i := len(p.Parts) - 1; i >= 0; i-- {
			var one []lang.PartOf
			if code, one, err = writer.AddPart(code, text, p.Parts[i].Name, false); err != nil {
				t.Fatalf("%s: %v\n%s", p.Parts[i].Name, err, code)
			}
			for _, x := range one {
				if parts[x.Part] == "" {
					t.Fatalf("a chain %s, which the whole set has not", x.Part)
				}
			}
		}
		var was, is []string
		for _, x := range glicoltest.Set(again).Song.Sections {
			was = append(was, x.Name)
		}
		for _, x := range glicoltest.Set(code).Song.Sections {
			is = append(is, x.Name)
		}
		if strings.Join(was, " ") != strings.Join(is, " ") {
			t.Fatalf("grown, the sections are %v, and %v whole", is, was)
		}
		// one of them written again, over itself
		if _, _, err := writer.AddPart(code, text, p.Parts[0].Name, false); err == nil {
			t.Fatal("a part is written over unasked")
		}
		if code, _, err = writer.AddPart(code, text, p.Parts[0].Name, true); err != nil {
			t.Fatal(err)
		}
		if ms := glicoltest.Mistakes(code); len(ms) > 0 {
			t.Fatalf("%v\n%s", ms, code)
		}
	}
	got, _, notes, err := Collect(engine.New(), testCache, code, p.Seconds()-0.01)
	if err != nil || len(notes) > 0 {
		for _, n := range notes {
			// the plan's words for drums mean samples that are not here: silent, and as planned
			if n.absent == "" && (n.Kind == "err" || n.Warn) {
				t.Fatalf("%v %v\n%s", err, n, code)
			}
		}
	}
	type note struct {
		at, pitch, level int // in hundredths of a beat, and of the level
	}
	want, have := map[string][]note{}, map[string][]note{}
	at := 0.0
	bar := score.BarBeats(p.Num, p.Den)
	for _, name := range p.Order {
		for _, s := range p.Sections {
			if s.Name != name {
				continue
			}
			for _, part := range s.Parts {
				ns, err := p.Notes(s, part)
				if err != nil {
					t.Fatal(err)
				}
				for _, n := range ns.Notes {
					lv := n.Level
					if lv == 0 {
						lv = 1 // a drummer's, as it is
					}
					want[part] = append(want[part], note{int(math.Round((at + n.At) * 100)), n.Pitch, int(math.Round(math.Round(lv*127) / 127 * 100))})
				}
			}
			at += float64(s.Bars) * bar
		}
	}
	for _, n := range got {
		lv := n.Level
		if lv == 0 {
			lv = 1
		}
		have[parts[n.Chain]] = append(have[parts[n.Chain]], note{int(math.Round(float64(n.At) / engine.SampleRate * p.BPM / 60 * 100)), int(math.Round(n.Note)), int(math.Round(lv * 100))})
	}
	for part := range want {
		a, b := want[part], have[part]
		for _, l := range [][]note{a, b} {
			sort.Slice(l, func(i, j int) bool {
				return l[i].at < l[j].at || l[i].at == l[j].at && l[i].pitch < l[j].pitch
			})
		}
		if len(a) != len(b) {
			odd := ""
			count := map[note]int{}
			for _, n := range a {
				count[n]++
			}
			for _, n := range b {
				count[n]--
			}
			for n, k := range count {
				if k != 0 {
					odd += fmt.Sprintf(" %+v:%+d", n, k)
				}
			}
			t.Fatalf("%s: %d notes planned, %d heard:%s\n%s\n%s", part, len(a), len(b), odd, text, code)
		}
		for i := range a {
			if d := a[i].at - b[i].at; d > 1 || d < -1 || a[i].pitch != b[i].pitch || a[i].level-b[i].level > 1 || b[i].level-a[i].level > 1 {
				t.Fatalf("%s: note %d is planned %+v and heard %+v\n%s\n%s", part, i+1, a[i], b[i], text, code)
			}
		}
	}
}

func TestTheExamplePlansAreHeardAsPlanned(t *testing.T) {
	files, _ := filepath.Glob("../../examples/plans/*.plan")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		heardAsPlanned(t, strings.Replace(string(b), "swing:", "# swing:", 1), false) // on the grid, to compare
	}
}

func TestAnyPlanIsHeardAsPlanned(t *testing.T) {
	n := 12
	if testing.Short() {
		n = 3
	}
	for i := range n {
		heardAsPlanned(t, randomPlan(rand.New(rand.NewPCG(uint64(i), 7))), i%2 == 1)
	}
}

// randomPlan is a whole plan with a bit of everything.
func randomPlan(r *rand.Rand) string {
	pick := func(s ...string) string { return s[r.IntN(len(s))] }
	var b strings.Builder
	times := pick("4/4", "4/4", "3/4", "6/8")
	fmt.Fprintf(&b, "tempo: %d\nkey: C major\ntime: %s\norder: a b a\n", 90+r.IntN(90), times)
	if r.IntN(2) == 0 {
		fmt.Fprintf(&b, "drummer: %s, busy %d%%, fill every 4\n", pick("drill", "house", "trap", "boombap"), 10*r.IntN(11))
	} else {
		b.WriteString("drummer: rock\n")
	}
	grid := func(cells string) string {
		var bars []string
		for range 1 + r.IntN(3) {
			var c []string
			for range []int{3, 4, 6, 8, 16}[r.IntN(5)] {
				if r.IntN(2) == 0 {
					c = append(c, "_")
				} else {
					c = append(c, pick(strings.Fields(cells)...))
				}
			}
			c[0] = strings.Fields(cells)[0]
			bars = append(bars, strings.Join(c, " "))
		}
		return strings.Join(bars, " | ")
	}
	chords := func() string {
		var c []string
		for range 1 + r.IntN(4) {
			c = append(c, pick("C", "Am7", "Fmaj7", "G", "Dm9", "[C G]", "Em*2", "C/E", "Em9"))
		}
		return strings.Join(c, " ")
	}
	for _, s := range []string{"a", "b"} {
		bars := 2 + r.IntN(4)
		fmt.Fprintf(&b, "section %s %d bars\nparts: bass keys lead arp kick hat perc\nchords: %s\n", s, bars, chords())
		if r.IntN(3) == 0 {
			fmt.Fprintf(&b, "drummer: %s\n", pick("garage", "dnb, busy 80%"))
		}
		switch r.IntN(3) {
		case 0:
			fmt.Fprintf(&b, "enter: keys bar 2, hat bar %d\n", 2+r.IntN(bars-1))
		case 1:
			fmt.Fprintf(&b, "out: bass kick lead for the last %s beats\n", pick("1", "2", "1.5"))
		}
	}
	fmt.Fprintf(&b, "bass rhythm: %s\nkeys sound: square, mellow, decay 300 ms\nlevel: -3 dB\n", grid("R _ 5 3"))
	fmt.Fprintf(&b, "part bass\nsound: %s\nrange: C1 to C3\nrhythm: %s\nlength: 80%%\n", pick("sine, deep", "saw, warm", "triangle"), grid("R R 5 8"))
	fmt.Fprintf(&b, "part keys\nsound: triangle, decay 400 ms\nrange: C3 to C6\nrhythm: %s\nnotes: chords\n", grid("x X o -"))
	fmt.Fprintf(&b, "part lead\nsound: bell, glassy\nrange: C4 to C6\nnotes: motif m\nmotif m: C5 _ E5 - G5 | A5 F5 _\n")
	fmt.Fprintf(&b, "part arp\nsound: saw, plucked\nrange: C4 to C6\nrhythm: %s\nnotes: %s\n", grid("x x o"), pick("arp up", "arp down", "arp updown", "tones", "roots"))
	fmt.Fprintf(&b, "part kick\nsound: sample test_kick\npart hat\nsound: sample test_hat\npart perc\nsound: sample test_clap\nrhythm: %s\n", grid("x X o"))
	return b.String()
}
