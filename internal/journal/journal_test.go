package journal

import (
	"fmt"
	"sync"
	"testing"
)

func TestReplay(t *testing.T) {
	j := New()
	if s, c := j.Replay("diva"); s != nil || c != nil {
		t.Fatal("empty journal replayed something")
	}
	j.Add("diva", 0, "preset", "Warm Pad")
	j.Add("diva", 1, "param", "cutoff", "0.4")
	j.Add("zebra", 1, "note", "60")
	j.Save("diva", 2, []byte("state A"))
	j.Add("diva", 3, "note", "64")
	j.Add("diva", 3.5, "param", "cutoff", "0.6")

	snap, cmds := j.Replay("diva")
	if snap == nil || string(snap.State) != "state A" || snap.Seq != 3 || snap.Beat != 2 {
		t.Fatalf("%+v", snap)
	}
	if len(cmds) != 2 || cmds[0].Op != "note" || cmds[1].Args[1] != "0.6" || cmds[1].Seq != 5 {
		t.Fatalf("%+v", cmds)
	}
	snap.State[0] = 'X' // a copy: the journal keeps its own
	if s, _ := j.Replay("diva"); string(s.State) != "state A" {
		t.Fatal("snapshot changed from outside")
	}
	if s, c := j.Replay("zebra"); s != nil || len(c) != 1 {
		t.Fatal(s, c)
	}
	j.Forget("zebra")
	if ts := j.Targets(); len(ts) != 1 || ts[0] != "diva" {
		t.Fatal(ts)
	}
}

func TestKeepsOnlyMax(t *testing.T) {
	j := New()
	j.Max = 3
	for i := 0; i < 10; i++ {
		j.Add("p", float64(i), "note", fmt.Sprint(i))
	}
	_, cmds := j.Replay("p")
	if len(cmds) != 3 || cmds[0].Args[0] != "7" {
		t.Fatalf("%+v", cmds)
	}
}

func TestConcurrent(t *testing.T) {
	j := New()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				j.Add(fmt.Sprint("p", g%2), float64(i), "note")
				if i%50 == 0 {
					j.Save(fmt.Sprint("p", g%2), float64(i), []byte{byte(i)})
				}
				j.Replay("p0")
			}
		}(g)
	}
	wg.Wait()
}
