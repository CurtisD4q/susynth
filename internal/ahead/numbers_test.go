package ahead

import (
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// The numbers that what sounds the notes is given are whole in any JSON, however many
// copies of the language there have been.
func TestTheNumbersStayWhole(t *testing.T) {
	p := &Player{rate: 48000, effects: map[int64]string{}}
	for range 3*mostCopies + 7 {
		if e := p.numbered(lang.Event{Kind: lang.EventNote, ID: 1<<40 - 1, Into: 1}); e.ID <= 0 || e.ID >= 1<<53 || e.Into <= 0 || e.Into >= 1<<53 {
			t.Fatalf("%d and %d", e.ID, e.Into)
		}
		p.endAll()
	}
}
