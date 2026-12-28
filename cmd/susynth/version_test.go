package main

import (
	"runtime/debug"
	"strings"
	"testing"
)

// The release build's -X main.Version wins; without it a build still says
// something (Go's record of the checkout, or "dev").
func TestVersion(t *testing.T) {
	if v := version(); v == "" {
		t.Error("no version at all")
	}
	Version = "v1.2.3"
	defer func() { Version = "" }()
	if v := version(); v != "v1.2.3" {
		t.Errorf("version() = %q, want the stamped v1.2.3", v)
	}
}

// A build from a checkout says which commit, where Go recorded one; a
// release says its version and no more.
func TestVersionLineNamesTheCommitOfABuildFromSource(t *testing.T) {
	at := func(rev, modified string) *debug.BuildInfo {
		bi := &debug.BuildInfo{}
		if rev != "" {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: "vcs.revision", Value: rev})
		}
		if modified != "" {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: "vcs.modified", Value: modified})
		}
		return bi
	}
	for _, c := range []struct {
		v    string
		bi   *debug.BuildInfo
		want string
	}{
		{"dev", at("16a034b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6", "false"), "dev (commit 16a034b0c1d2)"},
		{"dev", at("16a034b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6", "true"), "dev (commit 16a034b0c1d2, changed)"},
		{"dev", at("", ""), "dev (built from source; no commit was recorded)"},
		{"dev", nil, "dev (built from source; no commit was recorded)"},
		{"v1.2.3", at("16a034b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6", "false"), "v1.2.3"},
	} {
		if got := withCommit(c.v, c.bi); got != c.want {
			t.Errorf("withCommit(%q) = %q, want %q", c.v, got, c.want)
		}
	}
}

// With no module that brings samples, `susynth samples` says where a
// person's own go and where to get some, and names no module to add.
func TestNoOwnSamplesSaysWhereSamplesComeFrom(t *testing.T) {
	for _, want := range []string{"samples folder", "susynth samples packs"} {
		if !strings.Contains(noOwnSamples, want) {
			t.Errorf("%q does not say %q", noOwnSamples, want)
		}
	}
	if low := strings.ToLower(noOwnSamples); strings.Contains(low, "glicol") {
		t.Errorf("%q names Glicol, whose module brings none", noOwnSamples)
	}
}
