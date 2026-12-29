package lang

import (
	"math"
	"strings"
	"testing"
)

func TestWhatCanBeSent(t *testing.T) {
	midi := func(b ...int) Event { return Event{Kind: EventMIDI, Bytes: b} }
	osc := func(to string, v ...Value) Event { return Event{Kind: EventOSC, Text: to, Values: v} }
	for _, e := range []Event{
		midi(0x90, 60, 100), midi(0x8F, 0, 127), midi(0xEF, 0, 64), midi(0xC0, 5), midi(0xD3, 127), midi(0xF8), midi(0xFA), midi(0xFB), midi(0xFC),
		osc("/a"), osc("/a", Value{Number: 1.5}, Value{Type: ValueInt, Number: -3}, Value{Type: ValueText}, Value{Type: ValueTrue}, Value{Type: ValueFalse}),
		osc("/"+strings.Repeat("a", MostSentText-1), make([]Value, MostSentValues)...),
	} {
		if why := e.SentWrong(); why != "" {
			t.Errorf("%v is not sent: %s", e, why)
		}
	}
	for _, e := range []Event{
		midi(), midi(60), midi(0x7F, 1, 1), midi(-1), midi(0x190, 60, 100), midi(0x90, 60), midi(0x90, 60, 100, 1), midi(0x90, 128, 1), midi(0x90, 60, -1),
		midi(0xC0, 5, 5), midi(0xF0), midi(0xF0, 1, 0xF7), midi(0xF1, 1), midi(0xF6), midi(0xF7), midi(0xF9), midi(0xFE), midi(0xFF), midi(0xF8, 1),
		osc(""), osc("a"), osc("/a\x00b"), osc("/" + strings.Repeat("a", MostSentText)), osc("/a", make([]Value, MostSentValues+1)...),
		osc("/a", Value{Text: strings.Repeat("a", MostSentText+1)}), osc("/a", Value{Text: "\x00"}), osc("/a", Value{Number: math.NaN()}),
		osc("/a", Value{Type: ValueInt, Number: 1.5}), osc("/a", Value{Type: ValueInt, Number: 1 << 31}), osc("/a", Value{Type: "blob"}),
		{Kind: EventMIDI, Bytes: []int{0xF8}, Port: strings.Repeat("a", MostSentText+1)},
	} {
		if e.SentWrong() == "" {
			t.Errorf("%.200v would be sent", e)
		}
	}
}
