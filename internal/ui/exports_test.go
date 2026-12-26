package ui

import (
	"testing"
	"time"
)

// Exports that are being written when susynth closes are stopped and waited
// for, so that each takes away what it has written; one that does not end
// is not waited for longer than was said.
func TestExportsAreStoppedAndWaitedFor(t *testing.T) {
	var x exports
	x.end(time.Second) // none was begun: nothing to do
	if x.writing() {
		t.Fatal("writing, and none was begun")
	}
	cleared := make(chan struct{})
	for range 2 {
		ctx, done := x.begin()
		go func() {
			<-ctx.Done()
			time.Sleep(50 * time.Millisecond) // clearing up
			cleared <- struct{}{}
			done()
		}()
	}
	if !x.writing() {
		t.Fatal("two were begun, and none is being written")
	}
	go x.end(10 * time.Second)
	for range 2 {
		select {
		case <-cleared:
		case <-time.After(5 * time.Second):
			t.Fatal("an export was not stopped")
		}
	}
	for range 200 {
		if !x.writing() {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if x.writing() {
		t.Error("both have ended, and one is said to be written still")
	}
	_, never := x.begin() // one that does not end
	defer never()
	began := time.Now()
	if x.end(100 * time.Millisecond); time.Since(began) > 3*time.Second {
		t.Errorf("waited %v for one that does not end", time.Since(began))
	}
}
