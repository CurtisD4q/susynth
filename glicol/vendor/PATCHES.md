# Glicol, as kept here

`glicol`, `glicol_synth` and `glicol_parser` are Glicol 0.13.4 as crates.io has
them (MIT, Qichao Lan; each folder has its LICENSE), with the changes below. The
engine is built from these folders (`[patch.crates-io]` in `../Cargo.toml`).

0.13.4 is the release glicol.org runs, so code written there plays here as it
does there. Each change either makes something play that 0.13.4 reads and
cannot play, or turns a failure of the whole engine into a refusal in words.
None changes the sound of code that already played, unless it is asked for.
Every change is marked `susynth-glicol` in the source, and `../src/lib.rs` has
a test for each.

To see exactly what differs, compare with the release as cargo keeps it once
it has been fetched (`cargo fetch` in a crate that depends on it):

    diff -r ~/.cargo/registry/src/*/glicol_synth-0.13.4/src vendor/glicol_synth/src

or see this folder's history: its first commit is the release unchanged.

## Not changes to the source

- `glicol_synth/Cargo.toml`: the two `[[bench]]` targets are left out (their
  files are not kept here), and `freeverb` is added (see reverb).
- Only `src`, `Cargo.toml`, `LICENSE` and `README.md` are kept of each crate.

## reverb

`reverb dampening room_size width wet dry` (five numbers, 0 to 1).

The grammar reads it and `glicol_synth/src/node/effect/reverb.rs` is in the
release, but its `mod` line and its arm in `makenode` are commented out and the
`freeverb` crate it was written for is not a dependency, so code with `reverb`
stopped the engine. Here it is built: `freeverb = "=0.1.0"` (MIT, no
dependencies of its own; the API the file was written for). The five numbers
are given when the node is made, in the order the file's own messages have
them, and kept from 0 to 1 (outside that the reverb grows without end). A
one-channel input goes to both sides.

Files: `glicol_synth/Cargo.toml`, `glicol_synth/src/node/effect/{mod,reverb}.rs`,
`glicol/src/util.rs`.

## eval and expr

`expr` was in the grammar with no node behind it (`dynamic/expr.rs` is written
for a crate that is not a dependency, and is still not built). Its successor in
the release is `eval`, which runs the same kind of arithmetic with fasteval, so
`expr` is made as an `eval` here.

A script may read `in` (the input, 0 with none), `phase` (samples since it
started), `sr`, `x`, `y`, `z`, the names it gives with `:=`, and `PI` and `E`
(which `expr` had; `eval`'s own grammar only has lower-case names, where
fasteval's `pi()` and `e()` do the same).

A script that does not read as arithmetic, or uses a name nothing has given a
value, stopped the engine (an `unwrap` on every sample). Here it is refused
before anything is made (`check_node`); changed while it plays for one that
cannot run, the last one carries on; and a value that cannot be worked out, or
is not a number, is silence.

Files: `glicol_synth/src/node/dynamic/eval.rs`, `glicol/src/util.rs`.

## psynth

`psynth` (also `p_synth`, `pattern_synth`) plays in 0.13.4: its pattern is
pairs of where in the bar and the MIDI note, `` psynth `0.0 60, 0.5 67` ``. Two
changes: a pattern that cannot be read is refused in words (it stopped the
engine), and its bar is four beats at the tempo, as a `seq`'s is (it was two
seconds at any tempo, which is the same at 120).

Files: `glicol_synth/src/node/synth/pattern_synth.rs`, `glicol/src/util.rs`.

## meta

A script that does not read as Rhai was taken and never ran, and one that
failed as it ran (a name with no value, a place past the end of `output`)
stopped the engine. Here a script is run once on a block of silence before it
is taken, and refused with Rhai's own words if that fails; one that fails only
later is silence for that block. A script may do 500,000 operations a block
(the tour's do a few thousand), so a loop without end is refused and cannot
hold the sound.

Files: `glicol_synth/src/node/dynamic/meta.rs`, `glicol/src/util.rs`.

## Patterns with no bars

`lpf`, `sig` and `psampler` take a pattern, `"300@0 2000@0.5"(1)`: values at
places in the bar, and how many bars it lasts. Without the `(1)` the grammar
reads it as an "event", which nothing plays (on Glicol's main branch too), and
with `(0)` it divided by nothing; both stopped the engine and are refused here.

Files: `glicol/src/util.rs`.

## sendpass: refused, not failed

The grammar reads `sendpass ~a ~b`, the parser had no arm for it and
`makenode`'s is commented out, in every release and on Glicol's main branch, so
there is nothing to say what it should do. It stopped the engine; here the
parser passes it on and it is refused in words. If Glicol ever makes it, it can
be made here as Glicol does.

Files: `glicol_parser/src/lib.rs`, `glicol/src/util.rs`.

## Refusals: EngineError::BadNode

`glicol/src/error.rs` has one more error, `BadNode(chain, node, why)`, for the
refusals above. `Engine::parse` checks every node of new code with
`util::check_node` before it makes any, chains in the order of their names, so
the same code is always refused for the same node.

Files: `glicol/src/{error,lib,util}.rs`.

## hpf and rlpf: Glicol's fix, behind a switch

In every release up to 0.13.5, `hpf` (`rhpf`) and `lpf` (`rlpf`) work out each
sample from `self.x0`, which is never set, so the newest input sample is left
out. `hpf` then lets the bass through, and louder than it went in; `lpf` is a
sample late and about a quarter quieter in its passband. Glicol fixed both in
December 2026 (issue 195, commit 816e901).

Code written before then was heard with the fault, so it is kept unless the fix
is asked for: `glicol_synth::filter::set_fixed_filters(true)` (the host's
`gl_fixed_filters`), which changes the one term to the newest sample, as the
fix does. Off, the arithmetic is the release's.

Files: `glicol_synth/src/node/filter/{mod,rhpf,rlpf}.rs`.
