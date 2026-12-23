package main

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/hear"
	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/plan"
)

const turnsPlan = `idea: a lead and a bass, by the last keys
style: house
tempo: 124
key: A minor
section low 2 bars
  parts: bass kick
  chords: Am F
section high 2 bars
  parts: bass kick keys lead
  chords: Am G
section end 1 bar
  parts: keys
  chords: Am
part bass
part kick
part keys
part lead
`

// A song made a part at a time is said to be what it is when it is played
// from start to end: heard in sections, and from what was heard before.
func TestTurnsHearWhatThereIs(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_CACHE", t.TempDir()) // nothing remembered from before
	in := filepath.Join(t.TempDir(), "t.plan")
	if err := os.WriteFile(in, []byte(turnsPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	set := strings.TrimSuffix(in, ".plan") + ".glicol"
	for _, x := range [][2]string{
		{"bass", "sound: sine, high cut 700 Hz\nrange: A1 to A2\nrhythm: R _ _ _ 5 _ _ _\nlength: 80%"},
		{"keys", "sound: saw, warm, reverb 30%, room 60%\nrange: C4 to C5\nrhythm: _ x _ x\nnotes: chords\nlength: 60%"},
		{"kick", "sound: 808 kick\nrhythm: x _ _ _ x _ _ _ x _ _ _ x _ _ _"},
		{"lead", "sound: bell, reverb 40%, room 60%\nrange: A4 to E6\nlength: 90%\nnotes: motif a\nmotif a: A5 _ C6 _ | _ G5 _ _"},
		{"bass", "rhythm: R _ R _ _ _ _ _ | R _ _ _ 5 _ _ _\nsection high\nbass rhythm: R _ _ _ _ _ _ _"},
	} {
		if err := turn(in, x[0], x[1]); err != nil {
			t.Fatal(x[0], err)
		}
		if x[0] == "kick" { // by hand, and it stays as the bass is written again
			b, _ := os.ReadFile(set)
			if err := os.WriteFile(set, []byte(strings.Replace(string(b), "\nbass: ", "\n// bass ducks under kick 0.5\nbass: ", 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	b, _ := os.ReadFile(set)
	code := string(b)
	if strings.Count(code, "// bass ducks under kick 0.5\n") != 1 || strings.Count(code, "\nbass: ") != 1 {
		t.Fatalf("%s", code)
	}
	p, err := os.ReadFile(in)
	if err != nil || strings.Count(string(p), "part bass\n") != 1 || !strings.Contains(string(p), "  bass rhythm: R _ _ _ _ _ _ _\n") {
		t.Errorf("the plan: %s", p)
	}
	whole, err := listen(set, code, true, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, near := range []bool{true, false} {
		h, err := listen(set, code, false, near)
		if err != nil {
			t.Fatal(err)
		}
		if h.Near != near {
			t.Errorf("near %v: %v", near, h.Near)
		}
		slack := .8
		if near {
			slack = 1.5
		}
		if d := math.Abs(h.LUFS - whole.LUFS); d > slack {
			t.Errorf("near %v: %.1f LUFS, and %.1f all through", near, h.LUFS, whole.LUFS)
		}
		a, b := hear.Listen(h.Song), hear.Listen(whole.Song)
		for i, v := range b.Sections {
			w := a.Sections[i]
			if math.Abs(v.DB-w.DB) > slack || v.Notes != w.Notes || !slices.Equal(v.Parts, w.Parts) || v.Bars != w.Bars {
				t.Errorf("near %v: %+v, and all through %+v", near, w, v)
			}
			for k := range v.Bands {
				if math.Abs(v.Bands[k]-w.Bands[k]) > .08 {
					t.Errorf("near %v, %s: %v, and all through %v", near, v.Name, w.Bands, v.Bands)
					break
				}
			}
		}
		for _, f := range b.Findings {
			if f.Kind != "crowded" && !slices.ContainsFunc(a.Findings, func(g hear.Finding) bool { return g.Key() == f.Key() }) {
				t.Errorf("near %v: not heard: %+v", near, f)
			}
		}
	}
	kept, _ := filepath.Glob(filepath.Join(paths.CacheDir(), "hear", "*.heard"))
	if err := turn(in, "lead", "level: -3 dB"); err != nil {
		t.Fatal(err)
	}
	now, _ := filepath.Glob(filepath.Join(paths.CacheDir(), "hear", "*.heard"))
	if n := len(now) - len(kept); n > 2 { // its section as it is now, and no other played
		t.Errorf("%d more sections kept for one part's level", n)
	}
	if err := turn(in, "lead", "rhythm: x _ zz"); err == nil {
		t.Error("a line that is wrong was written")
	}
	if again, _ := os.ReadFile(in); !strings.Contains(string(again), "level: -3 dB") || strings.Contains(string(again), "zz") {
		t.Errorf("%s", again)
	}
}

// start says what its style asks for, in few enough words, and nothing of
// the others.
func TestStartIsShort(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stdout
	os.Stdout = w
	go func() { startCmd([]string{"a sad lo-fi song"}); w.Close() }()
	b, _ := io.ReadAll(r)
	os.Stdout = was
	s := string(b)
	for _, want := range []string{"lofi       68-90", "mood, tempo", "WHAT TRIPS", "MAKES IT A SONG", "PARTS\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("it does not say %q", want)
		}
	}
	if len(s) > 8000 || strings.Contains(s, "The dembow") {
		t.Errorf("%d characters:\n%s", len(s), s)
	}
	for _, w := range plan.Words("style") {
		if styleAdvice(w.Name) == "" {
			t.Errorf("no advice for %s", w.Name)
		}
	}
}
