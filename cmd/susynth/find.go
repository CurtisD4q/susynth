package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/find"
	"github.com/CurtisD4q/susynth/internal/instruments"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/plan"
)

type foundSounds struct {
	Wanted  string       `json:"wanted"`
	Of      int          `json:"of"`
	Unknown []string     `json:"not_understood"`
	Sounds  []find.Sound `json:"sounds"`
}

// findCmd finds a sound by what it is like.
func findCmd(args []string) int {
	fl := flag.NewFlagSet("find", flag.ExitOnError)
	n := fl.Int("n", 8, "how many to say")
	like := fl.String("like", "", "the sounds nearest to this sample")
	asJSON := fl.Bool("json", false, "say it as JSON, for a program to read")
	fl.Parse(args)
	want := strings.Join(fl.Args(), " ")
	if (want == "") == (*like == "") || *n < 1 {
		fmt.Fprintln(stderr, "usage: susynth find [-json] [-n N] WORDS, or find -like SAMPLE")
		fmt.Fprintln(stderr, "words it knows:", strings.Join(find.Words(), " "))
		return 2
	}
	loadSamples()
	all := everySound()
	out := foundSounds{Wanted: want, Of: len(all), Unknown: []string{}, Sounds: []find.Sound{}}
	if *like != "" {
		name := strings.TrimPrefix(*like, `\`)
		out.Wanted = "like " + name
		for _, s := range all {
			if s.Facts != nil && s.Name == name {
				out.Sounds = find.Like(*s.Facts, name, all, *n)
				break
			}
		}
		if len(out.Sounds) == 0 {
			fmt.Fprintf(stderr, "susynth find: there is no sample %s\n", name)
			return 1
		}
	} else {
		best, unknown := find.For(want, all, *n)
		out.Sounds, out.Unknown = append(out.Sounds, best...), append(out.Unknown, unknown...)
	}
	if *asJSON {
		return printJSON(out, 0)
	}
	if len(out.Unknown) > 0 {
		fmt.Fprintf(stdout, "not understood, so not looked for: %s\n", strings.Join(out.Unknown, ", "))
	}
	if len(out.Sounds) == 0 {
		fmt.Fprintln(stdout, "nothing here is like that")
		return 0
	}
	fmt.Fprintf(stdout, "fit  %-26s %-26s what it is (of %d)\n", "in a plan", "in a set", out.Of)
	for _, s := range out.Sounds {
		about := s.About
		if s.Facts != nil {
			about = factsText(*s.Facts)
		}
		fmt.Fprintf(stdout, "%3.0f%% %-26s %-26s %s\n", 100*s.Fit, s.Plan, s.Set, about)
	}
	return 0
}

func factsText(f find.Facts) string {
	b := []string{fmt.Sprintf("%.2f s", f.Decay)}
	if f.Attack > 25 {
		b = append(b, fmt.Sprintf("begins over %.0f ms", f.Attack))
	}
	b = append(b, fmt.Sprintf("middle %.0f Hz", f.Centre))
	if f.Note != "" {
		b = append(b, "pitch "+f.Note)
	}
	switch {
	case f.Noise > .35:
		b = append(b, "noise")
	case f.Noise > .12:
		b = append(b, "part noise")
	}
	return strings.Join(b, ", ")
}

// everySound is all a plan or a set can name that is here now: what is made,
// by the dictionary, and what is recorded, measured. The files of the
// samples folder are measured once and remembered.
func everySound() []find.Sound {
	var out []find.Sound
	for _, w := range plan.Words("sound") {
		if kind, name, _ := strings.Cut(w.Means, " "); kind == "synth" {
			out = append(out, find.Sound{Name: w.Name, Plan: w.Name, Set: inWords("{//} NAME plays tone ") + name, About: w.Like})
		} else if kind == "voice" {
			out = append(out, find.Sound{Name: w.Name, Plan: w.Name, Set: strings.TrimSpace(inWords("{//} NAME plays ") + w.Means), About: w.Like})
		}
	}
	drums, _ := ownDrums()
	for _, d := range drums {
		out = append(out, find.Sound{Name: d.Name, Plan: d.Name, Set: d.Desc, About: "a drum of " + language.Describe().Titled() + "'s own"})
	}
	for _, i := range instruments.Catalogue {
		if _, ok := i.Path(); ok {
			out = append(out, find.Sound{Name: i.Name, Plan: "instrument " + i.Name, Set: inWords("{//} NAME plays sfz ") + i.Name, About: i.About})
		}
	}
	recs := synth.Recordings()
	kept := filepath.Join(paths.CacheDir(), "sounds.json")
	known := map[string]*find.Facts{}
	if b, err := os.ReadFile(kept); err == nil {
		if json.Unmarshal(b, &known) != nil {
			known = map[string]*find.Facts{}
		}
	}
	facts := make([]*find.Facts, len(recs))
	var wg sync.WaitGroup
	slots := make(chan bool, runtime.NumCPU())
	for i, r := range recs {
		if f, ok := known[r.Is]; ok && r.Is != "" {
			facts[i] = f
			continue
		}
		wg.Add(1)
		slots <- true
		go func() {
			defer func() { <-slots; wg.Done() }()
			if f, ok := find.Measure(r.Read()); ok {
				facts[i] = &f
			}
		}()
	}
	wg.Wait()
	now, fresh := map[string]*find.Facts{}, false
	for i, r := range recs {
		if r.Is != "" {
			_, was := known[r.Is]
			now[r.Is], fresh = facts[i], fresh || !was
		}
		if facts[i] != nil {
			out = append(out, find.Sound{Name: r.Name, Plan: "sample " + r.Name, Set: `sp \` + r.Name, Facts: facts[i]})
		}
	}
	if fresh {
		if b, err := json.Marshal(now); err == nil && os.MkdirAll(filepath.Dir(kept), 0o755) == nil {
			_ = safefile.Write(kept, b, 0o644) // measured again if it was not kept
		}
	}
	return out
}
