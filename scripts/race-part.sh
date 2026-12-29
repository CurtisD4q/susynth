#!/bin/sh
# Runs one part of the tests with the race detector, for ci.yml:
#
#	scripts/race-part.sh PART
#
# In one job they took fifteen minutes, so they are run in parts, side by
# side. A slow package is a part of its own, or two: the second runs the
# tests named and the first every test but those, so that a test renamed
# is run by the first. "rest" is every package that no part names, so a
# new one is never left out.
#
#	scripts/race-part.sh list	prints each package and how many parts run it
set -eu
modules='^TestTheSoundOfEverySetIsTheSameFromTheModule'
plans='^(TestAnyPlanIsHeardAsPlanned|TestTheExamplePlansAreHeardAsPlanned)$'
named="./internal/live/corpus ./internal/live ./internal/modhost ./internal/ui ./cmd/susynth"

rest() { # shellcheck disable=SC2086
	go list ./... | grep -vxF "$(go list $named)"
}

race() { go test -v -timeout 40m -race "$@"; }

case "${1:-}" in
corpus) race -skip "$modules" ./internal/live/corpus ;;
corpus-modules) race -run "$modules" ./internal/live/corpus ;;
live) race -skip "$plans" ./internal/live ;;
live-plans) race -run "$plans" ./internal/live ;;
modhost) race ./internal/modhost ;;
editor) race ./internal/ui ;;
commands) race ./cmd/susynth ;;
rest) # shellcheck disable=SC2046
	race $(rest) ;;
list) # shellcheck disable=SC2086
	{ go list $named; rest; } | sort | uniq -c ;;
*)
	echo "race-part.sh: which part? corpus, corpus-modules, live, live-plans, modhost, editor, commands or rest" >&2
	exit 2
	;;
esac
