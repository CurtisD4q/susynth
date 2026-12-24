package main

import "runtime/debug"

// Version is the release this program was built from. The release build
// (scripts/dist.sh) sets it with -ldflags "-X main.Version=v0.6.0".
var Version = ""

// version is Version, or what Go recorded for a `go install` of a tagged
// release, or "dev" for a build from a checkout.
func version() string {
	if Version != "" {
		return Version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}
