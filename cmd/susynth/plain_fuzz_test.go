package main

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzPlainText: whatever is in the names and lines the commands say,
// nothing that steers a terminal is left of it, however it is cut into
// writes, and words that steer nothing go out as they are.
func FuzzPlainText(f *testing.F) {
	for _, s := range []string{
		"a plain line\n", "\x1b]0;title\x07", "\x1b]52;c;aGk=\x07", "\x1b\x1b[31m[31m", "\x1b]\x1b]0;x\x07", "\u009b31m", "\x9b31m", "\u202eabc", "a\rb", "a\r\nb",
		"\xc2", "\xc2\x1b\x9b", "\x1bP1;2|x\x1b\\", "caf\u00e9 \u25b6 \u4e2d", "\u2028", "\x7f", "\x00", "\xe2\x80",
	} {
		f.Add([]byte(s), 3)
	}
	f.Fuzz(func(t *testing.T, b []byte, cut int) {
		clean := func(b []byte) []byte {
			out := plainText(bytes.Clone(b))
			if i := bytes.IndexFunc(bytes.ReplaceAll(out, []byte("\r\n"), nil), steers); i >= 0 {
				t.Fatalf("%q goes out as %q", b, out)
			}
			return out
		}
		clean(b)
		if len(b) > 0 {
			cut = max(0, min(cut, len(b)))
			if two := append(clean(b[:cut]), clean(b[cut:])...); bytes.ContainsRune(two, 0x1b) || !utf8.Valid(two) {
				t.Fatalf("%q, cut at %d, goes out as %q", b, cut, two)
			}
		}
		if s := string(b); utf8.ValidString(s) && !strings.ContainsFunc(s, steers) && string(plainText(b)) != s {
			t.Fatalf("%q is changed to %q", s, plainText(b))
		}
	})
}
