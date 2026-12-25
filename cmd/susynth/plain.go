package main

import (
	"bytes"
	"os"
	"unicode/utf8"

	"github.com/CurtisD4q/min-base/clean"
)

// What the commands say goes out through stdout and stderr, not os.Stdout
// and os.Stderr: they say names and lines of sets, which may be anybody's,
// and a terminal does what some characters tell it. Those are left out.
// What is for a program to read (JSON, a file written to standard output)
// goes to os.Stdout as it is.
var (
	stdout = plain{func() *os.File { return os.Stdout }}
	stderr = plain{func() *os.File { return os.Stderr }}
)

type plain struct{ to func() *os.File }

func (p plain) Write(b []byte) (int, error) {
	if _, err := p.to().Write(plainText(b)); err != nil {
		return 0, err
	}
	return len(b), nil
}

// plainText is b without what steers a terminal: escape sequences, control
// characters but the end of a line and a tab, and what turns text around,
// which is shown as its number.
func plainText(b []byte) []byte {
	if !bytes.ContainsFunc(b, steers) {
		return b
	}
	b = clean.ANSI.ReplaceAll(b, nil)
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		switch {
		case r == utf8.RuneError:
			if n > 1 { // else it is no text
				out = append(out, b[i:i+n]...)
			}
		case clean.IsBidiControl(r):
			out = append(out, clean.Marker(r)...)
		case !steers(r) || r == '\r' && i+1 < len(b) && b[i+1] == '\n':
			out = append(out, b[i:i+n]...)
		}
		i += n
	}
	return out
}

func steers(r rune) bool {
	return r < ' ' && r != '\n' && r != '\t' || r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x2029 || r == utf8.RuneError || clean.IsBidiControl(r)
}
