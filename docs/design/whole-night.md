# Does it last a whole night?

susynth was played for a little over four hours, twice over: once with the Glicol compiled
in and once with the Glicol module. This says what was seen, and how to do it again.

It was built from `1907fda` (25 December 2026) and kept to it. That is before step 13 took
anything out, so it is the "before" to compare with. Both modules were added: glicol 0.4.0, and
sonicpi 0.1.0 built from `a3fc879`.

The machine: Linux, two cores of a 2.3 GHz Xeon, 7 GB of memory, **no sound card**
(`-sink none`). "A core" is one of those. In the long plays the two susynths ran at the same
time, on the same two cores.

## The short of it

- **Nothing grows without end.** Not the memory of susynth or of the effects helper, nor open
  files, nor threads.
- **No sound was lost** in two hours of steady play, nor in an hour with 908 changes, in either.
- **No race was found** in an hour of changes with Go's race detector, in either.
- **The limit here** is about 320 simple parts, or 30 effects.
- **One fault in how it played**: with the module, a set of 33 parts or more lost most of its
  sound. Main had mended it before this was written (`d87d50e`).
- **Two faults in what it says** when there is too much to play. Both are still there.

## Two hours of steady play

`night.glicol`: eight parts, seven effects (two of them on buses), sections that repeat. 125
minutes in the editor, looked at each minute. The first two minutes are left out of "least"
and "most".

| | Compiled in: at 2 min | at 125 min | least to most | Module: at 2 min | at 125 min | least to most |
|---|---|---|---|---|---|---|
| Memory, MB | 106 | 107 | 106 to 108 | 179 | 191 | 179 to 193 |
| Go's live memory, MB | 24 | 23 | 23 to 24 | 46 | 49 | 45 to 50 |
| Helper's memory, MB | 11.2 | 11.4 | 11.2 to 11.4 | 11.3 | 11.4 | 11.3 to 11.4 |
| Threads, susynth and helper | 11 + 14 | 12 + 14 | | 11 + 14 | 12 + 14 | |
| Open files, susynth and helper | 12 + 7 | 12 + 7 | no change | 12 + 7 | 12 + 7 | no change |
| Processor, susynth, % of a core | 14 | 16 | 13 to 17 | 16 | 18 | 15 to 18 |
| Processor, helper, % of a core | 12 | 14 | 11 to 14 | 11 | 14 | 11 to 14 |
| Dropouts | 0 | 0 | | 0 | 0 | |

With the module, memory took two steps, of 6 MB at 6 minutes and 7 MB at 54, and then stayed
within about 2 MB for the 71 minutes left. In the next trial it began at 195 MB and ended there. So it
is a store that fills and not a leak, but two hours cannot show a leak of a few MB in a night.

## An hour of changes

A list made by a fixed seed, so it is the same each time: a change about every four seconds,
908 in 62 minutes.

| 373 | 179 | 123 | 64 | 53 | 45 | 36 | 35 |
|---|---|---|---|---|---|---|---|
| notes and numbers | effects added or taken away | mistakes, mended after | sections | tempos | mutes | solos | other sets opened |

| | Compiled in | Module |
|---|---|---|
| Memory at 2 min, at 62 min | 107, 109 MB | 195, 195 MB |
| Go's live memory, least to most | 23 to 25 MB | 49 to 51 MB |
| Helper's memory, least to most | 11 to 20 MB | 11 to 18 MB |
| Helper's threads | 13, then 26 from minute 11 | 14, then 27 from minute 13 |
| Open files | 12 + 7, no change | 12 + 7, no change |
| Dropouts | 0 | 0 |

The helper's memory goes up and down with the effects there are. Its threads doubled in the first
quarter of an hour and then stopped. Go does not give threads back, so that is what it looks like
when it has reached its most.

At the end of each trial every goroutine was written out: 22 in all four. None was left behind by
a change.

## With the race detector

The same list, 61 minutes, 894 changes. **No race, no panic**, compiled in or module. The detector
makes susynth three to four times slower, and it lost sound (2,229 dropouts compiled in, 395
with the module). That is the detector's doing and says nothing of susynth.

The helper was not built with the detector, so nothing is known of races in it.

## The limit

`susynth soak`, 15 seconds each, with nothing else running. "Good" had no dropout. One 15-second
play is not many: take the numbers as good to about a tenth.

| | Compiled in: good, late | Module at `1907fda`: good, late | Module at `6bccc6f` |
|---|---|---|---|
| Parts (`sawsynth >> lpf`, two notes a beat) | 320, 352 | **32, 33** | 320, 352 |
| Effects of eight kinds, on 8 parts | 30, 32 | 32, 36 | not tried |
| Reverbs, on 8 parts | 32, 36 | 30, 32 | not tried |
| Notes in a bar, in each of 8 parts | 480, 512 | 640, 704 | not tried |

The numbers for effects and reverbs are the same, compiled in or module, as near as this can tell.

Before it is late, a part costs 0.3% of a core, and an effect about 3%. One core is what counts:
with two, susynth does not share a live render out.

### What happened at 33 parts

| Parts, with the module at `1907fda` | Of the sound, made in time | Render time |
|---|---|---|
| 32 | 100% | 14% of a core |
| 33 | 42% | 239% |
| 64 | 20% | 491% |
| 256 | 5% | 1,870% |

- **Where.** `internal/live/feed.go:326`, `trackName`, asked the module about each part, in each
  block, on the thread that makes the sound. `internal/modhost/abilities.go:53` keeps the last 32
  answers. With 33 parts each answer was thrown away just before it was asked for again.
- **How it was shown.** With that 32 made 4,096, in a copy that is in no repository, 256 parts
  kept up with 80% of a core.
- **Mended** by `d87d50e`: the language is not asked on that thread any more. At `6bccc6f` 33 and
  64 parts keep up.
- **Kept mended** by `TestTheLanguageIsNotAskedWithALockHeld` in `internal/live/asked_test.go`,
  which came with it: it fails if the thread that makes the sound asks the language `OldPart`, or
  anything else.

## What susynth says when it is too much

It does not stop or freeze. It answers the keys, and `^G` stops it. In these trials the bottom
line had "dropouts 3: too much to play", with "sound dropped out: too much to play (5% of a core) —
lighten the set". Two things in that were wrong, and **both were mended on 25 December (#152)**:

1. **The number.** "5% of a core" was said of a set that needs 239%. The figure was the mean since
   the program started, the silence before the set was run included. It is now what the set needs
   as the sound drops out: a set of 1,200 parts, which was said to need 8% of a core, is said to
   need 458% of real time.
2. **The blame.** After the first few dropouts it said "held up by the system" and "the system
   held susynth up", of a set that is only too big: once a set is behind, it wakes late *because*
   it is behind. The system is now blamed only when it held susynth up for longer than susynth
   worked.

Still so: on a busy machine, many stops of a few ms within blocks are counted as the set's work.

Also, the count is of gaps and not of how much is missing. With 64 parts and four fifths of the sound
gone, `soak` said "dropouts 1". Its line "kept up 20%" is the one to read, and the editor has no
such line.

## To run it again

`whole-night/` has all that is needed: the set, two scripts, and each minute's figures, to
compare with. `HOME` below is any home folder with both modules added; it is copied and not
changed. Linux, Python 3 and `pip install pyte`.

```sh
go build -o /tmp/s/ ./cmd/susynth ./cmd/susynth-plughost
cd docs/design/whole-night

# two hours of steady play, and an hour of changes; without --env, the default Glicol
python3 night.py /tmp/r/steady-module 125 night.glicol --bin /tmp/s/susynth --home HOME --env SUSYNTH_GLICOL=module
python3 night.py /tmp/r/change-module 62 night.glicol --bin /tmp/s/susynth --home HOME --env SUSYNTH_GLICOL=module --change

# with the race detector
go build -race -o /tmp/sr/ ../../../cmd/susynth ../../../cmd/susynth-plughost
python3 night.py /tmp/r/race-module 61 night.glicol --bin /tmp/sr/susynth --home HOME --env SUSYNTH_GLICOL=module --change

# the limit, with nothing else running
python3 limit.py module /tmp/s/susynth HOME
HOME=HOME SUSYNTH_GLICOL=module /tmp/s/susynth soak -seconds 300 night.glicol
```

`night.py` writes `.csv` (a line each minute), `.keys` (what was done, and when), `.screen` (the
last screen) and `.err` (Go's own account of its memory, each race, and at the end every
goroutine). It ends by saying how many races, panics and goroutines there were.

Once the Glicol compiled in is gone, compare with the `-module` files.

## What was not checked

- **A sound card.** Nothing here was heard. PipeWire, JACK and ALSA may drop sound where this
  did not.
- **Plug-ins, samples of one's own, MIDI, Link, OSC and recording** over hours.
- More than two hours in one go, more than two cores (where susynth shares the render out), arm64,
  macOS and Windows.
- **The effects helper with the race detector.**
- Dropouts are read from the editor's bottom line at each minute, so they are the count it shows.
