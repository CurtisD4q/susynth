package ui

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// altKeysInCode are the keys altKey's own code names.
func altKeysInCode(t *testing.T) map[rune]bool {
	t.Helper()
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(src), "\nfunc (a *App) altKey(k key) {")
	if !ok {
		t.Fatal("app.go has no altKey")
	}
	body, _, _ = strings.Cut(body, "\nfunc ")
	// the keys it passes on to the editor or a page are not its own
	_, body, ok = strings.Cut(body, "\n\tswitch {\n")
	if !ok {
		t.Fatal("altKey has no switch")
	}
	out := map[rune]bool{}
	for _, m := range regexp.MustCompile(`k\.r [=<>]=? '(\\?.)'`).FindAllStringSubmatch(body, -1) {
		out[[]rune(strings.TrimPrefix(m[1], `\`))[0]] = true
	}
	if strings.Contains(body, "k.kind == kEnter") {
		out['\r'] = true
	}
	if out['1'] && out['9'] {
		for r := '2'; r < '9'; r++ {
			out[r] = true
		}
	}
	if len(out) < 30 {
		t.Fatalf("only %d keys found in altKey: %q", len(out), body[:200])
	}
	return out
}

// Every Alt key the code handles is in the table, no key is there twice,
// and a key kept for a planned command does nothing yet.
func TestEveryAltKeyIsInTheTable(t *testing.T) {
	seen := map[rune]string{}
	for _, b := range altKeys {
		if b.keys == "" || b.does == "" {
			t.Errorf("an entry with no keys, or that does nothing: %+v", b)
		}
		for _, k := range b.keys {
			if was, ok := seen[k]; ok {
				t.Errorf("Alt+%c is there twice: %q and %q", k, was, b.does)
			}
			seen[k] = b.does
		}
	}
	code := altKeysInCode(t)
	for k := range code {
		b, ok := altKeyFor(k)
		switch {
		case !ok:
			t.Errorf("altKey handles Alt+%q, and the table does not have it", k)
		case b.planned:
			t.Errorf("Alt+%q (%s) is made: it is no longer planned", k, b.does)
		case b.elsewhere:
			t.Errorf("Alt+%q (%s) is handled before altKey, and altKey has it too", k, b.does)
		}
	}
	for _, b := range altKeys {
		for _, k := range b.keys {
			if !b.planned && !b.elsewhere && !code[k] {
				t.Errorf("the table says Alt+%q does %q, and altKey does not handle it", k, b.does)
			}
		}
	}
	for _, k := range "mfF]bB[M" {
		if b, _ := altKeyFor(k); !b.elsewhere {
			t.Errorf("Alt+%c is handled before altKey", k)
		}
	}
	for _, k := range "fF]" {
		if pageStep(k) != 1 {
			t.Errorf("Alt+%c is not the next page", k)
		}
	}
	for _, k := range "bB[M" {
		if pageStep(k) != -1 {
			t.Errorf("Alt+%c is not the page before", k)
		}
	}
}

// A key kept for a planned command changes nothing when it is pressed.
func TestAPlannedKeyDoesNothingYet(t *testing.T) {
	n := 0
	for _, b := range altKeys {
		if !b.planned {
			continue
		}
		for _, k := range b.keys {
			n++
			if pageStep(k) != 0 {
				t.Errorf("Alt+%c turns the page", k)
			}
			a := testApp()
			before, said, page := a.ed.Text(), len(a.log), a.page
			a.handleKey(key{kind: kRune, r: k, alt: true})
			if a.ed.Text() != before || len(a.log) != said || a.page != page || a.awaiting != "" || a.prompt != nil {
				t.Errorf("Alt+%c (%s) does something already", k, b.does)
			}
		}
	}
	if n != 0 {
		t.Errorf("%d keys are kept for what is planned, and every planned command is made", n)
	}
}

// altKeyFor is the binding of Alt and r, if there is one.
func altKeyFor(r rune) (altBinding, bool) {
	for _, b := range altKeys {
		for _, k := range b.keys {
			if k == r {
				return b, true
			}
		}
	}
	return altBinding{}, false
}
