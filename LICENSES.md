# Licences

susynth is under the **Apache License 2.0** (`LICENSE`), copyright Curtis D4Q.

Some parts of this repository are not, and are listed here. Each but the table of formants
is waiting to move out, into the module of the language it comes from, so that this
repository is Apache 2.0 and nothing else. Until they have moved they are here, under the licence named.

This is a list of what is where, not legal advice.

| Part | Where | Licence | Moves to |
| --- | --- | --- | --- |
| Glicol's engine, by Qichao Lan | `glicol/vendor/` | MIT (each folder's `LICENSE`) | the Glicol module |
| Our wrapper round that engine | `glicol/` outside `vendor/` | MIT (`glicol/Cargo.toml` says; `glicol/` itself has no licence file) | the Glicol module |
| The engine as built from that, Glicol 0.13.4 patched | `internal/glicolvm/glicol.wasm.gz` | MIT, with the licences of the Rust crates built into it (`glicol/Cargo.lock` names them; see below) | the Glicol module |
| The engine as built from Glicol 0.13.5 as crates.io has it, not from `glicol/vendor/` | `internal/glicolvm/glicol-0.13.5.wasm.gz` | MIT (that release declares it), with the licences of the Rust crates built into it (`glicol/v0135/Cargo.lock` names them; see below) | the Glicol module |
| Our Glicol code: its reader, its runner, its presets, what runs glicol.org's JavaScript | `internal/glicol/`, `internal/glicolrun/`, `internal/builtinglicol/`, `internal/glicoljs/`, `internal/glicolvm/` | MIT (each folder's `LICENSE`) | the Glicol module |
| Sets used as tests, 51 of 76 | `internal/live/testdata/compat/` | MIT, Qichao Lan (each of the 51 names one or both) | the Glicol module |
| Sets used as tests, 2 more | `internal/live/testdata/compat/ok/glicol_api_sp.glicol`, `glicol_welcome.glicol` | MIT, as Glicol is: they say they are Glicol's (see below) | the Glicol module |
| The table of sung vowels' formants | `kit/voice/formants.go` | MIT, as Sonic Pi's synth designs are, which it is copied from; the Csound manual, which has the same figures, is under the GNU FDL (see below) | nowhere: it is the built-in singer's |

**The crates in the engine.** Each lock file names 85 crates. The Glicol module's
`THIRD-PARTY.md` (https://github.com/CurtisD4q/susynth-glicol-module/blob/main/THIRD-PARTY.md)
lists the first lock file's 85 with the licence each declares. By that list, one crate in
the engine declares a licence that is not MIT, Apache-2.0, BSD, ISC, Zlib, Unicode or CC0 and
offers none of those as a choice: **smartstring 1.0.1, which declares MPL-2.0 (or later)**.
Both lock files name it. The second lock file's crates are not in that list;
`THIRD-PARTY.md` here says how the two lock files differ. The licence files of the crates linked into the two engines are in
`licenses/LICENSE-TEXTS.txt`, taken from the crates themselves. smartstring's is the text of
MPL-2.0.

**`internal/glicolmodule/`.** It writes Glicol as a module (a folder `susynth modules add`
takes). It is under **Apache-2.0**, as the rest of susynth is. The owner's rule (25 December
2026): what is copied from Glicol is under Glicol's licence, and what is not is under
Apache-2.0. Its Go files were read whole and hold none of Glicol's source: they write a
manifest with checksums, and beside it the engine files the program carries and the files
they are given. The module they write says MIT of itself; what it holds is Glicol's engine
and our Glicol code. The folder has no `LICENSE` file of its own.

**The 25 test sets that name no licence.** Git gives "Claude", an AI, as the author of the
commits that added all 25 (12 to 22 December 2026). The owner's answer (25 December 2026) is
that they were made by AI and are under **Apache-2.0**. That is so of 23. Two say in their
own first line that the music in them is Glicol's, so the rule above makes them **MIT**, as
Glicol is:

| File, under `internal/live/testdata/compat/` | Its first line |
| --- | --- |
| `ok/glicol_api_sp.glicol` | `Glicol 0.13.5's own example for sp (js/src/glicol-api.json), as written` |
| `ok/glicol_welcome.glicol` | `glicol.org's welcome song, as pldb.io keeps it: JavaScript between double and single hashes, a meta script, optional ;` |

The first is word for word in Glicol's repository (`js/src/glicol-api.json`), which is MIT.
The second was not found there. It is on https://pldb.io/concepts/glicol.html, which gives
its source as the web and names no licence; that it is glicol.org's is what the file says.

The 23, under Apache-2.0:

- `ok/drums_builtin.glicol`
- `ok/effects.glicol`
- `ok/expr_eval.glicol`
- `ok/fixed_filters.glicol`
- `ok/fixed_synths.glicol`
- `ok/glicol_0135.glicol`
- `ok/glicol_org_samples.glicol`
- `ok/oscillators.glicol`
- `ok/pan_numbers.glicol`
- `ok/psynth.glicol`
- `ok/references.glicol`
- `ok/reverb.glicol`
- `ok/spec_style.glicol`
- `refused/bad_expr.glicol`
- `refused/bad_meta.glicol`
- `refused/bad_psynth.glicol`
- `refused/glicol_0135_reverb.glicol`
- `refused/no_such_chain.glicol`
- `refused/no_such_node.glicol`
- `refused/no_such_sample.glicol`
- `refused/pattern_no_bars.glicol`
- `refused/sendpass.glicol`
- `refused/several_missing.glicol`

The 25 were compared, line by line, with Glicol's repository at commit `36873c2`. Of the 23,
one line in one file is also there: `output.pad(128, 0.0);` in `refused/bad_meta.glicol` is
in Glicol's `README.md`. Lines under 14 characters were left out, and glicol.org's own pages
were not compared.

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
singer is made with.

**Where the table of formants comes from.** The rule for it is the owner's one above: what is
copied is under the licence of what it is copied from. What was found, on 25 December 2026:

- Its 125 frequencies and 125 widths are those of Sonic Pi's vowel effect, in the same order
  and with the widths written the same way, as one over the width
  (`etc/synthdefs/designs/overtone/sonic-pi/src/sonic_pi/fx.clj` at commit `68a38d0`). Sonic
  Pi's `LICENSE.md` puts its synth designs under **MIT**, but for eight files this is not one
  of. So the table is listed here as MIT.
- The file's comment says that Sonic Pi's figures are in turn those of the Csound manual's
  table of formant values. The Canonical Csound Reference Manual is under the **GNU Free
  Documentation License**; the version its page names is 1.2 or any later one
  (https://csound.com/docs/manual/PrefaceCopy.html). That page also gives the notices of
  older manuals, back to MIT's of 1986. Which manual Sonic Pi took the figures from is not
  known. They were not compared with the manual's own table, only with what other programs
  give as it: the bass and tenor "a" are the same.
- What follows from the manual's licence for a table of measured figures is not said here.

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

`susynth`, `susynth-plughost`, `README.md`, `LICENSE`, and:

| In the archive | What it is |
| --- | --- |
| `NOTICE`, `LICENSES.md`, `THIRD-PARTY.md` | susynth's notice, this file, and the list of third-party code |
| `LICENSE-TEXTS.txt` | the licence files of Glicol, of our own Glicol code, of the Rust crates linked into the two engines (MPL-2.0's text for smartstring among them), and Go's `LICENSE` and `PATENTS` |
| `THIRD_PARTY/` | the `LICENSE` of each of the 18 Go libraries, and wazero's `NOTICE` |

`scripts/dist.sh` puts in the last, `README.md` and `LICENSE`. The others are named in two
places, which have to say the same: `FILES` in the `Makefile`, and `files` in
`.github/workflows/release.yml`. `licenses/LICENSE-TEXTS.txt` is written by
`scripts/license-texts.sh`, which has to be run again when either engine's lock file changes.

Not in the archive:

| Not in the archive | Where it is |
| --- | --- |
| The second-licence files inside libraries | `vendor/github.com/dop251/goja/ftoa/LICENSE_LUCENE`, `vendor/github.com/dop251/goja/ftoa/internal/fast/LICENSE_V8`, `vendor/github.com/dlclark/regexp2/v2/ATTRIB`, `vendor/golang.org/x/sys/PATENTS`, `vendor/golang.org/x/text/PATENTS` (the script copies `LICENSE*`, `LICENCE*`, `COPYING*` and `NOTICE*` from a library's top folder only). The two `PATENTS` are the same text as Go's, which is in `LICENSE-TEXTS.txt` |
| A licence file for the ten dasp crates in the engine | their packages have none; `LICENSE-TEXTS.txt` gives what each declares (MIT or Apache-2.0) and its author |
| Sonic Pi's MIT notice, for the table of formants | Sonic Pi's `LICENSE.md` |
| The licences of Rust's own standard library, which is in the engine too | Rust's repository; not looked at here |

## Earlier versions

Versions up to 1.5.2 were released under the MIT licence, and stay under it.
