#!/bin/sh
# final-check.sh is the last check before a release: it makes the archives of
# susynth and its two modules as their release workflows do, and then does
# with them what people will, in home folders of its own.
#
#   scripts/final-check.sh                            # each repository's main
#   scripts/final-check.sh SUSYNTH GLICOL SONICPI     # these commits, tags or branches
#   VERSIONS="2.0.0 0.4.1 0.1.0" scripts/final-check.sh 1a2b3c4 5d6e7f8 9a0b1c2
#
# VERSIONS  the versions to be tagged, in the same order. Without it they are
#           the ones the release notes name, and then notes written for the
#           wrong version cannot be found out: give it before a release.
# NOTES     a file with susynth's notes, where docs/release-notes-next.md does not
#           have them yet
# SETS      only the sets of the updates whose names have this in them (a regular
#           expression: 'own/|first'), for a quick look. It is no final check
# KEEP=1    keep the working folder; it is kept after a failure in any case
# PREVIOUS  the release before, of susynth, the Glicol module and the Sonic Pi
#           module (default "2.0.3 0.5.0 0.1.1")
# FROM      where the repositories are (default https://github.com/CurtisD4q);
#           a folder that has copies of them will do
# SECONDS_OF_EACH   how long each set is rendered (default 8)
# GOCACHE   a build cache of yours to use, which makes it faster
#
# What it does:
#
#   - the notes of each release are held to its version (release-notes.sh),
#     and the archives are made: scripts/dist.sh with the files, helpers and
#     targets release.yml gives, pack.sh, and build.sh;
#   - in an empty home folder, from those archives alone: install.sh, the
#     words when there is no language, both modules added, sets checked and
#     rendered, one of them in Sonic Pi's language, twice, one with a sound
#     that is left out and one that sends MIDI and OSC, the modules removed, and
#     susynth uninstalled;
#   - in another, the release before this one (PREVIOUS) with its modules, all
#     built from their tags, and sets, a sample and a mix. Then the update as a
#     person does it: susynth first, which plays with the modules that are
#     there, and then the modules. Every set has to give the same bytes after
#     it, but for those that scripts/final-check-sounds.txt names, each with why
#     it cannot. A set that gives other bytes each time in the release before
#     too, since it picks at random, only has to play. The sets in Sonic Pi's
#     language are tried here too. Then back, in the order that the release notes
#     give: its modules, and then the release before, where every set gives its
#     old bytes again;
#   - in a home of its own, the starter sets that the editor of the release before
#     gives. After the update the editor brings those up to date that nobody
#     changed, and leaves one that was;
#   - in a third, susynth 1.5.2, with sets, a sample, a mix and a setting. Then
#     the update: everything is moved, and the sets play.
#
# One line is printed for each step, and it ends with 1 if any failed. It
# publishes nothing. Your own home folder is not written to: everything, Go's
# caches included, is in a temporary folder. While it installs and plays, the
# programs cannot reach the internet: install.sh is given the archives by a
# stand-in for curl. It does not run the repositories' own tests (CI does),
# check who signed an archive, or listen.
#
# It needs Linux, git, Go, Node.js 22, jq, GNU tar, tmux (for the editor), about 4 GB of disk, and the
# internet to fetch the three repositories, and what the Sonic Pi module is
# built from (Ruby, and the samples). It takes 20 to 40 minutes.
set -eu

[ "$(uname -s)" = Linux ] || { echo "final-check: needs Linux" >&2; exit 2; }
for t in git go node jq tar sha256sum cmp; do
	command -v "$t" >/dev/null || { echo "final-check: needs $t" >&2; exit 2; }
done
case $# in
0) set -- main main main ;;
3) ;;
*) echo "usage: scripts/final-check.sh [SUSYNTH GLICOL SONICPI]" >&2; exit 2 ;;
esac
case $(uname -m) in
x86_64 | aarch64) ;;
*) echo "final-check: no release is made for $(uname -m)" >&2; exit 2 ;;
esac
from=${FROM:-https://github.com/CurtisD4q}
notes=${NOTES:-}
unset NOTES # the modules' own release-notes.sh go by it too
if [ -n "$notes" ]; then
	[ -s "$notes" ] || { echo "final-check: there are no notes in $notes" >&2; exit 2; }
	notes=$(cd "$(dirname "$notes")" && pwd)/$(basename "$notes")
fi
secs=${SECONDS_OF_EACH:-8}
old=1.5.2
# shellcheck disable=SC2086 # three words
set -- "$@" ${PREVIOUS:-2.0.3 0.5.0 0.1.1}
[ $# = 6 ] || { echo "final-check: PREVIOUS is three versions, for example \"2.0.3 0.5.0 0.1.1\"" >&2; exit 2; }
was=${4#v} was_glicol=${5#v} was_sonicpi=${6#v}

work=$(mktemp -d "${TMPDIR:-/tmp}/susynth-final-check.XXXXXX")
mkdir "$work/log" "$work/tmp" "$work/stand-in" "$work/dist" "$work/build"
steps=0
failed=0
skipped=0
trap 'exit 130' INT TERM

# step NAME COMMAND... runs a function as one step. It fails where the
# function's first failing command does, and gives the reason: what `no` was
# told, or else the last thing that was printed.
step() {
	name=$1
	shift
	steps=$((steps + 1))
	log=$work/log/$steps.txt
	rm -f "$work/why" "$work/note"
	set +e
	(set -e; "$@") >"$log" 2>&1
	rc=$?
	set -e
	if [ $rc = 0 ]; then
		note=
		[ ! -s "$work/note" ] || note=": $(cat "$work/note")"
		echo "ok         $name$note"
		return
	fi
	if [ $rc = 77 ]; then
		skipped=$((skipped + 1))
		echo "not tried  $name: $(cat "$work/why")"
		return
	fi
	failed=$((failed + 1))
	if [ -s "$work/why" ]; then
		why=$(cat "$work/why")
	else
		why=$(grep -v '^[[:space:]]*$' "$log" | tail -n 1)
	fi
	echo "FAILED     $name: ${why:-it ended with $rc} ($log)"
}
no() { echo "$*" >"$work/why"; exit 1; }
note() { echo "$*" >"$work/note"; }
# has FILE WORDS: the words are in what was said
has() { grep -q -F -- "$2" "$1" || no "it does not say \"$2\""; }
# made FILE: an earlier step made it. If not, this one is not tried.
made() {
	[ -e "$1" ] || {
		echo "an earlier step did not make ${1##*/}" >"$work/why"
		exit 77
	}
}

# fetch NAME REF: the repository at that commit
fetch() {
	git clone -q "$from/$1" "$work/$1" || return
	git -C "$work/$1" checkout -q --detach "origin/$2" 2>/dev/null ||
		git -C "$work/$1" checkout -q --detach "$2" || return
	git -C "$work/$1" log -1 --format="$1 at %h, %cd: %s" --date=format:'%d %b %H:%M'
}
fetch susynth "$1" || { echo "final-check: no susynth at $1" >&2; rm -rf "$work"; exit 2; }
fetch susynth-glicol-module "$2" || { echo "final-check: no Glicol module at $2" >&2; rm -rf "$work"; exit 2; }
fetch susynth-sonicpi-module "$3" || { echo "final-check: no Sonic Pi module at $3" >&2; rm -rf "$work"; exit 2; }
su=$work/susynth
gl=$work/susynth-glicol-module
sp=$work/susynth-sonicpi-module

# building COMMAND...: as the workflows run it, with a home of its own
building() {
	HOME=$work/build GOPATH=$work/build/go GOCACHE=${GOCACHE:-$work/build/cache} GOFLAGS=-modcacherw \
		GOENV=off XDG_CONFIG_HOME='' XDG_CACHE_HOME='' "$@"
}
# title FILE: the version in the notes' first line
title() { sed -n '1s/^# .* \([0-9][0-9A-Za-z.-]*\)$/\1/p' "$1"; }
# shellcheck disable=SC2086 # three words
set -- ${VERSIONS:-$(title "${notes:-$su/docs/release-notes-next.md}") $(title "$gl/RELEASE-NOTES.md") $(title "$sp/RELEASE-NOTES.md")}
[ $# = 3 ] || { echo "final-check: three versions are needed, for example VERSIONS=\"2.0.0 0.4.1 0.1.0\"" >&2; rm -rf "$work"; exit 2; }
sv=${1#v} gv=${2#v} pv=${3#v}
echo "to be released: susynth $sv, Glicol module $gv, Sonic Pi module $pv${VERSIONS:+ (as given)}"
echo "built with $(cd "$su" && building go env GOVERSION)"
[ -n "${VERSIONS:-}" ] || echo "the versions are the notes' own: give VERSIONS to hold the notes to them"
echo

# --- the archives ---

# given KEY [TREE]: what release.yml gives pmin's workflow
given() { sed -n "s/^      $1: \"\(.*\)\"\$/\1/p" "${2:-$su}/.github/workflows/release.yml"; }

make_susynth() {
	cd "$su"
	targets=$(given targets)
	[ -n "$targets" ] || no "release.yml names no targets"
	NAME=$(given name) VERSION=$sv FILES=$(given files) HELPERS=$(given helpers) TARGETS=$targets \
		OUT=$work/dist/susynth building scripts/dist.sh
	note "$(echo "$targets" | wc -w) archives"
}
make_glicol() {
	cd "$gl"
	building ./pack.sh "$gv"
	cp "dist/glicol-$gv.tar.gz" "$work/dist/"
}
make_sonicpi() {
	cd "$sp"
	VERSION=$pv building ./build.sh
	# what is given out is the whole module, and not its effects alone
	[ "$(jq -r .kind dist/sonicpi/module.json)" = both ] || no "build.sh made the $(jq -r .kind dist/sonicpi/module.json) alone, and not the whole module"
	tar -C dist -czf "$work/dist/sonicpi-$pv.tar.gz" sonicpi
}
# the release before, for this computer, and its modules
make_before() {
	case $(uname -m) in x86_64) arch=amd64 ;; *) arch=arm64 ;; esac
	git -C "$su" worktree add -q --detach "$work/before/susynth" "v$was"
	git -C "$gl" worktree add -q --detach "$work/before/glicol" "v$was_glicol"
	git -C "$sp" worktree add -q --detach "$work/before/sonicpi" "v$was_sonicpi"
	cd "$work/before/susynth"
	NAME=$(given name "$PWD") VERSION=$was FILES=$(given files "$PWD") HELPERS=$(given helpers "$PWD") TARGETS=linux/$arch \
		OUT=$work/dist/susynth-$was building scripts/dist.sh
	cd "$work/before/glicol"
	building ./pack.sh "$was_glicol"
	cp "dist/glicol-$was_glicol.tar.gz" "$work/dist/"
	cd "$work/before/sonicpi"
	VERSION=$was_sonicpi building ./build.sh
	tar -C dist -czf "$work/dist/sonicpi-$was_sonicpi.tar.gz" sonicpi
	note "susynth $was, Glicol module $was_glicol, Sonic Pi module $was_sonicpi"
}
# the archives release.yml's last job asks for, each with what it has to hold
look_susynth() {
	cd "$work/dist/susynth"
	want=$(sed -n 's/^ *for t in \(.*\); do$/\1/p' "$su/.github/workflows/release.yml")
	[ -n "$want" ] || no "release.yml asks for no archives"
	for t in $want; do
		a=susynth-$sv-$t
		[ -s "$a.tar.gz" ] || no "there is no $a.tar.gz"
		grep -q "  $a.tar.gz\$" SHA256SUMS || no "$a.tar.gz is not in SHA256SUMS"
		tar -tzf "$a.tar.gz" >"$work/tmp/list" || no "$a.tar.gz is not whole"
		exe=
		case $t in windows-*) exe=.exe ;; esac
		for f in susynth$exe README.md LICENSE THIRD_PARTY/ $(given files | tr ' ' '\n' | sed 's|.*/||') $(given helpers | tr ' ' '\n' | sed "s|\$|$exe|"); do
			grep -q -x -F "$a/$f" "$work/tmp/list" || no "$a.tar.gz has no $f"
		done
	done
	sha256sum --quiet -c SHA256SUMS || no "an archive is not the one SHA256SUMS names"
}
look_module() { # look_module ARCHIVE FOLDER VERSION
	made "$1"
	rm -rf "$work/tmp/look"
	mkdir "$work/tmp/look"
	tar -C "$work/tmp/look" -xzf "$1"
	cd "$work/tmp/look/$2"
	[ "$(jq -r .version module.json)" = "$3" ] || no "module.json says version $(jq -r .version module.json), not $3"
	jq -r '.files[] | "\(.sha256)  \(.name)"' module.json | sha256sum --quiet --strict -c - || no "a file is not the one module.json names"
	for f in LICENSE THIRD-PARTY.md LICENSE-TEXTS.txt; do [ -s $f ] || no "it has no $f"; done
}

# --- people ---

# install.sh asks GitHub with gh or curl. Here neither reaches it: curl gives
# it the archives made above, and says 404 of anything else.
cat >"$work/stand-in/gh" <<'SH'
#!/bin/sh
exit 1
SH
cat >"$work/stand-in/curl" <<SH
#!/bin/sh
out=
while [ \$# -gt 0 ]; do
	case \$1 in
	-o) out=\$2; shift ;;
	-*) ;;
	*) url=\$1 ;;
	esac
	shift
done
case \$url in
https://api.github.com/repos/CurtisD4q/susynth/releases/latest) echo '  "tag_name": "v$sv",' ;;
https://github.com/CurtisD4q/susynth/releases/download/v$sv/*) cp "$work/dist/susynth/\${url##*/}" "\$out" ;;
https://github.com/CurtisD4q/susynth/releases/download/v$was/*) cp "$work/dist/susynth-$was/\${url##*/}" "\$out" ;;
*) echo "curl: (22) 404: \$url" >&2; exit 22 ;;
esac
SH
chmod 755 "$work/stand-in/"*

# person HOME COMMAND...: with nothing of yours but the PATH, and no internet
person() {
	h=$1
	shift
	env -i HOME="$h" PATH="$h/.local/bin:$work/stand-in:$PATH" LANG=C.UTF-8 TMPDIR="$work/tmp" \
		http_proxy=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 "$@"
}
does_install() { # does_install HOME [VERSION]: the latest, or that one
	version=${2:-$sv}
	if [ "$version" = "$was" ]; then made "$work/dist/susynth-$was/SHA256SUMS"; else made "$work/dist/susynth/SHA256SUMS"; fi
	person "$1" env ${2:+VERSION=$2} sh "$su/install.sh"
	[ -x "$1/.local/bin/susynth" ] || no "there is no ~/.local/bin/susynth after it"
	[ -x "$1/.local/bin/susynth-plughost" ] || no "there is no ~/.local/bin/susynth-plughost after it"
	person "$1" "$1/.local/bin/susynth" -version >"$work/tmp/said" || no "it does not start"
	has "$work/tmp/said" "susynth $version"
}
no_language() { # no_language HOME: what is said, and nothing is written
	made "$1/.local/bin/susynth"
	for c in check "render -o $work/tmp/none.wav"; do
		rm -f "$work/tmp/none.wav"
		# shellcheck disable=SC2086 # a command and its options
		if person "$1" "$1/.local/bin/susynth" $c "$su/examples/first.glicol" >"$work/tmp/said" 2>&1; then
			no "susynth ${c%% *} passed with no language"
		fi
		cat "$work/tmp/said"
		has "$work/tmp/said" "susynth has no language yet"
		has "$work/tmp/said" "susynth modules add"
	done
	[ ! -e "$work/tmp/none.wav" ] || no "it left a file it could not render"
}
adds() { # adds HOME ARCHIVE NAME VERSION [-replace]
	made "$1/.local/bin/susynth"
	made "$2"
	rm -rf "$1/Downloads"
	mkdir "$1/Downloads"
	tar -C "$1/Downloads" -xzf "$2"
	(cd "$1/Downloads" && person "$1" "$1/.local/bin/susynth" modules add ${5:-} "$3")
	rm -rf "$1/Downloads"
	person "$1" "$1/.local/bin/susynth" modules >"$work/tmp/said" 2>&1
	cat "$work/tmp/said"
	grep -q "^$3  *$4 " "$work/tmp/said" || no "susynth modules does not list $3 $4"
	person "$1" "$1/.local/bin/susynth" modules check "$3"
}
# sound FILE: it is a WAV file with something in it
sound() {
	[ -s "$1" ] || no "it wrote no ${1##*/}"
	[ "$(tail -c +45 "$1" | tr -d '\000' | head -c 1000 | wc -c)" = 1000 ] || no "${1##*/} is silent"
}
plays() {
	n=$work/new
	made "$n/.local/share/susynth/modules/glicol/module.json"
	mkdir -p "$n/.local/share/susynth/sets"
	cp "$su"/examples/*.glicol "$n/.local/share/susynth/sets/"
	person "$n" "$n/.local/bin/susynth" check "$n/.local/share/susynth/sets"
	for f in "$n"/.local/share/susynth/sets/*.glicol; do
		person "$n" "$n/.local/bin/susynth" render -seconds "$secs" -o "$work/tmp/new.wav" "$f"
		sound "$work/tmp/new.wav"
	done
	printf 'lead: saw 220 >> mull 0.1\n' >"$n/wrong.glicol"
	if person "$n" "$n/.local/bin/susynth" check "$n/wrong.glicol"; then no "check passed a set with a mistake in it"; fi
	set -- "$su"/examples/*.glicol
	note "$# checked and rendered, and one with a mistake refused"
}
effect() {
	n=$work/new
	made "$n/.local/share/susynth/modules/glicol/module.json"
	made "$n/.local/share/susynth/modules/sonicpi/module.json"
	printf 'lead: saw 220 >> mul 0.1\n' >"$n/dry.glicol"
	{ cat "$n/dry.glicol"; echo '// lead through reverb'; } >"$n/wet.glicol"
	for s in dry wet; do
		person "$n" "$n/.local/bin/susynth" render -seconds 3 -o "$work/tmp/$s.wav" "$n/$s.glicol"
		sound "$work/tmp/$s.wav"
	done
	if cmp -s "$work/tmp/dry.wav" "$work/tmp/wet.wav"; then no "the same sound with the effect and without"; fi
}
# a set in Sonic Pi's language, with an effect and a sample of the module's
ruby() { # ruby HOME
	n=$1
	made "$n/.local/share/susynth/modules/sonicpi/module.json"
	cat >"$n/whole.rb" <<'RB'
use_bpm 120
live_loop :beat do
  with_fx :reverb, room: 0.8 do
    sample :drum_heavy_kick
    play 60, release: 0.2
    sleep 1
  end
end
RB
	grep -v 'with_fx\|^  end' "$n/whole.rb" >"$n/dry.rb"
	grep -v sample "$n/whole.rb" >"$n/no-sample.rb"
	person "$n" "$n/.local/bin/susynth" check "$n/whole.rb"
	for s in whole dry no-sample again; do
		f=$n/$s.rb
		[ $s != again ] || f=$n/whole.rb
		person "$n" "$n/.local/bin/susynth" render -seconds "$secs" -o "$work/tmp/rb-$s.wav" "$f"
		sound "$work/tmp/rb-$s.wav"
	done
	cmp -s "$work/tmp/rb-whole.wav" "$work/tmp/rb-again.wav" || no "rendered twice, it is not the same"
	if cmp -s "$work/tmp/rb-whole.wav" "$work/tmp/rb-dry.wav"; then no "the same sound with the effect and without"; fi
	if cmp -s "$work/tmp/rb-whole.wav" "$work/tmp/rb-no-sample.wav"; then no "the same sound with the sample and without"; fi
	note "checked, the same twice, and its effect and its sample are heard"
}
# what a set in Sonic Pi's language is told: of a sound that is left out, which is a
# warning and no mistake, and of MIDI and OSC, which a render does not send
ruby_told() { # ruby_told HOME
	n=$1
	made "$n/.local/share/susynth/modules/sonicpi/module.json"
	printf 'live_loop :a do\n  sample :bd_haus\n  play 60\n  sleep 1\nend\n' >"$n/left.rb"
	person "$n" "$n/.local/bin/susynth" check "$n/left.rb" >"$work/tmp/said" 2>&1 || no "check does not pass a set with a sound that is left out"
	cat "$work/tmp/said"
	grep 'left.rb:2: ' "$work/tmp/said" | grep -q 'warning: .*bd_haus' || no "check does not warn of :bd_haus at its line"
	printf 'use_osc "localhost", 4560\nlive_loop :a do\n  midi 60\n  osc "/a", 1\n  play 60\n  sleep 1\nend\n' >"$n/sends.rb"
	rm -f "$work/tmp/sends.wav"
	person "$n" "$n/.local/bin/susynth" render -seconds "$secs" -o "$work/tmp/sends.wav" "$n/sends.rb" >"$work/tmp/said" 2>&1 ||
		no "a set that sends MIDI and OSC is not rendered"
	cat "$work/tmp/said"
	sound "$work/tmp/sends.wav"
	has "$work/tmp/said" "the MIDI and OSC that the set sends go out only as it is played live"
	note "a left-out sound is a warning, and a render says that it sends no MIDI and no OSC"
}
removes() {
	n=$work/new
	for m in glicol sonicpi; do
		made "$n/.local/share/susynth/modules/$m/module.json"
		person "$n" "$n/.local/bin/susynth" modules remove $m
	done
	# .had is susynth's own: it says which module played which ending, for who opens such a set later.
	left=$(find "$n/.local/share/susynth/modules" -mindepth 1 ! -name .had 2>/dev/null)
	[ -z "$left" ] || no "something is left in the modules folder: $left"
	no_language "$n"
}
uninstalls() {
	n=$work/new
	made "$n/.local/bin/susynth"
	mkdir -p "$n/.local/share/susynth/sets"
	cp "$su/examples/first.glicol" "$n/.local/share/susynth/sets/"
	person "$n" "$n/.local/bin/susynth" uninstall
	left=$(find "$n/.local/bin" "$n/.local/share/man" -type f 2>/dev/null)
	[ -z "$left" ] || no "it left $left"
	[ -e "$n/.local/share/susynth/sets/first.glicol" ] || no "it took the sets away"
}

# --- the updates ---

# sets_to TREES... TO: every set in the trees' examples and tests that is meant
# to play, a folder for each, and one that two trees have only once
sets_to() {
	first=$1 second=$2 dest=$3
	for tree in "$first" "$second"; do
		for d in examples internal/live/testdata/compat/ok internal/templates/sets; do
			[ -d "$tree/$d" ] || continue
			to=$dest/${tree##*/}-$(basename "$d")
			mkdir -p "$to"
			for f in "$tree/$d"/*.glicol; do
				[ "$tree" = "$second" ] && cmp -s "$f" "$first/$d/${f##*/}" && continue
				cp "$f" "$to/"
				[ ! -e "${f%.glicol}.sound" ] || cp "${f%.glicol}.sound" "$to/"
			done
		done
	done
	mkdir "$dest/own"
	cd "$dest/own"
	printf 'beat: seq 60 _ 60 60 >> sp \\knock\n' >sample.glicol
	printf 'lead: seq 60 63 67 _ >> sawsynth 0.01 0.2 >> mul 0.2\n// lead through reverb\n' >effect.glicol
	printf 'lead: saw 110 >> mul 0.2\n' >plain.glicol
	cp plain.glicol mixed.glicol
	printf '{"version":1,"set":"mixed.glicol","mix":{"tracks":{"lead":{"level":0.25}}}}\n' >mixed.state
}
# renders HOME PROGRAM SETS OUT: each set to a file of its own
renders() {
	rm -rf "$4"
	mkdir -p "$4"
	(cd "$3" && find . -name '*.glicol' | sort | grep -E -e "${SETS:-.}" -e '^\./own/') | while read -r f; do
		o=$4/$(echo "${f#./}" | tr / ,).wav
		person "$1" "$2" render -seconds "$secs" -o "$o" "$3/${f#./}" >"$o.said" 2>&1 || rm -f "$o"
	done
}
# own FOLDER: the four sets made here are heard there, and the mix kept with one
own() {
	for f in sample effect plain mixed; do sound "$1/own,$f.glicol.wav"; done
	if cmp -s "$1/own,plain.glicol.wav" "$1/own,mixed.glicol.wav"; then no "the mix kept with a set is not heard"; fi
}

# from the release before this one, and back

b=$work/person
theirs=$b/.local/share/susynth
exe=$b/.local/bin/susynth
before_person() {
	made "$exe"
	made "$theirs/modules/glicol/module.json"
	mkdir -p "$theirs/sets" "$theirs/samples/knock"
	git -C "$su" worktree add -q --detach "$work/$old" "v$old" 2>/dev/null || [ -d "$work/$old" ]
	sets_to "$work/$old" "$su" "$theirs/sets"
	printf 'hit: sin 330 >> mul 0.3\n' >"$b/hit.glicol"
	person "$b" "$exe" render -raw -seconds 0.3 -o "$theirs/samples/knock/a.wav" "$b/hit.glicol"
	(cd "$theirs" && find sets samples -type f -exec sha256sum {} + | sort) >"$work/before-files"
	renders "$b" "$exe" "$theirs/sets" "$work/tmp/before"
	renders "$b" "$exe" "$theirs/sets" "$work/tmp/again"
	own "$work/tmp/before"
	cd "$work/tmp/before"
	set -- *.wav
	played=$#
	set -- *.said
	note "$played of $# sets played"
}
# susynth alone is updated at first: it plays with the modules that are there
updates_susynth() {
	made "$work/tmp/again"
	does_install "$b"
	person "$b" "$exe" modules >"$work/tmp/said" 2>&1
	cat "$work/tmp/said"
	grep -q "^glicol  *$was_glicol " "$work/tmp/said" || no "the Glicol module that was there is not"
	(SETS=; renders "$b" "$exe" "$theirs/sets/own" "$work/tmp/between") # the four, whichever are chosen
	for f in effect plain mixed; do sound "$work/tmp/between/$f.glicol.wav"; done
}
the_same() {
	made "$work/tmp/again"
	made "$theirs/modules/glicol/module.json"
	[ "$(jq -r .version "$theirs/modules/glicol/module.json")" = "$gv" ] || no "it has not the new Glicol module"
	renders "$b" "$exe" "$theirs/sets" "$work/tmp/after"
	own "$work/tmp/after"
	(cd "$theirs" && sha256sum --quiet -c "$work/before-files") || no "a set or a sample is not as it was"
	known=$su/scripts/final-check-sounds.txt
	cd "$work/tmp/before"
	same=0 told=0 random='' differ='' needless=''
	for f in *.wav; do
		name=${f%.glicol.wav}
		listed=$(awk -v n="$name" '$1 == n' "$known")
		if [ -s "../after/$f" ] && cmp -s "$f" "../after/$f"; then
			same=$((same + 1))
			[ -z "$listed" ] || needless="$needless $name"
		elif [ -s "../after/$f" ] && ! cmp -s "$f" "../again/$f"; then
			random="$random $name"
		elif [ -s "../after/$f" ] && [ -n "$listed" ]; then
			told=$((told + 1))
			echo "$listed"
		else
			tail -n 3 "../after/$f.said"
			differ="$differ $name"
			[ -s "../after/$f" ] || differ="$differ (does not play)"
		fi
	done
	[ -z "$differ" ] || no "not as in $was, and not in final-check-sounds.txt:$differ"
	[ -z "$needless" ] || no "as in $was, though final-check-sounds.txt says not:$needless"
	[ $same -gt 0 ] || no "none could be compared"
	note "$same sets give the same bytes, and $told do not for the reason written down${random:+; at random in $was too, and play:$random}"
}
# back to the release before, as its notes say: its modules first, while this one is
# there, for the release before cannot read the new ones; and then that release
goes_back() {
	made "$work/tmp/after"
	adds "$b" "$work/dist/sonicpi-$was_sonicpi.tar.gz" sonicpi "$was_sonicpi" -replace
	adds "$b" "$work/dist/glicol-$was_glicol.tar.gz" glicol "$was_glicol" -replace
	does_install "$b" "$was"
	person "$b" "$exe" modules || no "susynth $was cannot read a module that is there"
	(cd "$theirs" && sha256sum --quiet -c "$work/before-files") || no "a set or a sample is not as it was"
	renders "$b" "$exe" "$theirs/sets" "$work/tmp/back"
	cd "$work/tmp/before"
	n=0 differ=
	for f in *.wav; do
		if [ -s "../back/$f" ] && cmp -s "$f" "../back/$f"; then n=$((n + 1)); continue; fi
		[ -s "../back/$f" ] && ! cmp -s "$f" "../again/$f" || differ="$differ ${f%.glicol.wav}"
	done
	[ -z "$differ" ] || no "not as they were in $was:$differ"
	note "$n sets give the bytes they gave"
}

# the starter sets, which the editor puts into the sets folder as it starts

ed=$work/starters
# edits UNTIL...: the editor of the home $ed, started in a terminal of its own and ended once
# the command after it holds
edits() {
	command -v tmux >/dev/null || {
		echo "there is no tmux to start the editor in" >"$work/why"
		exit 77
	}
	(cd "$ed" && person "$ed" TERM=xterm-256color tmux -L "final-check-$$" -f /dev/null new-session -d -x 120 -y 40 \
		"$ed/.local/bin/susynth -no-recovery -sink none 2>$ed/editor.txt")
	n=0
	until "$@"; do
		n=$((n + 1))
		if [ $n -gt 120 ]; then
			person "$ed" tmux -L "final-check-$$" capture-pane -p || :
			cat "$ed/editor.txt"
			person "$ed" tmux -L "final-check-$$" kill-server || :
			no "the editor did not do it in two minutes: $*"
		fi
		sleep 1
	done
	sleep 1 # it writes them one after another
	person "$ed" tmux -L "final-check-$$" kill-server
}
starters() {
	does_install "$ed" "$was"
	adds "$ed" "$work/dist/glicol-$was_glicol.tar.gz" glicol "$was_glicol"
	sets=$ed/.local/share/susynth/sets
	edits test -s "$sets/template-techno.glicol"
	echo '// a line of mine' >>"$sets/template-dnb.glicol"
	mkdir "$ed/before"
	cp "$sets"/template-*.glicol "$ed/before/"
	does_install "$ed"
	adds "$ed" "$work/dist/glicol-$gv.tar.gz" glicol "$gv" -replace
	edits renewed "$sets/template-house.glicol"
	new=
	for f in "$ed"/before/*; do
		cmp -s "$f" "$sets/${f##*/}" || new="$new ${f##*/}"
	done
	case "$new " in
	*" template-dnb.glicol "*) no "a starter set that was changed is not as it was left" ;;
	esac
	for t in house lofi techno; do
		renewed "$sets/template-$t.glicol" || no "template-$t, which nobody changed, is not brought up to date"
		person "$ed" "$ed/.local/bin/susynth" check "$sets/template-$t.glicol"
	done
	note "brought up to date:$new; template-dnb, which was changed, is as it was left"
}
renewed() { [ -s "$1" ] && ! cmp -s "$ed/before/${1##*/}" "$1"; }

# from 1.5.2, which had Glicol in it, another name, and other folders

u=$work/update
before=$u/.local/share/susynth-glicol
after=$u/.local/share/susynth
old_susynth=$work/old/susynth-glicol
mkdir -p "$work/new" "$b" "$u" "$ed"

old_person() {
	git -C "$su" worktree add -q --detach "$work/$old" "v$old" 2>/dev/null || [ -d "$work/$old" ]
	cd "$work/$old"
	mkdir -p "$work/old"
	for c in susynth-glicol susynth-glicol-plughost; do
		building env CGO_ENABLED=0 go build -trimpath -ldflags "-X main.Version=$old" -o "$work/old/$c" "./cmd/$c"
	done
	mkdir -p "$before/sets" "$before/samples/knock" "$u/.config/susynth-glicol"
	sets_to "$work/$old" "$su" "$before/sets"
	printf 'hit: sin 330 >> mul 0.3\n' >"$u/hit.glicol"
	person "$u" "$old_susynth" render -raw -seconds 0.3 -o "$before/samples/knock/a.wav" "$u/hit.glicol"
	printf '{"theme":"nord","bpm":97}\n' >"$u/.config/susynth-glicol/config.json"
	(cd "$before" && find sets samples -type f -exec sha256sum {} + | sort) >"$work/theirs"
	person "$u" "$old_susynth" render -seconds "$secs" -o "$work/tmp/old.wav" "$before/sets/own/plain.glicol"
	sound "$work/tmp/old.wav"
}
updates() {
	made "$old_susynth"
	does_install "$u"
	[ -d "$after/sets" ] && [ ! -d "$before/sets" ] || no "the sets are not in ~/.local/share/susynth"
	(cd "$after" && sha256sum --quiet -c "$work/theirs") || no "a set or a sample is not as it was"
	[ "$(jq -r '"\(.theme) \(.bpm)"' "$u/.config/susynth/config.json")" = "nord 97" ] || no "the settings are not as they were"
	no_language "$u"
}
old_plays() {
	made "$after/modules/glicol/module.json"
	made "$after/modules/sonicpi/module.json"
	renders "$u" "$u/.local/bin/susynth" "$after/sets" "$work/tmp/from-old"
	own "$work/tmp/from-old"
	cmp -s "$work/tmp/old.wav" "$work/tmp/from-old/own,plain.glicol.wav" || no "a set of Glicol's own nodes does not sound as in $old"
	silent=
	cd "$work/tmp/from-old"
	for f in *.said; do [ -s "${f%.said}" ] || silent="$silent ${f%.glicol.wav.said}"; done
	[ -z "$silent" ] || no "does not play:$silent"
	set -- *.wav
	note "$# sets play"
}

# --- your own home ---

# mine lists what susynth keeps in the real home folder
mine() {
	for d in "${XDG_DATA_HOME:-$HOME/.local/share}" "${XDG_CONFIG_HOME:-$HOME/.config}" "${XDG_CACHE_HOME:-$HOME/.cache}"; do
		find "$d/susynth" "$d/susynth-glicol" -printf '%p %s %T@\n' 2>/dev/null || :
	done
	find "$HOME/.local/bin" -name 'susynth*' -printf '%p %s %T@\n' 2>/dev/null || :
}
not_mine() { mine | cmp -s - "$work/mine" || no "susynth's folders in $HOME changed meanwhile: was susynth open?"; }
mine >"$work/mine"

step "notes of susynth $sv${notes:+, from $notes}" env ${notes:+NOTES="$notes"} sh "$su/scripts/release-notes.sh" "v$sv"
step "notes of the Glicol module $gv" sh "$gl/release-notes.sh" "v$gv"
step "notes of the Sonic Pi module $pv" sh "$sp/release-notes.sh" "v$pv"
step "make susynth's archives" make_susynth
step "susynth's archives are all there, and whole" look_susynth
step "make the Glicol module's archive" make_glicol
step "the Glicol module's archive is whole" look_module "$work/dist/glicol-$gv.tar.gz" glicol "$gv"
step "make the Sonic Pi module's archive" make_sonicpi
step "the Sonic Pi module's archive is whole" look_module "$work/dist/sonicpi-$pv.tar.gz" sonicpi "$pv"

step "a new person: install" does_install "$work/new"
step "a new person: told that there is no language" no_language "$work/new"
step "a new person: add the Glicol module" adds "$work/new" "$work/dist/glicol-$gv.tar.gz" glicol "$gv"
step "a new person: add the Sonic Pi module" adds "$work/new" "$work/dist/sonicpi-$pv.tar.gz" sonicpi "$pv"
step "a new person: check and render the examples" plays
step "a new person: an effect is heard" effect
step "a new person: a set in Sonic Pi's language" ruby "$work/new"
step "a new person: what such a set is told" ruby_told "$work/new"
step "a new person: remove both modules" removes
step "a new person: uninstall, and the sets stay" uninstalls

step "the release before: make it, and its modules" make_before
step "from $was: install it" does_install "$b" "$was"
step "from $was: add its Glicol module" adds "$b" "$work/dist/glicol-$was_glicol.tar.gz" glicol "$was_glicol"
step "from $was: add its Sonic Pi module" adds "$b" "$work/dist/sonicpi-$was_sonicpi.tar.gz" sonicpi "$was_sonicpi"
step "from $was: sets, a sample and a mix, rendered twice" before_person
step "from $was: update susynth, which plays with the modules that are there" updates_susynth
step "from $was: put the new Glicol module in its place" adds "$b" "$work/dist/glicol-$gv.tar.gz" glicol "$gv" -replace
step "from $was: put the new Sonic Pi module in its place" adds "$b" "$work/dist/sonicpi-$pv.tar.gz" sonicpi "$pv" -replace
step "from $was: the sets sound the same, or it is written down why not" the_same
step "from $was: a set in Sonic Pi's language" ruby "$b"
step "from $was: what such a set is told" ruby_told "$b"
step "back, its modules first and then $was: every set as it was" goes_back
step "from $was: the starter sets, one of them changed" starters

step "1.5.2, with sets, a sample, a mix and a setting" old_person
step "from 1.5.2: install, and everything is moved" updates
step "from 1.5.2: add the Glicol module" adds "$u" "$work/dist/glicol-$gv.tar.gz" glicol "$gv"
step "from 1.5.2: add the Sonic Pi module" adds "$u" "$work/dist/sonicpi-$pv.tar.gz" sonicpi "$pv"
step "from 1.5.2: the sets play" old_plays
step "your own home folder is as it was" not_mine

echo
if [ $((failed + skipped)) != 0 ]; then
	echo "final check: FAILED. Of $steps steps, $failed failed and $skipped could not be tried. What was made is in $work"
	exit 1
fi
[ -z "${SETS:-}" ] || echo "only the sets with $SETS in their names were rendered after the updates: this is no final check"
if [ -n "${KEEP:-}" ]; then
	echo "final check: all $steps steps passed. What was made is in $work"
else
	rm -rf "$work"
	echo "final check: all $steps steps passed"
fi
