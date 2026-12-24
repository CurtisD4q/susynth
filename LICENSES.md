# Licences

susynth is under the **Apache License 2.0** (`LICENSE`), copyright Curtis D4Q.

Some parts of this repository are not, and are listed here. Each is waiting to move out,
into the module of the language it comes from, so that this repository is Apache 2.0 and
nothing else. Until they have moved they are here, under the licence named.

This is a list of what is where, not legal advice.

| Part | Where | Licence | Moves to |
| --- | --- | --- | --- |
| Glicol's engine, by Qichao Lan | `glicol/vendor/` | MIT (each folder's `LICENSE`) | the Glicol module |
| Our wrapper round that engine | `glicol/` outside `vendor/` | MIT (`glicol/Cargo.toml` says) | the Glicol module |
| The engine as built | `internal/glicolvm/*.wasm.gz` | MIT, with the licences of the Rust crates built into it (`glicol/Cargo.lock` names them) | the Glicol module |
| Our Glicol code: its reader, its runner, its presets, what runs glicol.org's JavaScript | `internal/glicol/`, `internal/glicolrun/`, `internal/glicoljs/`, `internal/glicolvm/` | MIT (each folder's `LICENSE`) | the Glicol module |
| Glicol's own examples, used as tests | `internal/live/testdata/compat/` (each file says) | MIT, Qichao Lan | the Glicol module |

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
sound. `internal/synth/formants.go` is the table of sung vowels' formants the built-in
singer is made with: the figures Sonic Pi's vowel effect uses (Sonic Pi is under the MIT
licence), which are those of the Csound manual's table.

## Other people's libraries

The Go libraries under `vendor/` keep their own licences and notices there: Apache-2.0
(wazero, oto, purego, go-mp3, pprof and the min-* libraries), MIT (goja, regexp2,
oggvorbis, pulse) and BSD (sourcemap, golang.org/x).

## Earlier versions

Versions up to 1.5.2 were released under the MIT licence, and stay under it.
