#!/bin/sh
# release-notes.sh gives the text of a release, from docs/release-notes-next.md,
# and fails when that is not the text of this release. release.yml runs it
# before anything is built or published.
#
#   scripts/release-notes.sh            # checks the file, whatever its version
#   scripts/release-notes.sh v2.0.0     # and that it is the notes of 2.0.0
#
# The version is in the file's first line and nowhere else:
#
#   # susynth 2.0.0
#
# It is refused if the file is missing or empty, if its first line names
# another version, if it still says it is a draft, if it names a download of
# susynth's of another version (a module's has a number of its own), and if
# it has a link that only works inside the repository. The first line is not
# printed: it is the release's title.
set -eu
cd "$(dirname "$0")/.."
name=susynth
file=${NOTES:-docs/release-notes-next.md}

no() {
	echo "release-notes: $file: $*" >&2
	exit 1
}

[ -s "$file" ] || no "is missing or empty"
first=$(head -n 1 "$file")
version=${first#"# $name "}
case $version in
"$first" | *[!0-9A-Za-z.-]* | [!0-9]*) no "its first line has to be \"# $name VERSION\", and is \"$first\"" ;;
esac
want=${1:-$version}
[ "$version" = "${want#v}" ] || no "is for $version, not ${want#v}: change its first line, or the tag"
tail -n +2 "$file" | grep -q '[^[:space:]]' || no "has a title and no text"

found=$(grep -n -i -E '\(draft\)|^a draft|draft for|nothing (here )?is published|has no number yet' "$file" || :)
[ -z "$found" ] || no "still speaks of a draft:
$found"
found=$(grep -n -o -E "$name[a-z-]*-[0-9]+\.[0-9]+\.[0-9]+\.tar\.gz" "$file" | grep -v -F -- "-$version.tar.gz" || :)
[ -z "$found" ] || no "names a download of another version than $version:
$found"
found=$(grep -n -o -E '\]\([^)]*\)' "$file" | grep -v -E '\]\((https://|#)' || :)
[ -z "$found" ] || no "has links that lead nowhere from a release's page (write them whole, https://…):
$found"
[ "$(wc -c <"$file")" -lt 120000 ] || no "is longer than a release's text may be"

tail -n +2 "$file" | sed '/./,$!d'
