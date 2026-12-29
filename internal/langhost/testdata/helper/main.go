// Command helper is a language in a helper of its own, for the tests of
// internal/langhost: the kit's example that gives notes, which does what a
// helper must not where a word in the set asks it to.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

type language struct {
	p     *rounds.Player
	later string // what to do when it is next asked for notes
}

func (l *language) Close() {}

func (l *language) Ask(ctx context.Context, q []byte) ([]byte, error) {
	text := string(q)
	do := text
	if strings.Contains(text, `"ask":"until"`) {
		do = l.later
	} else if _, later, ok := strings.Cut(text, "LATER "); ok {
		l.later, do = later, ""
	}
	switch {
	case strings.Contains(do, "SLOW"): // gives up when it is told to
		<-ctx.Done()
		return nil, ctx.Err()
	case strings.Contains(do, "HANG"): // does not
		select {}
	case strings.Contains(do, "DIE"):
		fmt.Fprintln(os.Stderr, "no more\x1b[31m of this")
		os.Exit(3)
	case strings.Contains(do, "PANIC"):
		go func() { panic("as asked") }()
		time.Sleep(time.Minute)
	case strings.Contains(do, "FREEZE"): // the whole program, and all it reads
		freeze()
	case strings.Contains(do, "HALF"):
		fmt.Print("answer\t")
		os.Exit(0)
	}
	return modwire.Reply(l.p, q), nil
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != langhelp.Arg {
		os.Exit(2)
	}
	langhelp.Serve(func(context.Context, string) (langhelp.Language, error) { return &language{p: rounds.New()}, nil }, os.Stdin, os.Stdout)
}
