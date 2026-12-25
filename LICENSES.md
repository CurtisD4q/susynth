# Licences

susynth is under the **Apache License 2.0** (`LICENSE`), copyright Curtis D4Q.

Some parts of this repository are not, and are listed here. Each is waiting to move out,
into the module of the language it comes from, so that this repository is Apache 2.0 and
nothing else. Until they have moved they are here, under the licence named.

This is a list of what is where, not legal advice.

| Part | Where | Licence | Moves to |
| --- | --- | --- | --- |
| Glicol's engine, by Qichao Lan | `glicol/vendor/` | MIT (each folder's `LICENSE`) | the Glicol module |
| Our wrapper round that engine | `glicol/` outside `vendor/` | MIT (`glicol/Cargo.toml` says; `glicol/` itself has no licence file) | the Glicol module |
| The engine as built from that, Glicol 0.13.4 patched | `internal/glicolvm/glicol.wasm.gz` | MIT, with the licences of the Rust crates built into it (`glicol/Cargo.lock` names them; see below) | the Glicol module |
| The engine as built from Glicol 0.13.5 as crates.io has it, not from `glicol/vendor/` | `internal/glicolvm/glicol-0.13.5.wasm.gz` | MIT (that release declares it), with the licences of the Rust crates built into it (`glicol/v0135/Cargo.lock` names them; see below) | the Glicol module |
| Our Glicol code: its reader, its runner, its presets, what runs glicol.org's JavaScript | `internal/glicol/`, `internal/glicolrun/`, `internal/builtinglicol/`, `internal/glicoljs/`, `internal/glicolvm/` | MIT (each folder's `LICENSE`) | the Glicol module |
| Sets used as tests, 51 of 76 | `internal/live/testdata/compat/` | MIT, Qichao Lan (each of the 51 names one or both) | the Glicol module |
| Sets used as tests, the other 25 | `internal/live/testdata/compat/` | none named (see below) | the Glicol module |

**The crates in the engine.** Each lock file names 85 crates. The Glicol module's
`THIRD-PARTY.md` (https://github.com/CurtisD4q/susynth-glicol-module/blob/main/THIRD-PARTY.md)
lists the first lock file's 85 with the licence each declares. By that list, one crate in
the engine declares a licence that is not MIT, Apache-2.0, BSD, ISC, Zlib, Unicode or CC0 and
offers none of those as a choice: **smartstring 1.0.1, which declares MPL-2.0 (or later)**.
Both lock files name it. The second lock file's crates are not in that list;
`THIRD-PARTY.md` here says how the two lock files differ. No crate's own files are in this repository, so its licence was not read from
the crate itself here.

**A folder not in the table.** `internal/glicolmodule/` writes Glicol as a module (a folder
`susynth modules add` takes). It has no `LICENSE` file of its own and names no licence in its
files. Which licence it is under has not been said.

**The 25 test sets that name no licence and no author.** Nothing in these files, or beside
them, says who wrote them or under what licence. Some say in a comment what they hold; that
comment is given here as it stands, and is not a statement of where the file came from.

| File, under `internal/live/testdata/compat/` | Its first comment line, if it has one |
| --- | --- |
| `ok/drums_builtin.glicol` |  |
| `ok/effects.glicol` |  |
| `ok/expr_eval.glicol` | `expr and eval: arithmetic on each sample. in is the input, phase counts` |
| `ok/fixed_filters.glicol` | `glicol: fixed` |
| `ok/fixed_synths.glicol` | `glicol: fixed` |
| `ok/glicol_0135.glicol` | `A set that asks for Glicol 0.13.5: that release's own engine plays it.` |
| `ok/glicol_api_sp.glicol` | `Glicol 0.13.5's own example for sp (js/src/glicol-api.json), as written` |
| `ok/glicol_org_samples.glicol` | `Glicol's own samples, as glicol.org names them, and the one alias (\808hh)` |
| `ok/glicol_welcome.glicol` | `glicol.org's welcome song, as pldb.io keeps it: JavaScript between double and single hashes, a meta script, optional ;` |
| `ok/oscillators.glicol` |  |
| `ok/pan_numbers.glicol` | `pan with a number, as glicol.org's code writes it` |
| `ok/psynth.glicol` | `psynth: notes at places in the bar, each as where (0 up to 1) and the MIDI note` |
| `ok/references.glicol` | `~ chains feed others: modulation, chosen notes, a mix` |
| `ok/reverb.glicol` | `reverb: dampening, room size, width, wet, dry. Glicol 0.13.4 reads it and` |
| `ok/spec_style.glicol` | `A song in the shape the spec asks for: ~ helpers summed into one out: bus,` |
| `refused/bad_expr.glicol` | `refused: expr: "x * q" cannot be worked out` |
| `refused/bad_meta.glicol` | `refused: meta: its script cannot run` |
| `refused/bad_psynth.glicol` | `refused: psynth: "x" is not a note` |
| `refused/glicol_0135_reverb.glicol` | `Glicol 0.13.5 as released stops on reverb (0.13.4 here has it built).` |
| `refused/no_such_chain.glicol` | `refused: there is no chain called ~missing` |
| `refused/no_such_node.glicol` | `refused: There is no node called apf` |
| `refused/no_such_sample.glicol` | `refused: there is no sample called \nosuchsample` |
| `refused/pattern_no_bars.glicol` | `refused: lpf: a pattern says how many bars it lasts, after it: "300@0 2000@0.5"(1)` |
| `refused/sendpass.glicol` | `refused: sendpass: no release of Glicol has made it` |
| `refused/several_missing.glicol` | `refused: there is no sample called \casio` |
## What has left

The effects (reverb, echo, distortion, the filters and the rest), which were ported from
Sonic Pi's and whose filters follow SuperCollider's, were here under GPL-3.0. They are now
in the Sonic Pi module, in a repository of its own
(https://github.com/CurtisD4q/susynth-sonicpi-module), and run in that module's own
program beside susynth. None of their code is in this repository, or in a copy of susynth
built from it. susynth's tests fetch that module's source to run with (`internal/fxtest`);
it is not kept here.

Glicol's samples, the ones glicol.org loads, were here with no licence stated for the
sounds (they come from the Dirt-Samples, whose repository gives none). They are now in the
Glicol module (https://github.com/CurtisD4q/susynth-glicol-module), as one archive that
susynth reads when a set asks for a sample. None of them is in this repository, or in a
copy of susynth built from it; susynth's tests fetch that module to run with
(`internal/modtest`).

Two things of the effects' stay, as the program's own. `internal/synth/routing.go` records the
sound that passes, or stands where a copy of it would be sent elsewhere, and changes no
sound. `kit/voice/formants.go` is the table of sung vowels' formants the built-in
singer is made with: its comment says they are the figures Sonic Pi's vowel effect uses
(Sonic Pi is under the MIT licence), which are those of the Csound manual's table. No licence
is named for the Csound manual's table, in that file or anywhere in this repository.

## Other people's libraries

The 18 Go libraries under `vendor/` keep their own licences and notices there. By the text of
each one's `LICENSE` file:

- Apache-2.0: wazero, oto, purego, go-mp3, pprof and the six min-* libraries. wazero alone
  has a `NOTICE` file, and this repository's `NOTICE` carries it.
- MIT: goja, regexp2, oggvorbis, pulse.
- BSD-2-Clause: sourcemap.
- BSD-3-Clause, each with a `PATENTS` file (Google's patent grant for Go): golang.org/x/sys
  and golang.org/x/text.

Four of them hold files under a second licence or from a second author, beside their own:

- goja: `ftoa/LICENSE_LUCENE` (a permission notice of Lucent Technologies, 1998-1999) and
  `ftoa/internal/fast/LICENSE_V8` (BSD-3-Clause, the V8 project authors).
- oto: `internal/oboe/LICENSE-oboe` (Apache-2.0; the files there name The Android Open
  Source Project). Those files are for Android and are not compiled on Linux.
- regexp2: `ATTRIB` says parts are ported from dotnet/corefx (MIT, .NET Foundation), with
  tests from Go (BSD) and Mono (MIT), and gives those texts.
- purego: 26 files name The Go Authors and "a BSD-style license that can be found in the
  LICENSE file". The `LICENSE` file in purego's folder is Apache-2.0; Go's BSD text is not
  in it.

**Go itself.** Go's standard library and runtime are compiled into `susynth` and
`susynth-plughost`. Go is under BSD-3-Clause, with a `PATENTS` file. It is not in `vendor/`,
and neither file is in this repository.

`THIRD-PARTY.md` lists every library with its version and copyright holder, the crates, and
the files the program carries inside itself.

## What a release archive carries

Seen by running `scripts/dist.sh` for linux/amd64 at commit `81ad0ee`. An archive holds
`susynth`, `susynth-plughost`, `README.md`, `LICENSE`, and a folder `THIRD_PARTY/` with the
`LICENSE` of each of the 18 libraries and wazero's `NOTICE`.

It does not hold the files below. For an archive to hold them, the release script
(`scripts/dist.sh`, or the `FILES` it is given by the `Makefile`) would have to add each;
neither has been changed.

| Not in the archive | Where it is |
| --- | --- |
| susynth's `NOTICE` | `NOTICE` |
| This file, and the list of third-party code | `LICENSES.md`, `THIRD-PARTY.md` |
| Glicol's licence (the engine is inside `susynth`) | `glicol/vendor/glicol/LICENSE`, `glicol/vendor/glicol_parser/LICENSE`, `glicol/vendor/glicol_synth/LICENSE`; and for our Glicol code `internal/glicol/LICENSE`, `internal/glicolrun/LICENSE`, `internal/glicoljs/LICENSE`, `internal/glicolvm/LICENSE` |
| The licences of the crates built into the engine, smartstring's MPL-2.0 text among them | not in this repository: the crates' packages are fetched when the engine is built, and no copy of their licence files is kept |
| Go's `LICENSE` and `PATENTS` | not in this repository: they are in the Go toolchain's own folder |
| The second-licence files inside libraries | `vendor/github.com/dop251/goja/ftoa/LICENSE_LUCENE`, `vendor/github.com/dop251/goja/ftoa/internal/fast/LICENSE_V8`, `vendor/github.com/dlclark/regexp2/v2/ATTRIB`, `vendor/golang.org/x/sys/PATENTS`, `vendor/golang.org/x/text/PATENTS` (the script copies `LICENSE*`, `LICENCE*`, `COPYING*` and `NOTICE*` from a library's top folder only) |

## Earlier versions

Versions up to 1.5.2 were released under the MIT licence, and stay under it.
