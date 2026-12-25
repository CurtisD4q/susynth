package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// slowReader is a language that reads when it is let.
type slowReader struct {
	lang.Reader
	let chan struct{}
}

func (s slowReader) Read(code string) lang.Reading {
	select {
	case <-s.let:
	case <-time.After(10 * time.Second): // the test says what waited
	}
	return s.Reader.Read(code)
}

// A key is drawn before the set is read again, however long that takes;
// what is drawn from the reading follows, and in the end is of the text as
// it stands.
func TestAKeyIsDrawnBeforeTheSetIsRead(t *testing.T) {
	a := testApp()
	a.readWait = time.Millisecond
	let := make(chan struct{}, 10)
	a.lang = slowReader{builtIn, let}
	let <- struct{}{}
	a.drawText(140, 40)
	for _, r := range "xyz" {
		a.handleKey(key{kind: kRune, r: r})
		start := time.Now()
		rows := strings.Join(a.drawText(140, 40), "\n")
		if !strings.Contains(rows, a.ed.Lines()[a.ed.row]) || time.Since(start) > 5*time.Second {
			t.Fatalf("%q is not on the screen before the set is read", r)
		}
	}
	if a.ahead.landed() {
		t.Error("a reading has come, and none was let")
	}
	// The text being read is the one after x. When it has been, the screen
	// is drawn again for as long as it shows another, and has that read.
	let <- struct{}{}
	let <- struct{}{}
	for end := time.Now().Add(10 * time.Second); a.lastRead().Text() != a.ed.Text(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("in the end the set drawn is %q, and the editor has %q", a.lastRead().Text(), a.ed.Text())
		}
	}
	if a.ahead.landed() {
		t.Error("the set is as it is drawn, and is to be drawn again")
	}
}
