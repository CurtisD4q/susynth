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
| Glicol's samples | `internal/synth/glicol_samples/` | none stated: they come from the Dirt-Samples, whose repository gives no licence for the sounds (that folder's `README.md`) | the Glicol module |
| The built-in effects, ported from Sonic Pi's, with filters that follow SuperCollider's | `internal/synth/dsp.go`, `internal/synth/fx*.go` | GPL-3.0, as SuperCollider is | the Sonic Pi module |
| Glicol's own examples, used as tests | `internal/live/testdata/compat/` (each file says) | MIT, Qichao Lan | the Glicol module |

`internal/synth/routing.go` is not among the effects: what records the sound that passes, or stands where a copy of it would be sent elsewhere, changes no sound, is the program's own, and stays.

## What that means while they are here

A copy of susynth built from this repository has the effects compiled into it. They are
under GPL-3.0, so such a build, passed on to someone else, is passed on under GPL-3.0's
terms as a whole. That ends when the effects have moved to their module.

## Other people's libraries

The Go libraries under `vendor/` keep their own licences and notices there: Apache-2.0
(wazero, oto, purego, go-mp3, pprof and the min-* libraries), MIT (goja, regexp2,
oggvorbis, pulse) and BSD (sourcemap, golang.org/x).

## Earlier versions

Versions up to 1.5.2 were released under the MIT licence, and stay under it.
