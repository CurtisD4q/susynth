#!/bin/sh
# Golden files: what Ruby says while each set runs, to check that a change to
# how Ruby is run (how it starts, how it talks to Go, how it collects its
# garbage) leaves what it says alone.
#
#   scripts/golden.sh record  SETS GOLDEN   write GOLDEN/<set>.events for every .rb under SETS
#   scripts/golden.sh compare SETS GOLDEN   run them again and report any that differ
#
# Each file is `susynth-sonicpi events` for 16 seconds of the set, ending with the
# line "exit<TAB>N". compare leaves out the first column (when, in Go's
# steps, Ruby said each line), so a change to how often Go asks still
# passes when Ruby says the same things.
#
# SUSYNTH_SONICPI is the program to run (default ./susynth-sonicpi), GOLDEN_SECONDS how long
# (default 16), JOBS how many at once (default the number of processors).
set -eu

# internal: run one set (xargs calls the script again for each)
if [ "${1:-}" = __one ]; then
	"$SUSYNTH_SONICPI" events -seconds "$SECONDS_" "$2" >"$3" 2>/dev/null && rc=0 || rc=$?
	printf 'exit\t%d\n' "$rc" >>"$3"
	exit 0
fi

mode=${1:-}
sets=${2:-}
golden=${3:-}
if [ -z "$mode" ] || [ -z "$sets" ] || [ -z "$golden" ]; then
	sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//'
	exit 2
fi
SUSYNTH_SONICPI=${SUSYNTH_SONICPI:-./susynth-sonicpi}
SECONDS_=${GOLDEN_SECONDS:-16}
JOBS=${JOBS:-$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)}
case "$SUSYNTH_SONICPI" in /*) ;; *) SUSYNTH_SONICPI="$(pwd)/$SUSYNTH_SONICPI" ;; esac
[ -x "$SUSYNTH_SONICPI" ] || { echo "golden: no program at $SUSYNTH_SONICPI (make build first)" >&2; exit 2; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
case "$mode" in
record) out=$golden ;;
compare) out=$work/new ;;
*) echo "golden: record or compare, not $mode" >&2; exit 2 ;;
esac

(cd "$sets" && find . -name '*.rb' | sort) >"$work/list"
total=$(wc -l <"$work/list" | tr -d ' ')
[ "$total" -gt 0 ] || { echo "golden: no .rb files under $sets" >&2; exit 2; }
# NUL between paths, so a set's name may hold spaces
while read -r f; do
	mkdir -p "$out/$(dirname "$f")"
	printf '%s\0%s\0' "$sets/$f" "$out/${f%.rb}.events"
done <"$work/list" >"$work/jobs"
export SUSYNTH_SONICPI SECONDS_
# compiled and snapshotted once, not by every job at the same time
"$SUSYNTH_SONICPI" warm >/dev/null 2>&1 || true
xargs -0 -P "$JOBS" -n 2 sh "$0" __one <"$work/jobs"

if [ "$mode" = record ]; then
	echo "recorded $total set(s) in $golden"
	exit 0
fi

bad=0
missing=0
while read -r f; do
	g="$golden/${f%.rb}.events"
	n="$out/${f%.rb}.events"
	if [ ! -f "$g" ]; then
		missing=$((missing + 1))
		echo "no golden file: $f"
		continue
	fi
	cut -f2- "$g" >"$work/g.body"
	cut -f2- "$n" >"$work/n.body"
	if ! cmp -s "$work/g.body" "$work/n.body"; then
		bad=$((bad + 1))
		echo "DIFFERS: $f"
		diff "$work/g.body" "$work/n.body" | head -6 | sed 's/^/    /'
	fi
done <"$work/list"
echo "$((total - bad - missing)) of $total set(s) the same, $bad different, $missing without a golden file"
[ "$bad" -eq 0 ] && [ "$missing" -eq 0 ]
