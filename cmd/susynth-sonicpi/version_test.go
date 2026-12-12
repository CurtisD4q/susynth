package main

import "testing"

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
