package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// varyCmd writes each // NAME every N: line of a set into its chain (see
// glicol.Vary): it says the chains as they become, and -w writes them in.
func varyCmd(args []string) int {
	fs := flag.NewFlagSet("vary", flag.ExitOnError)
	write := fs.Bool("w", false, "write the chains into the set")
	fs.Parse(args)
	if fs.NArg() != 1 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	in := fs.Arg(0)
	code, ok := readSet(in)
	if !ok {
		return 1
	}
	varier, ok := lang.As[lang.Varier](language)
	if !ok {
		fmt.Fprintln(stderr, "susynth:", cannot("vary a part on every Nth bar"))
		return 1
	}
	if !varier.Varies(code) {
		fmt.Fprintln(stdout, inWords("the set has no every lines ({//} bass every 4: 36 _ 48 _ ... gives bass that bar on every 4th)"))
		return 0
	}
	varied, bad := varier.Vary(code)
	for _, m := range bad {
		fmt.Fprintf(stderr, "%s:%d: %s\n", in, m.Line, m.Text)
	}
	was, now := strings.Split(code, "\n"), strings.Split(varied, "\n")
	changed := 0
	for i := range now {
		if was[i] != now[i] {
			changed++
			fmt.Fprintf(stdout, "%s:%d: %s\n", in, i+1, now[i])
		}
	}
	if changed == 0 {
		fmt.Fprintln(stdout, inWords("every {part} already plays as its every line says"))
		return boolExit(len(bad) > 0)
	}
	if !*write {
		fmt.Fprintln(stdout, "-w writes these into the set")
		return boolExit(len(bad) > 0)
	}
	if err := safefile.Write(in, []byte(varied), 0o644); err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	fmt.Fprintf(stdout, inWords("wrote %d {part}(s) into %s\n"), changed, in)
	return boolExit(len(bad) > 0)
}

func boolExit(failed bool) int {
	if failed {
		return 1
	}
	return 0
}
