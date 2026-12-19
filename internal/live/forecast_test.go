package live

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// What the forecast says a seq is to play is what it plays: the same
// notes on the same chains, at the same samples, a bar or two ahead.
func TestTheForecastIsWhatPlays(t *testing.T) {
	eng := engine.New()
	s := New(eng, testCache)
	defer s.Close()
	<-s.ready
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	var played []engine.Played
	s.feed.record = func(at int64, ns []engine.ChainNote) {
		for _, n := range ns {
			played = append(played, engine.Played{Chain: n.Chain, At: at + int64(n.Frame), Note: n.Note})
		}
	}
	// a bar of eighths, a slower seq at twice the speed, and a swung one
	s.Run("// bpm 120\n// swing 60 bass\nlead: seq 60 _ 62 64 _ 67 _ 69 >> sawsynth 0.01 0.1 >> mul 0.2\n"+
		"bass: speed 2.0 >> seq 36 _ 43 _ >> sawsynth 0.01 0.1 >> mul 0.2\n", 0)
	var fc []Forecast
	var from, to int64
	err := eng.RenderOffline(5, func(float64) error {
		if fc == nil && eng.Rendered() > engine.SampleRate {
			from = eng.Rendered() + 1
			to = from + 4*engine.SampleRate // two bars at 120
			fc = s.Forecast(from, to)
		}
		return nil
	}, func([]float32) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	// lead: five notes a bar; bass: two a cycle, two cycles a bar
	if len(fc) != 2*5+2*2*2 {
		t.Fatalf("%d notes forecast for two bars, want 18", len(fc))
	}
	for _, f := range fc {
		found := false
		for _, p := range played {
			if p.Chain == f.Chain && p.Note == f.Note && p.At >= f.At-4 && p.At <= f.At+4 {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("forecast %s %v at %d: not played there", f.Chain, f.Note, f.At)
		}
	}
	n := 0
	for _, p := range played {
		if p.At >= from && p.At <= to-engine.SampleRate/100 {
			n++
		}
	}
	if n != len(fc) {
		t.Errorf("%d notes played in those two bars, %d forecast", n, len(fc))
	}
	if got := s.Forecast(to, from); got != nil {
		t.Error("a span that ends before it begins has a forecast")
	}
}
