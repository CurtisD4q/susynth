#!/bin/sh
# license-texts.sh writes licenses/LICENSE-TEXTS.txt, which release archives
# carry (FILES in the Makefile, files in .github/workflows/release.yml): the
# licences of what is compiled into the program and is not in vendor/, which
# dist.sh sees to. That is Go, the two folders of ours that are under MIT, and
# the table of sung vowels' formants, which is Sonic Pi's.
#
#   scripts/license-texts.sh
#
# Go's two files are taken from the Go that go.mod asks for; GO_LICENSES
# names another folder with them.
set -eu

cd "$(dirname "$0")/.."
golic=${GO_LICENSES:-$(go env GOROOT)}
own=internal/glicolrun/LICENSE
cmp "$own" internal/glicolvm/LICENSE # one text for both

text() { # whose, file
	line="=============================================================================="
	printf '\n%s\n%s\n%s\n\n' "$line" "$1" "$line"
	cat "$2"
}
{
	cat <<'EOF'
Licences of code compiled into susynth that is not in vendor/
Written by scripts/license-texts.sh; do not change it by hand.

The licences of the Go libraries are in THIRD_PARTY/ in a release archive, and
in vendor/ in the source. LICENSES.md says which part of susynth is under which
licence. A module that is added to susynth has licences of its own.
EOF
	text "susynth's internal/glicolrun and internal/glicolvm" "$own"
	text "The table of sung vowels' formants, kit/voice/formants.go" kit/voice/LICENSE-formants
	text "Go's standard library and runtime: LICENSE" "$golic/LICENSE"
	text "Go's standard library and runtime: PATENTS" "$golic/PATENTS"
} >licenses/LICENSE-TEXTS.txt
