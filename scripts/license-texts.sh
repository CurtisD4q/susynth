#!/bin/sh
# license-texts.sh writes licenses/LICENSE-TEXTS.txt, which release archives
# carry (FILES in the Makefile, files in .github/workflows/release.yml): the
# licences of what is compiled into the program and is not in vendor/, which
# dist.sh sees to. That is Glicol, this repository's own Glicol code, the Rust
# crates in the two engines, and Go.
#
#   scripts/license-texts.sh
#
# Run it again when glicol/Cargo.lock or glicol/v0135/Cargo.lock changes. It
# needs cargo and Python 3, fetches the crates the lock files name, checked
# against the lock files, into a folder of its own, and takes Go's two files
# from the Go that go.mod asks for (GO_LICENSES names another folder with
# them).
set -eu

cd "$(dirname "$0")/.."
root=$(pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
golic=${GO_LICENSES:-$(go env GOROOT)}

cp -R glicol "$tmp/glicol"
for d in . v0135; do
	(
		cd "$tmp/glicol/$d"
		cargo vendor --quiet --locked --versioned-dirs "$tmp/crates" --no-delete >/dev/null
		# what is linked in: no build scripts, no macros, no tests
		cargo tree --quiet --locked --target wasm32-wasip1 \
			-e normal,no-proc-macro --prefix none -f '{p}' |
			awk '{ sub(/^v/, "", $2); print $1, $2 }' | sort -u
	) >"$tmp/tree-$d"
done

python3 -I - "$root" "$tmp" "$golic" <<'PY'
import os, re, sys, tomllib

root, tmp, golic = sys.argv[1:]
engines = {"0.13.4": "tree-.", "0.13.5": "tree-v0135"}
crates = {}
for engine, tree in engines.items():
    for line in open(os.path.join(tmp, tree)):
        name, version = line.split()
        crates.setdefault((name, version), []).append(engine)

texts = []  # [text, [whose]], a text that several share given once


def add(whose, path):
    text = open(path, encoding="utf-8").read().replace("\r\n", "\n")
    text = "\n".join(l.rstrip() for l in text.split("\n")).strip("\n")
    for t in texts:
        if t[0] == text:
            t[1].append(whose)
            return
    texts.append([text, [whose]])


add("Glicol 0.13.4 (glicol, glicol_parser, glicol_synth)", f"{root}/glicol/vendor/glicol/LICENSE")
for d in ("glicol_parser", "glicol_synth"):
    if open(f"{root}/glicol/vendor/{d}/LICENSE").read() != open(f"{root}/glicol/vendor/glicol/LICENSE").read():
        sys.exit(f"glicol/vendor/{d}/LICENSE is no longer the same as glicol's")
for d in ("glicol", "glicolrun", "glicoljs", "glicolvm"):
    add(f"susynth's own Glicol code, internal/{d}", f"{root}/internal/{d}/LICENSE")
add("Go's standard library and runtime: LICENSE", f"{golic}/LICENSE")
add("Go's standard library and runtime: PATENTS", f"{golic}/PATENTS")

rows, bare = [], []
for (name, version), where in sorted(crates.items()):
    if name.startswith("glicol-host") or (name.startswith("glicol") and version == "0.13.4"):
        continue  # this repository's own, and Glicol's above
    d = f"{tmp}/crates/{name}-{version}"
    pkg = tomllib.load(open(f"{d}/Cargo.toml", "rb"))["package"]
    declares = pkg.get("license") or "the file " + pkg["license-file"]
    files = [f for f in sorted(os.listdir(d))
             if re.match(r"(licen[cs]e|copying|copyright|notice|unlicense)", f, re.I)
             and os.path.isfile(f"{d}/{f}")]
    for f in files:
        add(f"{name} {version}: {f}", f"{d}/{f}")
    if not files:
        by = "; ".join(re.sub(r"\s*<[^>]*>", "", a) for a in pkg.get("authors", []))
        bare.append(f"  {name} {version}: {declares}; authors: {by or 'none named'}")
    rows.append(f"  {name} {version}\n    declares {declares}; in the engine for Glicol {' and '.join(where)}\n"
                f"    source: https://crates.io/crates/{name}/{version}"
                + (f" ({pkg['repository']})" if pkg.get("repository") else ""))

line = "=" * 78
out = ["""Licences of code compiled into susynth that is not in vendor/
Written by scripts/license-texts.sh; do not change it by hand.

What this holds: the licence files of Glicol, of susynth's own Glicol code, of
the Rust crates linked into Glicol's two engines, and of Go. The licences of
the Go libraries are in THIRD_PARTY/ in a release archive, and in vendor/ in
the source. LICENSES.md says which part of susynth is under which licence.

Each crate's files are those at the top of its package on crates.io. A text
that several share is given once, under all their names.

The crates, with the licence each one's own Cargo.toml declares:
""", "\n".join(rows),
       "\nThese crates have no licence file in their package, only what they declare:\n",
       "\n".join(bare)]
for text, whose in texts:
    out += ["\n" + line, "\n".join(whose), line + "\n", text]
os.makedirs(f"{root}/licenses", exist_ok=True)
with open(f"{root}/licenses/LICENSE-TEXTS.txt", "w", encoding="utf-8") as f:
    f.write("\n".join(out) + "\n")
print(f"licenses/LICENSE-TEXTS.txt: {len(rows)} crates, {len(texts)} texts, {len(bare)} crates with no licence file")
PY
