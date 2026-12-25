package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/music"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// chordsCmd prints chains that play chords, a bar each, as Alt+y writes
// them in the editor: Glicol's seq plays one note at a time, so a chord is
// a chain for each of its notes.
func chordsCmd(args []string) int {
	fs := flag.NewFlagSet("chords", flag.ExitOnError)
	name := fs.String("name", "chords", "what the chains are called (keys: keys1, keys2...)")
	plays := fs.String("plays", "", `an instrument that plays them, as a set names one ("sfz piano")`)
	hits := fs.String("hits", "", `where in the bar a chord is struck: x and _ ("x _ _ x _ _ x _"; default once)`)
	fs.Parse(args)
	text := strings.Join(fs.Args(), " ")
	what, err := music.Parse(text)
	if err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 2
	}
	for _, s := range strings.Fields(*hits) {
		if s != "x" && s != "_" {
			fmt.Fprintln(stderr, "susynth: -hits is x where the chord is struck and _ where it is not, with spaces between")
			return 2
		}
	}
	notes, ok := lang.As[songmodel.NoteWriter](language)
	writer, err := setWriter()
	if !ok || err != nil {
		fmt.Fprintln(stderr, "susynth:", cannot("write chords or a scale as a part"))
		return 1
	}
	if what.Scale != nil {
		fmt.Fprintln(stdout, notes.ScaleCode(*name, what.Scale.Name+": "+strings.Join(what.Scale.Letters, " "), what.Scale.Notes))
		return 0
	}
	var chords [][]int
	var names []string
	for _, c := range what.Chords {
		chords = append(chords, c.Notes)
		names = append(names, c.Name)
	}
	label := strings.Join(names, "  ")
	if *plays == "" && *hits == "" {
		fmt.Fprintln(stdout, notes.ChordsCode(*name, label, chords))
		return 0
	}
	fmt.Fprintln(stdout, writer.ChordsFor(*name, label, *plays, *hits, chords))
	return 0
}
