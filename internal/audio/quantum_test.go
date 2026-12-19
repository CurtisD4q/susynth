package audio

import (
	"testing"
	"time"
)

func TestWhatTheSoundServerSaysOfItsChunk(t *testing.T) {
	out := "Found \"settings\" metadata 31\nupdate: id:0 key:'log.level' value:'2' type:''\nupdate: id:0 key:'clock.rate' value:'48000' type:''\nupdate: id:0 key:'clock.quantum' value:'1024' type:''\nupdate: id:0 key:'clock.min-quantum' value:'32' type:''\nupdate: id:0 key:'clock.force-quantum' value:'0' type:''\nupdate: id:0 key:'clock.force-rate' value:'0' type:''\n"
	q, ok := readQuantum(out)
	if !ok || q != (Quantum{1024, 48000, false}) || q.Duration().Round(time.Millisecond) != 21*time.Millisecond {
		t.Errorf("%+v %v %v", q, ok, q.Duration())
	}
	forced := "update: id:0 key:'clock.force-quantum' value:'128' type:''\n" + out
	if q, ok := readQuantum(forced); !ok || q != (Quantum{128, 48000, true}) {
		t.Errorf("forced: %+v %v", q, ok)
	}
	if _, ok := readQuantum("nothing of the kind"); ok {
		t.Error("read a chunk from nothing")
	}
	if LowerQuantum(128) != "pw-metadata -n settings 0 clock.force-quantum 128" {
		t.Error(LowerQuantum(128))
	}
}
