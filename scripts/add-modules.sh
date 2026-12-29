#!/bin/sh
# add-modules.sh adds the Glicol and the Sonic Pi modules to a susynth, at
# the commits the tests are run with (internal/modtest), as a person who
# follows the README adds them. The audit does this before it plays a set:
# a fresh susynth may play nothing until a module is added.
#
#	scripts/add-modules.sh [SUSYNTH]
#
# The Sonic Pi module is added whole: the language, its synths and samples, and the
# effects. A susynth from before 2.1.0 takes no such module, and is given its
# effects alone.
#
# It needs git, Go, Node.js and the internet, and Linux.
set -eu
susynth=${1:-susynth}
pins=$(dirname "$0")/../internal/modtest/modtest.go
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

fetch() { # fetch NAME: the module's repository at its pinned commit, in $tmp/NAME
	repo=https://github.com/CurtisD4q/$1
	commit=$(sed -n "s|.*Repo: \"$repo\", Commit: \"\([0-9a-f]\{40\}\)\".*|\1|p" "$pins")
	if [ -z "$commit" ]; then
		echo "add-modules: $pins pins no commit of $repo" >&2
		exit 1
	fi
	git init -q "$tmp/$1"
	git -C "$tmp/$1" fetch -q --depth 1 "$repo" "$commit"
	git -C "$tmp/$1" checkout -q FETCH_HEAD
	echo "$1 at $commit"
}

fetch susynth-glicol-module
"$susynth" modules add "$tmp/susynth-glicol-module"
fetch susynth-sonicpi-module
sonicpi=$tmp/susynth-sonicpi-module
(cd "$sonicpi" && ./build.sh)
if ! "$susynth" modules add "$sonicpi/dist/sonicpi" 2>"$tmp/said"; then
	cat "$tmp/said" >&2
	# what one says that does not know a module with voices; anything else is a fault
	grep -q 'unknown field "voices"' "$tmp/said" || exit 1
	echo "add-modules: this susynth is older than the module: its effects alone are added"
	(cd "$sonicpi" && ./build.sh effects)
	"$susynth" modules add "$sonicpi/dist/effects/sonicpi"
else
	cat "$tmp/said" >&2
fi
"$susynth" modules
