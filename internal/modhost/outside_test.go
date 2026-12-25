package modhost

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// A language written in a repository of its own, which can reach only
// susynth's kit, is built there into a module's reader, and susynth runs
// it. The example language of the kit is copied into a Go module outside
// this one, and built with no network.
func TestALanguageFromAnotherRepositoryIsBuiltAndRun(t *testing.T) {
	dir := knocktest.Module(t)
	r := open(t, modules.Module{Dir: dir}, Options{})
	set := knocktest.Set
	langtest.Check(t, r.Lang(), set)
	got := r.Read(set + "nonsense here\nside: x y\n")
	if len(got.Parts) != 3 || got.Parts[1].Name != "back" || got.Parts[1].First != 3 || len(got.Comments) != 1 || got.Comments[0].Text != "two doors" {
		t.Errorf("read: %+v", got)
	}
	if len(got.Mistakes) != 2 || got.Mistakes[0].Line != 4 || !strings.Contains(got.Mistakes[1].Text, "y is not a step") {
		t.Errorf("mistakes: %+v", got.Mistakes)
	}
	if d := r.Describe(); d.PartWord != "door" || d.CommentMark != "#" {
		t.Errorf("described: %+v", d)
	}
}
