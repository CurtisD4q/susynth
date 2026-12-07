package fpu

import (
	"math"
	"testing"
)

//go:noinline
func half(x float64) float64 { return x * 0.5 }

// With denormals flushed, the smallest ordinary number halved is zero;
// afterwards it is a denormal again, as the rest of the program expects.
func TestNoDenormals(t *testing.T) {
	if !Supported {
		t.Skip("this processor cannot be told")
	}
	tiny := math.Float64frombits(1 << 52) // the smallest normal float64
	restore := NoDenormals()
	in := half(tiny)
	restore()
	if in != 0 {
		t.Errorf("with denormals flushed, half the smallest number is %g, want 0", in)
	}
	if out := half(tiny); out == 0 {
		t.Error("after restore, denormals are still flushed")
	}
}
