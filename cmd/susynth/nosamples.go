package main

import (
	"fmt"
	"io"
)

// noOwnSamples is what `susynth samples` says where the samples the
// modules bring would be listed, and none brings any.
const noOwnSamples = "no module that is added brings samples. A sample is a file of your own in the samples folder, or in a sample library (susynth samples packs)"

// inColumns writes names in as many columns as 100 letters have room for.
func inColumns(w io.Writer, names []string) {
	wide := 12
	for _, n := range names {
		wide = max(wide, len(n))
	}
	for i, n := 0, max(1, 100/(wide+1)); i < len(names); i += n {
		fmt.Fprint(w, " ")
		for _, name := range names[i:min(i+n, len(names))] {
			fmt.Fprintf(w, " %-*s", wide, name)
		}
		fmt.Fprintln(w)
	}
}
