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

// versionLine is what `susynth version` prints: the version and, for a
// build from a checkout, the commit it was built from where Go recorded
// it ("dev (commit 16a034b0c1d2)"; "changed" when files differed from it),
// and that none was where it did not. A build with git at hand already has
// the commit in its version, as Go writes it (v1.5.3-0.2026…-16a034bc828b).
func versionLine() string {
	bi, _ := debug.ReadBuildInfo()
	return withCommit(version(), bi)
}

func withCommit(v string, bi *debug.BuildInfo) string {
	if v != "dev" {
		return v
	}
	if bi == nil {
		bi = &debug.BuildInfo{}
	}
	var rev string
	var changed bool
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			changed = s.Value == "true"
		}
	}
	if rev == "" { // built where there was no git, or no checkout: Go recorded nothing
		return v + " (built from source; no commit was recorded)"
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if changed {
		return v + " (commit " + rev + ", changed)"
	}
	return v + " (commit " + rev + ")"
}
