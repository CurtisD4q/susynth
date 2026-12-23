package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// webCmd writes a set as glicol.org can play it (see glicol.Web): on
// standard output, or in the file -o names. What the site will not play
// is said on standard error. The set itself is left as it is.
func webCmd(args []string) int {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	out := fs.String("o", "", "write it to this file, not to the screen")
	fs.Parse(args)
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: susynth-glicol web [-o FILE] set.glicol   (the set as glicol.org plays it: its tempo and its voices in Glicol's own words)")
		return 2
	}
	set := paths.Expand(fs.Arg(0))
	code, ok := readSet(set)
	if !ok {
		return 1
	}
	site, ok := language.(songmodel.SiteWriter)
	if !ok {
		fmt.Fprintln(os.Stderr, "susynth-glicol:", cannot("write a set for a site of its own"))
		return 1
	}
	text, notes := site.ForSite(code)
	for _, m := range notes {
		fmt.Fprintf(os.Stderr, "%s:%d: %s\n", fs.Arg(0), m.Line, m.Text)
	}
	if *out == "" {
		fmt.Println(text)
		return 0
	}
	to := paths.Expand(*out)
	if a, err := os.Stat(set); err == nil {
		if b, err := os.Stat(to); err == nil && os.SameFile(a, b) {
			fmt.Fprintln(os.Stderr, "susynth-glicol web: that would write over the set itself: name another file")
			return 1
		}
	}
	if err := safefile.Write(to, []byte(text+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol web:", err)
		return 1
	}
	fmt.Printf("wrote %s: paste it into glicol.org\n", filepath.Base(to))
	return 0
}
