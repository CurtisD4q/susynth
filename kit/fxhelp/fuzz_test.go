package fxhelp

import (
	"io"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/CurtisD4q/susynth/kit/fx"
)

// Whatever lines come in, a helper does not fall over, and does not hang: it
// answers what it can, up to the end or to a line that is none of its own. A line
// that names a path is left out, so that nothing on the disk is opened.
func FuzzServe(f *testing.F) {
	f.Add("names\n")
	f.Add("new\tu\techo\t48000\tnowhere\t{}\n" + strings.Repeat("tick\tu\t256\t1\t0\n", 200) + "free\tu\n")
	f.Add("new\tu\techo\tNaN\tnowhere\t{\"a\":1e999}\nset\tu\techo\t{\"mix\":0.5}\nfree\tu\nfree\tu\n")
	f.Add("tick\tx\t-1\t99999999999\t1\n\t\t\t\t\t\n")
	f.Fuzz(func(t *testing.T, in string) {
		if strings.ContainsAny(in, "/\\") {
			t.Skip()
		}
		done := make(chan error, 1)
		go func() { done <- Serve(fx.None{}, strings.NewReader(in), io.Discard) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("the helper stopped reading")
		}
	})
}

// What a helper says is one line, of words a person can read.
func FuzzWords(f *testing.F) {
	f.Add("no room\tfor\nit\x1b[31m")
	f.Add(strings.Repeat("\u202eé", 1000))
	f.Fuzz(func(t *testing.T, s string) {
		got := Words(s)
		if n := len([]rune(got)); n > MostWords+1 {
			t.Errorf("%d letters", n)
		}
		for _, r := range got {
			if !unicode.IsPrint(r) {
				t.Errorf("%q has %q in it", got, r)
			}
		}
	})
}

func FuzzOptions(f *testing.F) {
	f.Add(`{"mix":0.5,"room":1}`)
	f.Add(`{"a":1e999}`)
	f.Add(`[1]`)
	f.Fuzz(func(t *testing.T, s string) {
		if o, ok := options(s); ok {
			if _, again := options(Options(o)); !again {
				t.Errorf("options written are not read again: %q", s)
			}
		}
	})
}
