#!/bin/sh
# Names the packages of one part of the race detector's run, for ci.yml:
#
#	scripts/race-part.sh corpus | live | host | editor | rest
#
# The race detector over every package in one job took fifteen minutes, so
# it is run in parts, side by side. The slow packages are named here;
# "rest" is every package that is not, so a new one is never left out.
set -eu
m=$(go list -m)
corpus="$m/internal/live/corpus"
live="$m/internal/live"
host="$m/internal/modhost $m/internal/chosen"
editor="$m/internal/ui $m/cmd/susynth"
case "${1:-}" in
corpus) printf '%s\n' $corpus ;;
live) printf '%s\n' $live ;;
host) printf '%s\n' $host ;;
editor) printf '%s\n' $editor ;;
rest)
	named=$(printf '%s\n' $corpus $live $host $editor)
	for p in $named; do # a name that is no package would hide one that is
		go list "$p" >/dev/null
	done
	go list ./... | grep -vxF "$named"
	;;
*)
	echo "race-part.sh: which part? corpus, live, host, editor or rest" >&2
	exit 2
	;;
esac
