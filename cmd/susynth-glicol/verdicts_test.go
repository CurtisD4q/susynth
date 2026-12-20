package main

import (
	"strings"
	"testing"
)

func TestVerdictNotes(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_CACHE", t.TempDir())
	if err := saveVerdicts(map[string]plugVerdict{
		"zamverb":  {Name: "ZamVerb", Verdict: "does nothing", Kind: "effect"},
		"mverb":    {Name: "MVerb", Verdict: "works", Kind: "effect"},
		"zamdelay": {Name: "ZamDelay", Verdict: "works", Kind: "effect"},
		"kars":     {Name: "Kars", Verdict: "works", Kind: "instrument"},
	}); err != nil {
		t.Fatal(err)
	}
	n := verdictNotes("// a through clap:ZamVerb\n// b plays Kars#2\na: sin 1\nb: sin 2\n")
	if len(n) != 1 || n[0].Line != 1 || !strings.Contains(n[0].Text, "MVerb work here") || strings.Contains(n[0].Text, "ZamDelay") {
		t.Errorf("notes %v, want one for line 1 suggesting MVerb alone", n)
	}
	if plugJob("Dragonfly Hall Reverb") != "reverb" || plugJob("ZamTube") != "drive" || plugJob("Kars") != "" {
		t.Error("plugJob")
	}
}

func TestNoStandInForAnEffectOfNoJob(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_CACHE", t.TempDir())
	saveVerdicts(map[string]plugVerdict{
		"glbars":    {Name: "glBars", Verdict: "does nothing", Kind: "effect"},
		"zamgrains": {Name: "ZamGrains", Verdict: "works", Kind: "effect"},
	})
	if n := verdictNotes("// a through glBars\na: sin 1\n"); len(n) != 1 || strings.Contains(n[0].Text, "ZamGrains") {
		t.Errorf("notes %v: glBars has no job, so nothing stands in for it", n)
	}
}
