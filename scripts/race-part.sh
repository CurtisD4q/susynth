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
#	scripts/race-part.sh check	fails unless each test is run by one part, and
#					ci.yml runs every part
set -eu
parts="corpus corpus-modules live live-plans modhost editor commands commands-modules rest"
modules='^TestTheSoundOfEverySetIsTheSameFromTheModule'
plans='^(TestAnyPlanIsHeardAsPlanned|TestTheExamplePlansAreHeardAsPlanned)$'
# those that start susynth as a program, with modules added or none: half the time
programs='^(TestASusynthWithNoLanguage|TestTheExamplePlansNeedGlicolAlone|TestASetIsInTheLanguageOfItsEnding)$'

# part NAME sets the package it is of, and the tests it runs or leaves out
part() {
	run='' skip=''
	case $1 in
	corpus) package=./internal/live/corpus skip=$modules ;;
	corpus-modules) package=./internal/live/corpus run=$modules ;;
	live) package=./internal/live skip=$plans ;;
	live-plans) package=./internal/live run=$plans ;;
	modhost) package=./internal/modhost ;;
	editor) package=./internal/ui ;;
	commands) package=./cmd/susynth skip=$programs ;;
	commands-modules) package=./cmd/susynth run=$programs ;;
	rest) package='' ;;
	*)
		echo "race-part.sh: which part? $parts, or check" >&2
		exit 2
		;;
	esac
}

# named are the packages that parts name
named() {
	for p in $parts; do
		part "$p"
		[ -z "$package" ] || echo "$package"
	done | sort -u
}

rest() { # shellcheck disable=SC2046
	go list ./... | grep -vxF "$(go list $(named))"
}

# tests PACKAGE lists its tests, by their names in the source
tests() {
	cat "$1"/*_test.go | sed -n 's/^func \(\(Test\|Example\|Fuzz\)[A-Za-z0-9_]*\)(.*/\1/p' | grep -vx TestMain
}

check() {
	bad=0
	for package_ in $(named); do
		for t in $(tests "$package_"); do
			n=0
			for p in $parts; do
				part "$p"
				[ "$package" = "$package_" ] || continue
				if [ -n "$run" ] && ! echo "$t" | grep -qE "$run"; then continue; fi
				if [ -n "$skip" ] && echo "$t" | grep -qE "$skip"; then continue; fi
				n=$((n + 1))
			done
			[ $n = 1 ] || {
				echo "race-part.sh: $package_ $t is run by $n parts" >&2
				bad=1
			}
		done
		echo "$package_: $(tests "$package_" | wc -l) tests, each run by one part"
	done
	inci=$(sed -n 's/^ *part: \[\(.*\)\]$/\1/p' .github/workflows/ci.yml | tr -d ',')
	[ "$inci" = "$parts" ] || {
		echo "race-part.sh: ci.yml runs the parts $inci, and there are $parts" >&2
		bad=1
	}
	[ $bad = 0 ] || exit 1
	echo "the other packages: $(rest | wc -l), run by rest; ci.yml runs every part"
}

if [ "${1:-}" = check ]; then
	check
	exit
fi
part "${1:-}"
set -- go test -timeout 20m -race
[ -z "$run" ] || set -- "$@" -run "$run"
[ -z "$skip" ] || set -- "$@" -skip "$skip"
if [ -n "$package" ]; then
	"$@" "$package"
else # shellcheck disable=SC2046
	"$@" $(rest)
fi
