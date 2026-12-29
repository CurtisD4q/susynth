package chosen

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
)

type fakeExpander struct{}

func (fakeExpander) Stopped() error { return nil }
func (fakeExpander) Close() error   { return nil }
func (fakeExpander) Expand(code string, _ []string, _ int64) lang.Expanded {
	return lang.Expanded{Code: "ran " + code}
}

// A set that is run five times while what runs its JavaScript is being compiled has that compiled once. Each run ends
// that before it, at once, and the last is what is run.
func TestTheExpanderIsOpenedOnceForAllWhoWait(t *testing.T) {
	var opens atomic.Int32
	compiled := make(chan struct{})
	x := &expander{load: func() (*opened, error) {
		opens.Add(1)
		<-compiled
		return &opened{fakeExpander{}, fakeExpander{}}, nil
	}}
	got := make(chan lang.Expanded, 5)
	end := func() {}
	for i := range 5 {
		if i > 0 {
			end()
			select {
			case g := <-got:
				if len(g.Said) != 1 || g.Code != "set" {
					t.Errorf("run %d, which was ended, gives %+v", i, g)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("a run that was ended waits on")
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		end = cancel
		go func() { got <- x.ExpandUntil(ctx, "set", nil, 0) }()
		time.Sleep(10 * time.Millisecond)
	}
	if x.Ready() {
		t.Error("it is ready before it is compiled")
	}
	close(compiled)
	if g := <-got; g.Code != "ran set" {
		t.Errorf("the last gives %+v", g)
	}
	end()
	if x.ExpandUntil(context.Background(), "next", nil, 0).Code != "ran next" || opens.Load() != 1 || !x.Ready() {
		t.Errorf("opened %d times, ready: %v", opens.Load(), x.Ready())
	}
	// one that cannot be opened is said to each, and is tried again by the next
	y := &expander{load: func() (*opened, error) { opens.Add(1); return nil, errors.New("no file") }}
	for range 2 {
		if g := y.ExpandUntil(context.Background(), "set", nil, 0); len(g.Said) != 1 || g.Code != "set" {
			t.Errorf("%+v", g)
		}
	}
	if opens.Load() != 3 {
		t.Errorf("opened %d times", opens.Load())
	}
}
