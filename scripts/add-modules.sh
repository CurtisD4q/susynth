#!/bin/sh
# add-modules.sh adds the Glicol and the Sonic Pi modules to a susynth, at
# the commits the tests are run with (internal/modtest), as a person who
# follows the README adds them. The audit does this before it plays a set:
# a fresh susynth may play nothing until a module is added.
#
#	scripts/add-modules.sh [SUSYNTH]
#
# It needs git, Go and the internet, and Linux.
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
(cd "$tmp/susynth-sonicpi-module" && ./build.sh)
"$susynth" modules add "$tmp/susynth-sonicpi-module/dist/sonicpi"
"$susynth" modules
