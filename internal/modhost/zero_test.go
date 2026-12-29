package modhost

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// docs/modules.md says of each number that crosses what 0 means, as JSON does not tell 0 from
// one that is not said: each number of the interface has its row, by what it is of.
func TestTheDocsSayWhatNoughtMeans(t *testing.T) {
	of := []struct{ path, of string }{ // the first that is a part of the path
		{"options[].", "an option"}, {"description.", "a description"}, {"mistakes[].", "a mistake"}, {"comments[].", "a comment"}, {"parts[].", "a part"},
		{"reading.", "a reading"}, {"notes[].slot", "a note of the voices"}, {"events[].", "an event"}, {"notes[].", "an event"}, {"given.", "what is given"}, {"voices: notes.", "what is given"},
		{"values[].", "a value"}, {"came.", "what came in"}, {"run.", "code to run"}, {"effects: ", "an effect's name"}, {"answer.", "an answer"}, {"question.", "a question"},
	}
	page, err := os.ReadFile("../../docs/modules.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(page), "### What 0 means")
	table, _, _ = strings.Cut(table, "\n#")
	said := map[string]bool{}
	for _, row := range regexp.MustCompile("(?m)^\\| (.*?) \\| (.*?) \\| .+ \\|$").FindAllStringSubmatch(table, -1) {
		for _, thing := range strings.Split(row[1], ", ") {
			for _, name := range strings.Split(row[2], ", ") {
				said[thing+" "+strings.Trim(name, "`")] = false
			}
		}
	}
	shape, err := os.ReadFile("../../kit/testdata/interface-1/shape-1.txt")
	if err != nil {
		t.Fatal(err)
	}
	numbers := 0
	for _, m := range regexp.MustCompile(`(?m)^(.*?[.])(\w+) (?:int|int64|float64)\b`).FindAllStringSubmatch(string(shape)+"\nquestion.play.run.lengths float64\n", -1) {
		thing := ""
		for _, o := range of {
			if strings.Contains(m[1]+m[2], o.path) {
				thing = o.of
				break
			}
		}
		if _, there := said[thing+" "+m[2]]; !there {
			t.Errorf("nothing is said of 0 in %s%s (%s)", m[1], m[2], thing)
		}
		said[thing+" "+m[2]] = true
		numbers++
	}
	if numbers < 40 {
		t.Errorf("only %d numbers", numbers)
	}
	for row, there := range said {
		if !there && !strings.HasSuffix(row, " Field") && !strings.HasSuffix(row, " ---") {
			t.Errorf("a row on %s, which does not cross", row)
		}
	}
}
