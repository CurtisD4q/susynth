# Licences

susynth is under the **Apache License 2.0** (`LICENSE`), copyright Curtis D4Q.

Some parts of this repository are not, and are listed here, with the licence each is under.
What came from Glicol and from Sonic Pi has left, into the modules, but for one table (see
"What has left").

This is a list of what is where, not legal advice. `LICENSING.md` in the repository is the short
page for a person who is no lawyer, on susynth and its modules.

| Part | Where | Licence |
| --- | --- | --- |
| What runs an engine file of Glicol's (our own code) | `internal/glicolrun/`, `internal/glicolvm/` | MIT (each folder's `LICENSE`) |
| Sets used as tests, 51 of 76 | `internal/live/testdata/compat/` | MIT, Qichao Lan (each of the 51 names one or both) |
| Sets used as tests, 2 more | `internal/live/testdata/compat/ok/glicol_api_sp.glicol`, `glicol_welcome.glicol` | MIT, as Glicol is: they say they are Glicol's (see below) |
| The table of sung vowels' formants | `kit/voice/formants.go` | Eclipse Public License 2.0 or, as its Secondary License, GPL 2.0 or later with the Classpath Exception; copyright Sam Aaron. It is copied from Sonic Pi, whose terms these are (`kit/voice/LICENSE-formants`; see below) |

**The 25 test sets that name no licence.** Git gives "Claude", an AI, as the author of the
commits that added all 25 (12 to 22 December 2026). The owner's answer (25 December 2026) is
that they were made by AI and are under **Apache-2.0**. That is so of 23. Two say in their
own first line that the music in them is Glicol's. The owner's rule is that what is copied
from Glicol is under Glicol's licence, so those two are **MIT**, as Glicol is:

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
- `missing/no_such_sample.glicol`
- `missing/several_missing.glicol`
- `refused/bad_expr.glicol`
- `refused/bad_meta.glicol`
- `refused/bad_psynth.glicol`
- `refused/glicol_0135_reverb.glicol`
- `refused/no_such_chain.glicol`
- `refused/no_such_node.glicol`
- `refused/pattern_no_bars.glicol`
- `refused/sendpass.glicol`

The 25 were compared, line by line, with Glicol's repository at commit `36873c2`. Of the 23,
one line in one file is also there: `output.pad(128, 0.0);` in `refused/bad_meta.glicol` is
in Glicol's `README.md`. Lines under 14 characters were left out, and glicol.org's own pages
were not compared.

## What has left

Glicol was here under MIT: its engine, by Qichao Lan, with our wrapper round it, the two
engine files built from them with the Rust crates in those, and our code that reads Glicol
and runs its JavaScript. They are now in the Glicol module
(https://github.com/CurtisD4q/susynth-glicol-module), which a person adds to susynth. None of
it is in this repository, or in a copy of susynth built from it. That module's
`THIRD-PARTY.md` and `LICENSE-TEXTS.txt` have the crates and the libraries in its files, one
of them, smartstring, under MPL-2.0.

The effects (reverb, echo, distortion, the filters and the rest), which were ported from
Sonic Pi's and whose filters follow SuperCollider's, were here under GPL-3.0. They are now
in the Sonic Pi module, in a repository of its own
(https://github.com/CurtisD4q/susynth-sonicpi-module), and run in that module's own
program beside susynth. None of their code is in this repository, or in a copy of susynth
built from it, but for one filter and one function of our own (below). susynth's tests fetch that module's source to run with (`internal/fxtest`);
it is not kept here.

Glicol's samples, the ones glicol.org loads, were here with no licence stated for the
sounds (they come from the Dirt-Samples, whose repository gives none). They went to the
Glicol module, and have left that too: its version 0.5.0 had 53 others in their place, by the
same names and under CC0 (its `SAMPLES.md` lists them), and from 0.6.0 it has no samples. None of
them is in this repository, or in a copy of susynth built from it. The samples susynth's tests play are
made by sums as the tests run (`internal/testsamples`).

Three things of the effects' stay, as the program's own. `internal/synth/routing.go` records the
sound that passes, or stands where a copy of it would be sent elsewhere, and changes no
sound. `kit/voice/formants.go` is the table of sung vowels' formants the built-in
singer is made with. `internal/synth/biquad.go` is a filter written for susynth, in this
repository, on 22 December 2026. The same code is in `effects/fxfilter.go` in the Sonic Pi
module, which is our own too: it is under Apache-2.0 here, and GPL-3.0 there. The same is so of
`besselI0`, 12 lines of arithmetic: it is in `internal/synth/resample.go` here, since this
repository's first commit (10 December 2026), and in `effects/effects.go` there.

**Where the table of formants comes from.** The owner's answer (25 December 2026) is to keep the
table, with the licence of what it is copied from. That is this one file: the rest of the
folder, and of susynth, is under Apache-2.0. A module that is built with `kit/voice` holds the
table too, and has to carry the same licence for it. This is what was found, on the same day:

- Its 125 frequencies and 125 widths are those of Sonic Pi's vowel effect, in the same order
  and with the widths written the same way, as one over the width
  (`etc/synthdefs/designs/overtone/sonic-pi/src/sonic_pi/fx.clj` at commit `68a38d0`). Sonic
  Pi's `LICENSE.md` puts the Overtone designs, which that file is one of, under the **Eclipse
  Public License 2.0** or, as its Secondary License, the **GPL 2.0 or later with the Classpath
  Exception**. The `README.md` in that folder says the same. The file has a notice of its own at
  its head: "Permission is granted for use, copying, modification, and distribution of modified
  versions of this work as long as this notice is included."
- Sonic Pi's page has not always said so. On 21 July 2026 (`776ee4c1`) it put all the synth
  designs under MIT but for four files, not this one, and did not mention the Overtone ones; the
  line on them came on 4 August 2026 (`bbac35d4`). The `README.md` in their folder named the
  Eclipse licence before that, by January 2024 at the latest (`78e91fe6`).
- The table was copied on 28 November 2026, in the older repository `susynth-sonicpi` (commit
  `641b9d8`), and came from there to this one on 10 December 2026. From which version of Sonic Pi is
  not recorded. On 28 November Sonic Pi's page put the Overtone designs under the Eclipse Public
  License 2.0, and did not name a Secondary License yet.
- The file's comment says that Sonic Pi's figures are in turn those of the Csound manual's
  table of formant values. The Canonical Csound Reference Manual is under the **GNU Free
  Documentation License**; the version its page names is 1.2 or any later one
  (https://csound.com/docs/manual/PrefaceCopy.html). That page also gives the notices of
  older manuals, back to MIT's of 1986. Which manual Sonic Pi took the figures from is not
  known. Compared with the table in the manual's source (`docs/misc/formants.md` at commit
  `aef2820`), all 125 frequencies are the same, and 119 of the 125 widths. The six that differ
  are of two rows, the widths of the soprano "o" and the tenor "o", which are each other's.
- What is not known: whether Sonic Pi could give the table that licence, having taken the figures
  from elsewhere, and what follows from the manual's licence for a table of measured figures.

## Other people's libraries

The 13 Go libraries under `vendor/` keep their own licences and notices there. By the text of
each one's `LICENSE` file:

- Apache-2.0: wazero, oto, purego, go-mp3 and the six min-* libraries. wazero alone
  has a `NOTICE` file, and this repository's `NOTICE` carries it.
- MIT: oggvorbis, pulse.
- BSD-3-Clause, with a `PATENTS` file (Google's patent grant for Go): golang.org/x/sys.

Two of them hold files under a second licence or from a second author, beside their own:

- oto: `internal/oboe/LICENSE-oboe` (Apache-2.0; the files there name The Android Open
  Source Project). Those files are for Android and are not compiled on Linux.
- purego: 26 files name The Go Authors and "a BSD-style license that can be found in the
  LICENSE file". The `LICENSE` file in purego's folder is Apache-2.0; Go's BSD text is not
  in it.

**Go itself.** Go's standard library and runtime are compiled into `susynth` and
`susynth-plughost`. Go is under BSD-3-Clause, with a `PATENTS` file. It is not in `vendor/`,
and neither file is in this repository.

`THIRD-PARTY.md` lists every library with its version and copyright holder, and
the files the program carries inside itself.

## What a release archive carries

`susynth`, `susynth-plughost`, `README.md`, `LICENSE`, and:

| In the archive | What it is |
| --- | --- |
| `NOTICE`, `LICENSES.md`, `THIRD-PARTY.md` | susynth's notice, this file, and the list of third-party code |
| `LICENSE-TEXTS.txt` | the licence of our two folders under MIT, that of the table of formants with Sonic Pi's notices, and Go's `LICENSE` and `PATENTS` |
| `THIRD_PARTY/` | the `LICENSE` of each of the 13 Go libraries, and wazero's `NOTICE` |

`scripts/dist.sh` puts in the last, `README.md` and `LICENSE`. The others are named in two
places, which have to say the same: `FILES` in the `Makefile`, and `files` in
`.github/workflows/release.yml`. `licenses/LICENSE-TEXTS.txt` is written by
`scripts/license-texts.sh`, which has to be run again when Go's own licence files change.

Not in the archive:

| Not in the archive | Where it is |
| --- | --- |
| `vendor/golang.org/x/sys/PATENTS` | there; it is the same text as Go's, which is in `LICENSE-TEXTS.txt` (the script copies `LICENSE*`, `LICENCE*`, `COPYING*` and `NOTICE*` from a library's top folder only) |

## Earlier versions

**Up to 1.5.2, susynth was one program with everything inside it**, released under the MIT licence.
What is our own in those versions stays under MIT. They also held what came from others, which was
not ours to put under MIT, and is under its own licence there as it is here.

**From 2.0.0, susynth is modular.** The program has no language, no effects and no samples in it.
Each is in a module, which is a folder that a person adds and can take away, from a repository of
its own and under a licence of its own:

| Part | Up to 1.5.2 | From 2.0.0 | Its licence |
| --- | --- | --- | --- |
| The program, our own code | the whole of it, under MIT | susynth | Apache-2.0 |
| Glicol: the language and its engine | inside the program | the Glicol module | MIT, as Glicol is |
| Glicol's samples | inside the program | in no part of it: the Glicol module had them up to its version 0.4.2, and in 0.5.0 others by the same names | not stated by those who made them; those of 0.5.0 are under CC0 |
| The effects, nearly all ported from Sonic Pi's | inside the program | the Sonic Pi module, which runs beside susynth as a program of its own | GPL-3.0 as a whole; that module's `THIRD-PARTY.md` has what each came from, and under which licence |
| The table of sung vowels' formants, copied from Sonic Pi | inside the program | still in susynth, and in the Glicol module's reader | EPL 2.0, or GPL 2.0 or later with the Classpath Exception |

Taking a module away takes its code and its licence with it: what is left is susynth, under
Apache-2.0, with the parts listed at the top of this page.
