package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plan"
	"github.com/susynth/susynth-glicol/internal/score"
)

// The guide for agents names only commands there are, knows every style the
// drummer does, by the tempo the dictionary has for it, and fits a screen's
// width.
func TestTheGuideForAgents(t *testing.T) {
	for _, m := range regexp.MustCompile(`susynth-glicol ([a-z]+)`).FindAllStringSubmatch(agentsText, -1) {
		if !strings.Contains(usage, "  susynth-glicol "+m[1]) {
			t.Errorf("it names %s, and there is no such command", m[1])
		}
	}
	for _, s := range append(score.Styles(), "ambient") {
		m := regexp.MustCompile(`(?m)^  ` + s + ` +([0-9]+)-([0-9]+)`).FindStringSubmatch(agentsText)
		if m == nil {
			t.Errorf("nothing is said of %s", s)
			continue
		}
		for _, w := range plan.Find(s) {
			if w.Kind == "style" && !strings.HasPrefix(w.Means, "tempo "+m[1]+" to "+m[2]) {
				t.Errorf("%s is %s-%s here, and %q in the dictionary", s, m[1], m[2], w.Means)
			}
		}
	}
	for _, l := range strings.Split(agentsText, "\n") {
		if len(l) > 95 {
			t.Errorf("%d wide: %s", len(l), l)
		}
	}
}
