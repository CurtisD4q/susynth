#!/bin/sh
# Installs susynth on this machine: downloads the latest release for
# it, checks it against the release's SHA256SUMS, and runs
# `susynth install`, which puts susynth in ~/.local/bin.
# Nothing is left behind but the installed program; run
# `susynth uninstall` to remove it.
#
# susynth comes with no language, and plays nothing until one is added: each
# is a module, a folder that `susynth modules add` takes. Installing ends by
# saying which to add and how. An update from 1.5.2 or older, which had
# Glicol inside it, needs the same. This script adds no module itself.
#
# The latest release is the newest full one or, while there are only
# pre-releases, the newest pre-release.
#
#   sh install.sh                 for you, in ~/.local/bin
#   sh install.sh --system        for everyone, in /usr/local (asks for sudo)
#   VERSION=0.2.0 sh install.sh   a given release instead of the latest
#   ATTEST=require sh install.sh  refuse unless who built it can be checked
#   ATTEST=skip sh install.sh     check the checksum only
#
# Two checks. The checksum shows the download arrived whole. The build
# attestation shows who built it: that the archive came out of pmin's
# release workflow run for this repository, and was not put on the release
# page some other way. The attestation is checked with the GitHub CLI when
# it is logged in; without it the script says so and goes by the checksum.
#
# It uses the GitHub CLI (gh) when you are logged in, which also works while
# the repository is private, and curl otherwise.
set -eu

name=susynth
repo=CurtisD4q/susynth

say() { printf '%s\n' "$*" >&2; }
die() { say "install: $*"; exit 1; }

case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) die "no release for $(uname -s); build from source instead (see the README)" ;;
esac
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) die "no release for $(uname -m); build from source instead (see the README)" ;;
esac

if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
	via=gh
elif command -v curl >/dev/null 2>&1; then
	via=curl
else
	die "needs gh (logged in) or curl"
fi

# GitHub's "latest" leaves pre-releases out; while there are only
# pre-releases, the newest of them is the one to install.
tag=${VERSION:+v${VERSION#v}}
if [ -z "$tag" ]; then
	if [ $via = gh ]; then
		tag=$(gh api "repos/$repo/releases/latest" --jq .tag_name 2>/dev/null) ||
			tag=$(gh api "repos/$repo/releases?per_page=1" --jq '.[0].tag_name // empty') || tag=
	else
		tag=$(curl -fsSL "https://api.github.com/repos/$repo/releases/latest" 2>/dev/null | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)
		[ -n "$tag" ] || tag=$(curl -fsSL "https://api.github.com/repos/$repo/releases?per_page=1" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)
	fi
	[ -n "$tag" ] || die "cannot find a release of $repo (if it is private, log in with gh auth login and run this again)"
fi
v=${tag#v}
archive="$name-$v-$os-$arch.tar.gz"

# failed says why a download did not work. Up to 1.5.2 the program had
# another name, and those releases hold nothing this script can install.
failed() {
	case $v in
	0.* | 1.[0-4] | 1.[0-4].* | 1.5 | 1.5.[0-2]) die "release $v is from when the program was called susynth-glicol, and has no $archive. Install a newer release if there is one, or build from source (see the README)" ;;
	esac
	die "download failed: is there a release $v with $archive in it? See https://github.com/$repo/releases"
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
say "Downloading $name $v for $os/$arch…"
if [ $via = gh ]; then
	gh release download "$tag" --repo "$repo" --dir "$tmp" --pattern "$archive" --pattern SHA256SUMS || failed
else
	base="https://github.com/$repo/releases/download/$tag"
	curl -fsSL -o "$tmp/$archive" "$base/$archive" || failed
	curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || failed
fi

want=$(grep "  $archive\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)
[ -n "$want" ] || die "$archive is not in SHA256SUMS"
if command -v sha256sum >/dev/null 2>&1; then
	got=$(sha256sum "$tmp/$archive" | cut -d' ' -f1)
else
	got=$(shasum -a 256 "$tmp/$archive" | cut -d' ' -f1)
fi
[ "$got" = "$want" ] || die "$archive does not match its checksum; nothing was installed"

attest=${ATTEST:-auto}
case $attest in
auto | require | skip) ;;
*) die "ATTEST is auto, require or skip, not $attest" ;;
esac
# GitHub keeps no attestations for a person's private repositories, so
# their releases have none to check.
private=
if [ $via = gh ] && [ "$attest" = auto ] && [ "$(gh api "repos/$repo" --jq .private 2>/dev/null)" = true ]; then
	private=1
fi
if [ "$attest" = skip ]; then
	say "Checked against its checksum only (ATTEST=skip)."
elif [ -n "$private" ]; then
	say "Checked against its checksum only: $repo is private, and GitHub keeps no build attestations for it."
elif [ $via = gh ] && gh attestation verify --help >/dev/null 2>&1; then
	if gh attestation verify "$tmp/$archive" --repo "$repo" --signer-repo CurtisD4q/pmin >"$tmp/attest.out" 2>&1; then
		say "Verified: built by the release workflow for $repo."
	else
		cat "$tmp/attest.out" >&2
		die "cannot verify who built $archive; nothing was installed. If this machine cannot reach the verification service, ATTEST=skip installs on the checksum alone."
	fi
elif [ "$attest" = require ]; then
	die "ATTEST=require needs the GitHub CLI, logged in (gh auth login), new enough to have 'gh attestation'; nothing was installed"
else
	say "Checked against its checksum only. To also check who built it, log in with the GitHub CLI (gh auth login) and run this again."
fi

tar -C "$tmp" -xzf "$tmp/$archive"
bin="$tmp/$name-$v-$os-$arch/$name"
case " $* " in
*" --system "*)
	if [ "$(id -u)" != 0 ]; then
		say "Installing for everyone needs the administrator: running sudo $name install $*"
		say "susynth comes with no language. Each person who plays adds one for themselves, without sudo:"
		say "  git clone https://github.com/CurtisD4q/susynth-glicol-module"
		say "  susynth modules add susynth-glicol-module"
		sudo "$bin" install "$@"
		exit
	fi
	;;
*)
	# The program under its old name stays where it is. Its own uninstall no
	# longer finds what to remove: susynth moves the folder that says so to
	# its new name, with the person's sets. So this says what to type.
	old=
	for f in "$HOME/.local/bin/susynth-glicol" "$HOME/.local/bin/susynth-glicol-plughost" \
		"${XDG_DATA_HOME:-$HOME/.local/share}/man/man1/susynth-glicol.1"; do
		[ ! -e "$f" ] || old="$old '$f'"
	done
	if [ -n "$old" ]; then
		say "The program under its old name, susynth-glicol, is still here, and nothing uses it now."
		say "Your sets, samples and settings are not part of it: they go with you. To remove it:"
		say "  rm$old"
	fi
	;;
esac
"$bin" install "$@"
