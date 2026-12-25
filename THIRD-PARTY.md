# Third-party code and files in susynth

A list of what is there. It is not legal advice, and says nothing of what is allowed.

Read at commit `51532e2` (24 December 2026). susynth's own code is under Apache-2.0
(`LICENSE`); `LICENSES.md` says which parts of this repository are under another licence.
This file lists what comes from other people: the Go libraries in `vendor/`, Glicol's engine
and the Rust crates built into it, and every file the program carries inside itself.

## What to look at

- **One thing here is not under MIT, Apache-2.0 or BSD: the crate smartstring 1.0.1, under
  MPL-2.0 (or later).** It is inside both engine files (`internal/glicolvm/*.wasm.gz`),
  brought in by rhai. No Go library in `vendor/` is under GPL, LGPL, AGPL or MPL, and every
  one has a licence file.
- **One vendored library has a `NOTICE` file: wazero.** susynth's own `NOTICE` carries its
  two lines. No other library in `vendor/` has one.
- **Four libraries hold code under a second licence or from a second author**, in files
  beside their own: goja, oto, purego and regexp2 (the table's notes say which).
- **A release archive carries** `LICENSE`, `NOTICE`, `LICENSES.md`, this file, a folder
  `THIRD_PARTY/` with the `LICENSE` of each of the 18 libraries and wazero's `NOTICE`, and
  `LICENSE-TEXTS.txt`: the licence files of Glicol, of the crates in its engines, and of Go
  (`licenses/LICENSE-TEXTS.txt` here). It does not carry `LICENSE_LUCENE`, `LICENSE_V8`,
  `LICENSE-oboe` or `ATTRIB`, which the notes below name.

## The Go libraries in `vendor/`

All 18 modules that `vendor/modules.txt` names. All 18 are compiled into `susynth` on Linux;
`susynth-plughost` has four of them (min-sys, min-tools, purego, golang.org/x/sys). The
licence is the one the text of the module's own `LICENSE` file is, read here; "holder" is
the copyright line that file gives, where it gives one.

| Module | Version | Licence | Holder, as its file says | Other files and notes |
| --- | --- | --- | --- | --- |
| github.com/CurtisD4q/min-base | 3be6186620ce (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-contracts | c2fc7902a318 (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-kit | 1194c9996418 (23 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-media | ca5a8ef5b7d3 (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-sys | 5ee73b0ff36d (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-tools | ebbfc69fd79c (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/dlclark/regexp2/v2 | v2.15.1 | MIT | Doug Clark | `ATTRIB` says parts are ported from dotnet/corefx (MIT, .NET Foundation), with tests from Go (BSD) and Mono (MIT), and gives those three texts |
| github.com/dop251/goja | 9812e7653544 (20 Dec 2026) | MIT | Dmitry Panov; Robert Krimen | `ftoa/LICENSE_LUCENE`: a permission notice of Lucent Technologies, 1998-1999. `ftoa/internal/fast/LICENSE_V8`: BSD-3-Clause, the V8 project authors |
| github.com/ebitengine/oto/v3 | v3.5.1 | Apache-2.0 | none filled in; its files say The Oto Authors | `internal/oboe/LICENSE-oboe`: Apache-2.0; 138 files there say The Android Open Source Project. Those files are for Android and are not compiled on Linux |
| github.com/ebitengine/purego | v0.11.3 | Apache-2.0 | none filled in; its files say The Ebitengine Authors | 23 files in `internal/fakecgo` and three `abi_*.h` name The Go Authors; the three headers, and others among them, say "a BSD-style license that can be found in the LICENSE file". The `LICENSE` file in this folder is Apache-2.0; Go's BSD text is not in it |
| github.com/go-sourcemap/sourcemap | v2.1.4+incompatible | BSD-2-Clause | The github.com/go-sourcemap/sourcemap Contributors | |
| github.com/google/pprof | ca7c90aa472b (13 Dec 2026) | Apache-2.0 | none filled in; its files say Google Inc. | `AUTHORS`. Here because goja imports it |
| github.com/hajimehoshi/go-mp3 | v0.3.4 | Apache-2.0 | none filled in; its files say Hajime Hoshi | `AUTHORS` |
| github.com/jfreymuth/oggvorbis | v1.0.6 | MIT | Johann Freymuth | |
| github.com/jfreymuth/pulse | v0.1.3 | MIT | Johann Freymuth | |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 | wazero authors | `NOTICE`: "wazero / Copyright 2020-2023 wazero authors" |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause | The Go Authors | `PATENTS`: Google's patent grant for Go |
| golang.org/x/text | v0.45.0 | BSD-3-Clause | The Go Authors | `PATENTS`, the same |

"None filled in" means the Apache-2.0 text is there whole and its last lines still read
"Copyright [yyyy] [name of copyright owner]". The six min-* libraries have the same `LICENSE`
file, byte for byte.

Go itself, whose standard library and runtime are compiled into both programs, is under
BSD-3-Clause with the same `PATENTS` grant. It is not in `vendor/`; its two files are in
`licenses/LICENSE-TEXTS.txt`.

## Glicol's engine

| What | Where | Licence | From |
| --- | --- | --- | --- |
| Glicol 0.13.4: glicol, glicol_parser, glicol_synth, patched (`glicol/vendor/PATCHES.md`) | `glicol/vendor/` | MIT, Qichao Lan (a `LICENSE` in each of the three folders) | Glicol's repository |
| The wrapper round it | `glicol/` outside `vendor/` | MIT, as its `Cargo.toml` declares; there is no licence file in `glicol/` itself | this repository |
| The engine as built, 0.13.4 patched | `internal/glicolvm/glicol.wasm.gz` | the above, with the crates `glicol/Cargo.lock` names | built here |
| The engine as built, 0.13.5 unchanged | `internal/glicolvm/glicol-0.13.5.wasm.gz` | Glicol 0.13.5 from crates.io (it declares a `LICENSE` file, which is MIT), with the crates `glicol/v0135/Cargo.lock` names | built here |

**The crates.** `glicol/Cargo.lock` names 85. It has not changed since commit `a01e735`, and
the Glicol module's `THIRD-PARTY.md`
(https://github.com/CurtisD4q/susynth-glicol-module/blob/main/THIRD-PARTY.md) lists all 85
with the licence each declares and whether it is in the engine. In short, from that list:

- 45 crates are linked into the engine built for WebAssembly, 16 are used only to build it,
  and 24 are not built at all. `cargo tree`, asked for the target the engine is built for
  (`wasm32-wasip1`), gives 43 linked: it leaves out spin 0.5.2 and no-std-compat 0.4.1, which
  rhai asks for only without Rust's standard library. `licenses/LICENSE-TEXTS.txt` goes by
  `cargo tree`.
- smartstring 1.0.1 is under MPL-2.0 (or later) and is in the engine.
- ar_archive_writer 0.5.5 is Apache-2.0 with the LLVM exception, and is not built for
  WebAssembly. r-efi 7.2.0 and memchr 2.8.4 offer LGPL-2.1-or-later and the Unlicense as one
  choice among several; MIT is among the choices of both.
- Every other crate is under MIT, Apache-2.0, BSD-2-Clause, CC0-1.0 or Unicode-3.0, alone or
  as a choice.
- 12 crates have no licence file in their package, only the declaration (the ten dasp_*
  crates, r-efi and rhai_codegen).

**The second lock file** is not in that list. `glicol/v0135/Cargo.lock` also names 85, and
differs from the first in these: glicol, glicol_parser and glicol_synth are 0.13.5 from
crates.io; freeverb 0.1.0 is not there; allocator-api2 0.2.22 is added (it declares MIT OR
Apache-2.0); hashbrown is 0.14.5 and not 0.13.2 (MIT OR Apache-2.0); autocfg, cc,
find-msvc-tools and indexmap are one version on. smartstring 1.0.1 is in it too. A third,
`glicol/next/Cargo.lock` (91 crates, Glicol 0.14.0-dev), builds nothing the program carries.

## Files the program carries inside itself (`go:embed`)

Eleven lines embed files. None is a sound or a font: the program carries no sample, no
recording and no font.

| What | Where | Whose |
| --- | --- | --- |
| The two engine files | `internal/glicolvm/glicol.wasm.gz`, `glicol-0.13.5.wasm.gz` | Glicol's and the crates', above |
| The man page and three guides | `cmd/susynth/susynth.1`, `agents.txt`, `mixing.txt`, `start.txt` | this repository's |
| Presets and starter sets, in Glicol | `internal/glicol/presets/*.glicol`, `internal/glicol/starters/*.glicol` | this repository's, in a folder whose `LICENSE` is MIT |
| What MIDI controllers send as they leave the factory | `internal/midi/controllers.txt` | written here; each controller's entry says where its numbers were read (makers' manuals, forums, other programs' tables) |
| The words and layout of a plan | `kit/plan/words.txt`, `kit/plan/format.txt` | this repository's |

Not embedded, but written into the source as figures: the table of sung vowels' formants in
`kit/voice/formants.go`. Its comment says they are the figures Sonic Pi's vowel effect
uses (Sonic Pi's synth designs are MIT), which are those of the Csound manual's table (the
manual is under the GNU Free Documentation License). `LICENSES.md` says what was compared.

## Other files from elsewhere, not in the program

- `internal/live/testdata/compat/`: 76 sets used as tests. 51 name MIT or Qichao Lan. Of the
  25 that name neither, two say they are Glicol's and 23 were written here by an AI;
  `LICENSES.md` lists them.
- `internal/synth/testdata/`: three short tones (`tone.mp3`, `tone.ogg`, `tone16.aiff`,
  25 kB together) used by tests. Nothing beside them says where they are from.
- The lists in `internal/packs` and `internal/instruments` name sample packs and instruments
  that susynth can fetch when asked, each with the licence its entry gives (CC0, CC BY 4.0,
  public domain). None of those files is in this repository or in the program.

## Where `LICENSES.md` and this list differed

When this list was first written, `LICENSES.md` differed from it in eight places: the lock
file the 0.13.5 engine is built from, smartstring's MPL-2.0, the 25 test sets in `compat/`
that name no licence, `internal/glicolmodule`, the second licences inside four libraries,
the two BSD texts, Go itself, and the Csound manual's table. Each was checked again at commit
`81ad0ee` (25 December 2026) and `LICENSES.md` now says each. One thing had moved since: the
table of formants is in `kit/voice/formants.go`, not `internal/synth/formants.go`.

The owner then said (25 December 2026) what `internal/glicolmodule`, the 25 sets and the table
of formants are under, and that an archive is to carry the licence files; `LICENSES.md` has
each.

`NOTICE` agrees with what was found: it names wazero, the one library with a `NOTICE` file.

## How it was checked, and what was not

- Each module's `LICENSE` was read and matched to a licence by its text. The six Apache-2.0
  texts that are not the min-* libraries' were not compared word for word with the
  licence's published text.
- Which modules are compiled in was read from `go list -deps` for Linux, macOS and Windows.
- Other holders inside a module were found by searching its files for copyright lines.
- The crates' licences are the ones the Glicol module's list gives, which were read from
  each crate's own `Cargo.toml`. They were not read again, but for the three that differ in
  the second lock file. Which crates are in the 0.13.5 engine is what `cargo tree` gives
  (`licenses/LICENSE-TEXTS.txt`). The licence files of the crates in both engines were read
  from their packages as cargo fetched them, checked against the lock files.
- Outside the repository, only Glicol's, Sonic Pi's and the Csound manual's licences and the
  crates' packages were looked up: no Go library's licence was confirmed on its own site.
