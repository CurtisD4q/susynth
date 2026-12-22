package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/roll"
)

// rollCmd lets chance choose some of what a plan leaves open.
func rollCmd(args []string) int {
	fl := flag.NewFlagSet("roll", flag.ExitOnError)
	song := fl.Int("song", 0, "the song's number: the same number and plan roll the same again (default: any)")
	write := fl.Bool("w", false, "write what is rolled into the plan")
	asJSON := fl.Bool("json", false, "say it as JSON, for a program to read")
	fl.Parse(args)
	if fl.NArg() != 1 || *song < 0 || *song > 999999999 {
		fmt.Fprintln(os.Stderr, "usage: susynth-glicol roll [-w] [-json] [-song N] song.plan")
		return 2
	}
	path := paths.Expand(fl.Arg(0))
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol roll:", err)
		return 1
	}
	if *song == 0 {
		*song = 1 + rand.IntN(99999)
	}
	r, err := roll.Plan(string(b), *song)
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol roll:", err)
		return 1
	}
	if *write {
		if err := safefile.Write(path, []byte(r.Plan), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "susynth-glicol roll:", err)
			return 1
		}
	}
	if *asJSON {
		return printJSON(r, 0)
	}
	by := "with no style it knows"
	if r.Style != "" {
		by = "for " + r.Style
	}
	if len(r.Touched) == 0 {
		fmt.Printf("song %d, %s: nothing is left to chance this time: it is all yours\n", r.Song, by)
	} else {
		fmt.Printf("song %d, %s: %d of %d things are chance's (%s)\n", r.Song, by, len(r.Touched), r.Of, strings.Join(r.Touched, ", "))
	}
	for _, l := range r.Lines {
		fmt.Println("  " + l)
	}
	if !*write {
		fmt.Printf("nothing is written: susynth-glicol roll -w -song %d %s\n", r.Song, fl.Arg(0))
	}
	return 0
}
