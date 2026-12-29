package fxhelp

import (
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/fx"
)

type released struct{ done chan string }

func (r released) Release()                { r.done <- "released" }
func (released) Set(map[string]float64)    {}
func (released) Process(out, in []float32) {}
func (released) KillDelay() float64        { return 0 }

type one struct {
	fx.None
	unit released
}

func (o one) New(string, float64, map[string]float64) fx.Unit { return o.unit }

// An effect that susynth is done with is told so, and need not be found by a collection.
func TestAnEffectIsToldThatItIsDoneWith(t *testing.T) {
	if !beside.CanShare() {
		t.Skip("no memory to share here")
	}
	reg, err := beside.Share("test", MemSize)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	in, say := io.Pipe()
	defer say.Close()
	done := make(chan string, 2)
	go Serve(one{unit: released{done}}, in, io.Discard)
	fmt.Fprintf(say, "new\tu\tx\t48000\t%s\t{}\n", reg.Path)
	select {
	case <-done:
		t.Fatal("it is released as it begins")
	case <-time.After(50 * time.Millisecond):
	}
	fmt.Fprint(say, "free\tu\n")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it is not released")
	}
}
