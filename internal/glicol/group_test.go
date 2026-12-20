package glicol

import "testing"

func TestGroupLines(t *testing.T) {
	code := "// c1 c2 sends 0.3 to hall\n// c1 c2 level 0.8\n// the c1 plays loud\n// c1 c2 c9 plays sfz piano\n// bus hall reverb\nc1: sin 440\nc2: sin 660\n"
	s := Parse(code)
	if n := len(s.Sends); n != 2 {
		t.Errorf("%d sends, want one for each chain", n)
	}
	lv := 0
	for _, m := range s.Moves {
		if m.Kind == "level" && m.Beat == 0 && m.Value == 0.8 {
			lv++
		}
	}
	if lv != 2 {
		t.Errorf("%d level lines at beat 0, want 2", lv)
	}
	if got := ungroup("// the c1 plays loud", s.names()); got != nil {
		t.Errorf("a line of words was read as a group: %v", got)
	}
	if m := s.groupMistakes(); len(m) != 1 || m[0].Line != 4 {
		t.Errorf("mistakes %v, want one for line 4 (c9)", m)
	}
}

func TestProseIsNotAPlugin(t *testing.T) {
	s := Parse("// lead through MaGigaverb; a choir-like pad.\n// lead through MaGigaverb\nlead: sin 440\n")
	if len(s.Plugs) != 1 || s.Plugs[0].Line != 2 {
		t.Errorf("plug-ins %v, want the one of line 2", s.Plugs)
	}
	found := false
	for _, m := range s.Mistakes {
		found = found || m.Line == 1
	}
	if !found {
		t.Error("check says nothing of the sentence on line 1")
	}
}

func TestChordsFor(t *testing.T) {
	code := ChordsFor("keys", "Am  F", "sfz piano", "x _", [][]int{{57, 60, 64}, {53, 57, 60}})
	s := Parse(code)
	if len(s.Mistakes) != 0 || len(s.Heard) != 3 || len(s.Plugs) != 3 {
		t.Errorf("mistakes %v, %d heard, %d plug lines; want none, 3, 3\n%s", s.Mistakes, len(s.Heard), len(s.Plugs), code)
	}
}
