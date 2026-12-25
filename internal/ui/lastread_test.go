package ui

import (
	"strings"
	"sync/atomic"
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
	// the text being read is the one after x: a later drawing has the one
	// that stands read
	let <- struct{}{}
	let <- struct{}{}
	for end := time.Now().Add(10 * time.Second); a.lastRead().Text() != a.ed.Text(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("in the end the set drawn is %q, and the editor has %q", a.lastRead().Text(), a.ed.Text())
		}
	}
}

// countingReader is a language that takes a while to read, and counts how
// often it is asked.
type countingReader struct {
	lang.Reader
	takes time.Duration
	reads *atomic.Int64
}

func (c countingReader) Read(code string) lang.Reading {
	c.reads.Add(1)
	time.Sleep(c.takes)
	return c.Reader.Read(code)
}

// A set that takes long to read is read when the keys pause, and not at
// each of them; a set that is read quickly is never drawn as it was.
func TestALongSetIsReadWhenTheKeysPause(t *testing.T) {
	a := testApp()
	a.readWait = time.Millisecond
	var reads atomic.Int64
	a.lang = countingReader{builtIn, 60 * time.Millisecond, &reads}
	a.lastRead()
	was := reads.Load()
	for range 20 {
		a.handleKey(key{kind: kRune, r: 'x'})
		a.lastRead()
		time.Sleep(5 * time.Millisecond)
	}
	if n := reads.Load() - was; n > 5 { // a busy machine may stretch the pauses between the keys
		t.Errorf("read %d times in 20 keys", n)
	}
	for end := time.Now().Add(10 * time.Second); a.lastRead().Text() != a.ed.Text(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the text as it stands is never read")
		}
	}
	// typed on and on, it is read all the same: after typeMost
	r := &readAhead{took: time.Second, want: "on and on", wantAt: time.Now()}
	stop := make(chan struct{})
	go func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
				r.mu.Lock()
				r.wantAt = time.Now()
				r.mu.Unlock()
			}
		}
	}()
	start := time.Now()
	r.pause()
	close(stop)
	if took := time.Since(start); took < typeMost/2 || took > 5*typeMost {
		t.Errorf("without a pause it is read after %v, not %v", took, typeMost)
	}
}
