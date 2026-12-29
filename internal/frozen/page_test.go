package frozen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// docs/lines.md is for who has no kit: each example in it is one that the kit reads, with
// no field that it does not know, and what the example language of the kit answers.
func TestTheExamplesOfThePage(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(knocktest.Root(), "docs", "lines.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	var player = rounds.New()
	var last string // the answer to the last question
	examples := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindAllStringSubmatch(page, -1)
	if len(examples) < 15 {
		t.Fatalf("%d examples", len(examples))
	}
	for _, x := range examples {
		text := x[1]
		var into any
		switch {
		case strings.HasPrefix(text, `{"ask"`):
			into = &modwire.Question{}
		case strings.HasPrefix(text, `{"susynth"`):
			into = &modules.Manifest{}
		case strings.HasPrefix(text, `[`):
			into = &[]fxhelp.Named{}
		case strings.HasPrefix(text, `{"effects"`):
			into = &fxhelp.Names{}
		default:
			into = &modwire.Answer{}
		}
		dec := json.NewDecoder(strings.NewReader(text))
		dec.DisallowUnknownFields()
		if err := dec.Decode(into); err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		q, asks := into.(*modwire.Question)
		if asks && q.Ask != modwire.AskTakesFX { // rounds has not that
			last = string(modwire.Reply(player, []byte(text)))
			if strings.Contains(last, `"error"`) {
				t.Errorf("%s is answered %s", text, last)
			}
		}
		if a, is := into.(*modwire.Answer); is && a.Given != nil {
			var got modwire.Answer
			if err := json.Unmarshal([]byte(last), &got); err != nil || got.Given == nil || fmt.Sprintf("%+v", *got.Given) != fmt.Sprintf("%+v", *a.Given) {
				t.Errorf("the page has\n%s\nand it is answered\n%s", text, last)
			}
		}
	}
	number := func(n int) string {
		s := fmt.Sprint(n)
		for i := len(s) - 3; i > 0; i -= 3 {
			s = s[:i] + "," + s[i:]
		}
		return s
	}
	const floats = 3 * 8 * fxhelp.MaxFrames
	for _, want := range []string{
		"at least " + number(fxhelp.MemSize) + " bytes", "| " + number(floats) + " | 4 | `done`", "| " + number(floats+4) + " | 4 | `status`", "| " + number(floats+8) + " | 8 |",
		"| " + number(floats+16) + " | " + number(fxhelp.MemSize-floats-16) + " | nothing yet", number(fxhelp.MaxFrames) + " frames of two 32-bit floats",
		fmt.Sprintf("hello %s %d", fxhelp.Protocol, fxhelp.Version), fmt.Sprintf("hello %s %d", langhelp.Protocol, langhelp.Version),
		fmt.Sprintf(`"wire": %d`, modwire.Wire), modwire.InterfaceEnv, modwire.KnowsEnv,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
}
